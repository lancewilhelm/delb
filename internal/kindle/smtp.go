package kindle

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

var ErrBusy = errors.New("Kindle mail delivery is busy")

type SMTP struct {
	host, port, from, username, password string
	maxBytes                             int64
	slots                                chan struct{}
	limit                                *rate.Limiter
	tlsConfig                            *tls.Config
}

func LoadSMTP() (*SMTP, error) {
	host := strings.TrimSpace(os.Getenv("DELB_KINDLE_SMTP_HOST"))
	if host == "" {
		return nil, nil
	}
	port := strings.TrimSpace(os.Getenv("DELB_KINDLE_SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return nil, errors.New("DELB_KINDLE_SMTP_PORT must be a valid port")
	}
	from := strings.TrimSpace(os.Getenv("DELB_KINDLE_FROM"))
	if !isMailbox(from) {
		return nil, errors.New("DELB_KINDLE_FROM must be a single email address")
	}
	username := os.Getenv("DELB_KINDLE_SMTP_USER")
	password := os.Getenv("DELB_KINDLE_SMTP_PASSWORD")
	if (username == "") != (password == "") {
		return nil, errors.New("DELB_KINDLE_SMTP_USER and DELB_KINDLE_SMTP_PASSWORD must be set together")
	}
	limit := int64(17)
	if raw := strings.TrimSpace(os.Getenv("DELB_KINDLE_MAX_ATTACHMENT_MIB")); raw != "" {
		limit, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || limit < 1 || limit > 34 {
			return nil, errors.New("DELB_KINDLE_MAX_ATTACHMENT_MIB must be between 1 and 34")
		}
	}

	return &SMTP{
		host: host, port: strconv.Itoa(portNumber), from: from,
		username: username, password: password, maxBytes: limit << 20,
		slots: make(chan struct{}, 2), limit: rate.NewLimiter(rate.Every(6*time.Second), 3),
		tlsConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
	}, nil
}

func isMailbox(address string) bool {
	if len(address) > 254 || strings.ContainsAny(address, "\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(address)
	return err == nil && parsed.Name == "" && parsed.Address == address
}

func ValidAddress(address string) bool {
	return strings.HasSuffix(strings.ToLower(address), "@kindle.com") && isMailbox(address)
}

func SupportedFormat(format string) bool {
	return format == "epub" || format == "pdf"
}

func (s *SMTP) MaxAttachmentBytes() int64 { return s.maxBytes }

type Attachment struct {
	Disposition string
	ContentType string
	Size        int64
	Body        io.Reader
}

func (s *SMTP) Send(ctx context.Context, to string, file Attachment) error {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return ErrBusy
	}

	if !s.limit.Allow() {
		return ErrBusy
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var dialer net.Dialer
	addr := net.JoinHostPort(s.host, s.port)
	var conn net.Conn
	var err error
	if s.port == "465" {
		conn, err = (&tls.Dialer{NetDialer: &dialer, Config: s.tlsConfig}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return errors.New("connect to SMTP server")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return errors.New("read SMTP greeting")
	}
	if s.port != "465" {
		if err := client.StartTLS(s.tlsConfig); err != nil {
			return errors.New("negotiate SMTP TLS")
		}
	}
	if s.username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
			return errors.New("authenticate with SMTP server")
		}
	}
	if err := client.Mail(s.from); err != nil {
		return errors.New("submit SMTP sender")
	}
	if err := client.Rcpt(to); err != nil {
		return errors.New("submit SMTP recipient")
	}
	body, err := client.Data()
	if err != nil {
		return errors.New("begin SMTP message")
	}
	if err := writeMessage(body, s.from, to, file); err != nil {
		return errors.New("write SMTP attachment")
	}
	if err := body.Close(); err != nil {
		return errors.New("SMTP message acceptance unconfirmed")
	}
	return nil
}

func writeMessage(out io.Writer, from, to string, file Attachment) error {
	message := multipart.NewWriter(out)
	contentType := mime.FormatMediaType("multipart/mixed", map[string]string{"boundary": message.Boundary()})
	if _, err := fmt.Fprintf(out, "From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: Send to Kindle\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n",
		from, to, time.Now().Format(time.RFC1123Z), contentType); err != nil {
		return err
	}
	part, err := message.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {file.ContentType},
		"Content-Disposition":       {file.Disposition},
		"Content-Transfer-Encoding": {"base64"},
	})
	if err != nil {
		return err
	}
	// Encode 57 bytes at a time to keep MIME lines at or below 76 characters.
	// A chunk of whole lines amortizes reads from disk and writes to the relay.
	var raw [57 * 128]byte
	var encoded [78 * 128]byte
	for remaining := file.Size; remaining > 0; {
		n := int(min(int64(len(raw)), remaining))
		if _, err := io.ReadFull(file.Body, raw[:n]); err != nil {
			return err
		}
		written := 0
		for start := 0; start < n; start += 57 {
			line := raw[start:min(start+57, n)]
			base64.StdEncoding.Encode(encoded[written:], line)
			written += base64.StdEncoding.EncodedLen(len(line))
			encoded[written], encoded[written+1] = '\r', '\n'
			written += 2
		}
		if _, err := part.Write(encoded[:written]); err != nil {
			return err
		}
		remaining -= int64(n)
	}
	return message.Close()
}
