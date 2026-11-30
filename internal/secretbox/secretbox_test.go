package secretbox_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/secretbox"
)

const secret = "synthetic-secret-0123456789abcdef0123456789"

func TestBoxOpensOnlyWithTheSamePurposeAndAdditionalData(t *testing.T) {
	box, err := secretbox.New(secret, "purpose-a")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal([]byte("plain value"), "user-1/field")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "plain value") {
		t.Fatal("sealed value contains the plaintext")
	}
	if plain, err := box.Open(sealed, "user-1/field"); err != nil || string(plain) != "plain value" {
		t.Fatalf("Open = %q, %v", plain, err)
	}
	if _, err := box.Open(sealed, "user-2/field"); !errors.Is(err, secretbox.ErrInvalid) {
		t.Fatalf("Open with other additional data = %v", err)
	}
	other, _ := secretbox.New(secret, "purpose-b")
	if _, err := other.Open(sealed, "user-1/field"); !errors.Is(err, secretbox.ErrInvalid) {
		t.Fatalf("Open with other purpose = %v", err)
	}
	if _, err := box.Open("not base64!", ""); !errors.Is(err, secretbox.ErrInvalid) {
		t.Fatalf("Open garbage = %v", err)
	}
	if _, err := secretbox.New("short", "purpose-a"); !errors.Is(err, secretbox.ErrShortSecret) {
		t.Fatalf("New with short secret = %v", err)
	}
}
