package kindle

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/mail"
	"net/netip"
	"net/smtp"
	"os"
	"regexp"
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

type SMTPConfig struct {
	Host             string `json:"host"`
	Port             int    `json:"port"`
	From             string `json:"from"`
	Username         string `json:"username"`
	MaxAttachmentMiB int    `json:"maxAttachmentMiB"`
}

type SMTPForm struct {
	SMTPConfig
	Password string `json:"password"`
}

type SMTPInputError string

func (e SMTPInputError) Error() string { return string(e) }

var smtpHostname = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

func LoadSMTP() (*SMTP, error) {
	host := strings.TrimSpace(os.Getenv("DELB_KINDLE_SMTP_HOST"))
	if host == "" {
		return nil, nil
	}
	port := 587
	if raw := strings.TrimSpace(os.Getenv("DELB_KINDLE_SMTP_PORT")); raw != "" {
		var err error
		port, err = strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			return nil, errors.New("DELB_KINDLE_SMTP_PORT must be a valid port")
		}
	}
	limit := 17
	if raw := strings.TrimSpace(os.Getenv("DELB_KINDLE_MAX_ATTACHMENT_MIB")); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 34 {
			return nil, errors.New("DELB_KINDLE_MAX_ATTACHMENT_MIB must be between 1 and 34")
		}
	}
	form := SMTPForm{
		SMTPConfig: SMTPConfig{
			Host: host, Port: port, From: os.Getenv("DELB_KINDLE_FROM"),
			Username: os.Getenv("DELB_KINDLE_SMTP_USER"), MaxAttachmentMiB: limit,
		},
		Password: os.Getenv("DELB_KINDLE_SMTP_PASSWORD"),
	}
	if err := validateSMTP(form); err != nil {
		return nil, err
	}
	form.From = strings.TrimSpace(form.From)
	return newSMTP(form.SMTPConfig, form.Password, newThrottle()), nil
}

func validateSMTP(form SMTPForm) error {
	_, ipErr := netip.ParseAddr(form.Host)
	switch {
	case len(form.Host) > 253 || (ipErr != nil && !smtpHostname.MatchString(form.Host)):
		return SMTPInputError("Enter an SMTP hostname or IP address")
	case form.Port < 1 || form.Port > 65535:
		return SMTPInputError("Enter an SMTP port between 1 and 65535")
	case !isMailbox(strings.TrimSpace(form.From)):
		return SMTPInputError("Enter one sender email address")
	case (form.Username == "") != (form.Password == ""):
		return SMTPInputError("Enter both an SMTP username and password, or leave both blank")
	case strings.ContainsRune(form.Username, 0) || strings.ContainsRune(form.Password, 0):
		return SMTPInputError("Enter a valid SMTP username and password")
	case form.MaxAttachmentMiB < 1 || form.MaxAttachmentMiB > 34:
		return SMTPInputError("Enter an attachment limit between 1 and 34 MiB")
	default:
		return nil
	}
}

func newSMTP(config SMTPConfig, password string, throttle throttle) *SMTP {
	return &SMTP{
		host: config.Host, port: strconv.Itoa(config.Port), from: config.From,
		username: config.Username, password: password, maxBytes: int64(config.MaxAttachmentMiB) << 20,
		throttle:  throttle,
		tlsConfig: &tls.Config{ServerName: config.Host, MinVersion: tls.VersionTLS12},
	}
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
