package books

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

func TestBookUploadLimit(t *testing.T) {
	const size = 101 << 20
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "large.cbz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(make([]byte, size)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	parts, err := ReadBoundedMultipart(req, maxBookUploadBytes)
	if err != nil || len(parts) != 1 || len(parts[0].Data) != size {
		t.Fatalf("101 MiB upload: %d parts, error %v", len(parts), err)
	}

	req = httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.ContentLength = 512<<20 + 1
	_, err = ReadBoundedMultipart(req, maxBookUploadBytes)
	var httpErr *httpapi.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("upload above 512 MiB: %v", err)
	}
}
