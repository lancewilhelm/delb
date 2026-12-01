package kindle

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

type SMTP struct {
	host, port, from, username, password string
	maxBytes                             int64
	throttle                             throttle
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
		throttle:  newThrottle(),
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

func (s *SMTP) From() string { return s.from }

func (s *SMTP) Send(ctx context.Context, delivery Delivery) error {
	if !ValidAddress(delivery.To) {
		return ErrNotKindle
	}
	release, err := s.throttle.acquire()
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var dialer net.Dialer
	addr := net.JoinHostPort(s.host, s.port)
	var conn net.Conn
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
	if err := client.Rcpt(delivery.To); err != nil {
		return errors.New("submit SMTP recipient")
	}
	body, err := client.Data()
	if err != nil {
		return errors.New("begin SMTP message")
	}
	if err := newMessage(s.from, delivery).writeTo(body, delivery.File.Body); err != nil {
		return errors.New("write SMTP attachment")
	}
	if err := body.Close(); err != nil {
		return errors.New("SMTP message acceptance unconfirmed")
	}
	return nil
}
