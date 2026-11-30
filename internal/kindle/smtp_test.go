package kindle

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestSMTPDeliversAttachmentOverSTARTTLS(t *testing.T) {
	tlsFixture := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(tlsFixture.Close)
	roots := x509.NewCertPool()
	roots.AddCert(tlsFixture.Certificate())

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	const from = "books@example.invalid"
	const to = "reader@kindle.com"
	const user = "synthetic-user"
	const password = "synthetic-password"
	var mailBody []byte
	relay := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			relay <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

		wire := textproto.NewConn(conn)
		if err := expectSMTPCommands(wire,
			[2]string{"220 relay.example.invalid ready", "EHLO localhost"},
			[2]string{"250-relay.example.invalid\r\n250 STARTTLS", "STARTTLS"},
		); err != nil {
			relay <- err
			return
		}
		if err := wire.PrintfLine("220 begin TLS"); err != nil {
			relay <- err
			return
		}
		wire = textproto.NewConn(tls.Server(conn, tlsFixture.TLS))
		if err := expectSMTPCommands(wire,
			[2]string{"", "EHLO localhost"},
			[2]string{"250-relay.example.invalid\r\n250 AUTH PLAIN", "AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00"+user+"\x00"+password))},
			[2]string{"235 authenticated", "MAIL FROM:<" + from + ">"},
			[2]string{"250 sender accepted", "RCPT TO:<" + to + ">"},
			[2]string{"250 recipient accepted", "DATA"},
		); err != nil {
			relay <- err
			return
		}
		if err := wire.PrintfLine("354 send the message"); err != nil {
			relay <- err
			return
		}
		mailBody, err = wire.ReadDotBytes()
		if err == nil {
			err = wire.PrintfLine("250 accepted")
		}
		relay <- err
	}()

	sender := &SMTP{
		host: host, port: port, from: from, username: user, password: password,
		throttle:  throttle{slots: make(chan struct{}, 2), limit: rate.NewLimiter(rate.Inf, 1)},
		tlsConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: roots},
	}
	content := bytes.Repeat([]byte("Synthetic ebook attachment.\x00\xff"), 1000)
	if err := sender.Send(t.Context(), Delivery{To: to, File: Attachment{
		Disposition: `attachment; filename="Example.epub"`,
		ContentType: "application/epub+zip",
		Size:        int64(len(content)),
		Body:        bytes.NewReader(content),
	}}); err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := <-relay; err != nil {
		t.Fatalf("relay: %v", err)
	}
	message, err := mail.ReadMessage(bytes.NewReader(mailBody))
	if err != nil {
		t.Fatal(err)
	}
	if message.Header.Get("To") != to || message.Header.Get("From") != from {
		t.Fatalf("unexpected message headers: %v", message.Header)
	}
	kind, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/mixed" {
		t.Fatalf("message content type = %q (%v)", kind, err)
	}
	parts := multipart.NewReader(message.Body, params["boundary"])
	part, err := parts.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if part.FileName() != "Example.epub" || part.Header.Get("Content-Type") != "application/epub+zip" || part.Header.Get("Content-Transfer-Encoding") != "base64" {
		t.Fatalf("attachment headers: %v", part.Header)
	}
	encoded, err := io.ReadAll(part)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(encoded), "\n") {
		if len(strings.TrimSuffix(line, "\r")) > 76 {
			t.Fatal("base64 line exceeds 76 characters")
		}
	}
	got, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("attachment bytes differ: %v", err)
	}
	if _, err := parts.NextPart(); err != io.EOF {
		t.Fatalf("expected one attachment, got %v", err)
	}
}

func expectSMTPCommands(wire *textproto.Conn, commands ...[2]string) error {
	for _, command := range commands {
		if command[0] != "" {
			if err := wire.PrintfLine("%s", command[0]); err != nil {
				return err
			}
		}
		line, err := wire.ReadLine()
		if err != nil {
			return err
		}
		if line != command[1] {
			return fmt.Errorf("SMTP command %q, want %q", line, command[1])
		}
	}
	return nil
}
