package kindle

import (
	"bytes"
	"errors"
	"testing"
)

func TestMessageSizeMatchesTheWrittenMessage(t *testing.T) {
	for _, size := range []int{1, 56, 57, 58, 57*128 + 1, 100_003} {
		content := bytes.Repeat([]byte{0xA5}, size)
		m := newMessage("reader@example.invalid", Delivery{To: "reader@kindle.com", File: Attachment{
			Disposition: `attachment; filename="Example.epub"`, ContentType: "application/epub+zip", Size: int64(size),
		}})
		var out bytes.Buffer
		if err := m.writeTo(&out, bytes.NewReader(content)); err != nil {
			t.Fatal(err)
		}
		if got, err := m.size(); err != nil || got != int64(out.Len()) {
			t.Fatalf("size(%d) = %d, %v; wrote %d bytes", size, got, err, out.Len())
		}
	}
}

func TestSMTPRefusesARecipientOutsideKindle(t *testing.T) {
	sender := &SMTP{throttle: newThrottle()}
	err := sender.Send(t.Context(), Delivery{To: "someone@example.invalid", File: Attachment{Size: 1, Body: bytes.NewReader([]byte{1})}})
	if !errors.Is(err, ErrNotKindle) {
		t.Fatalf("Send = %v, want ErrNotKindle", err)
	}
}
