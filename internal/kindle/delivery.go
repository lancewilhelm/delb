package kindle

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"time"

	"golang.org/x/time/rate"
)

var (
	ErrBusy      = errors.New("Kindle mail delivery is busy")
	ErrNotKindle = errors.New("the recipient is not a @kindle.com address")
)

// Sender delivers book files to Kindle addresses and nothing else. The
// host's SMTP relay and the admin's Gmail account implement it.
type Sender interface {
	// From is the address that readers approve in Amazon's Personal
	// Document Settings.
	From() string
	MaxAttachmentBytes() int64
	Send(ctx context.Context, delivery Delivery) error
}

// Delivery is one book file for one @kindle.com address. Each Sender refuses
// a delivery whose recipient fails ValidAddress.
type Delivery struct {
	To   string
	File Attachment
}

type Attachment struct {
	Disposition string
	ContentType string
	Size        int64
	Body        io.Reader
}

// throttle bounds one sender to two concurrent sends and about ten sends a
// minute after a burst of three.
type throttle struct {
	slots chan struct{}
	limit *rate.Limiter
}

func newThrottle() throttle {
	return throttle{slots: make(chan struct{}, 2), limit: rate.NewLimiter(rate.Every(6*time.Second), 3)}
}

func (t throttle) acquire() (release func(), err error) {
	select {
	case t.slots <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	if !t.limit.Allow() {
		<-t.slots
		return nil, ErrBusy
	}
	return func() { <-t.slots }, nil
}

// message is the email that carries one delivery. Its date and boundary are
// fixed when it is built, so size can measure the exact bytes that writeTo
// sends.
type message struct {
	from, date, boundary string
	delivery             Delivery
}

func newMessage(from string, delivery Delivery) message {
	return message{
		from: from, date: time.Now().Format(time.RFC1123Z),
		boundary: multipart.NewWriter(io.Discard).Boundary(), delivery: delivery,
	}
}

func (m message) writeTo(out io.Writer, body io.Reader) error {
	file := m.delivery.File
	parts := multipart.NewWriter(out)
	if err := parts.SetBoundary(m.boundary); err != nil {
		return err
	}
	contentType := mime.FormatMediaType("multipart/mixed", map[string]string{"boundary": m.boundary})
	if _, err := fmt.Fprintf(out, "From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: Send to Kindle\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n",
		m.from, m.delivery.To, m.date, contentType); err != nil {
		return err
	}
	part, err := parts.CreatePart(textproto.MIMEHeader{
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
		if _, err := io.ReadFull(body, raw[:n]); err != nil {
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
	return parts.Close()
}

// size is the length of the message in bytes. It encodes zeros in place of
// the file, because base64 output length depends only on the input length.
func (m message) size() (int64, error) {
	var counter countingWriter
	err := m.writeTo(&counter, zeros{})
	return int64(counter), err
}

type countingWriter int64

func (c *countingWriter) Write(p []byte) (int, error) {
	*c += countingWriter(len(p))
	return len(p), nil
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
