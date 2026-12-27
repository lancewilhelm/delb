package books

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// A lossy WebP cover must keep the colors that libwebp gives it.
func TestLossyWebPColors(t *testing.T) {
	for name, tt := range map[string]struct {
		data  string
		alpha uint8
	}{
		// 16x16 pixels of rgb(200, 40, 40) from cwebp -q 90, opaque and at half opacity.
		"opaque":      {"UklGRj4AAABXRUJQVlA4IDIAAADQAQCdASoQABAAAMASJaACdLoB+AADsAD+98Rf/0Yfww/hh/jB//aln7Us/aln/aYgAA==", 255},
		"transparent": {"UklGRmIAAABXRUJQVlA4WAoAAAAQAAAADwAADwAAQUxQSAoAAAABB1DAiAhERP8DVlA4IDIAAADQAQCdASoQABAAAMASJaACdLoB+AADsAD+98Rf/0Yfww/hh/jB//aln7Us/aln/aYgAA==", 128},
	} {
		t.Run(name, func(t *testing.T) {
			data, err := base64.StdEncoding.DecodeString(tt.data)
			if err != nil {
				t.Fatal(err)
			}
			img, _, err := DecodeImageAndOrient(data)
			if err != nil {
				t.Fatal(err)
			}
			// dwebp decodes the opaque file to this color.
			want := color.NRGBA{R: 199, G: 40, B: 37, A: tt.alpha}
			if got := color.NRGBAModel.Convert(img.At(8, 8)); got != want {
				t.Fatalf("pixel = %v, want %v", got, want)
			}
		})
	}
}

func TestCoverThumbFormat(t *testing.T) {
	opaque := image.NewNRGBA(image.Rect(0, 0, 640, 960))
	for i := range opaque.Pix {
		opaque.Pix[i] = 255
	}
	transparent := image.NewNRGBA(opaque.Rect)
	for want, img := range map[string]image.Image{"image/jpeg": opaque, "image/webp": transparent} {
		source, err := EncodePNG(img)
		if err != nil {
			t.Fatal(err)
		}
		thumb, err := GenerateCoverThumb(source, 320)
		if err != nil {
			t.Fatal(err)
		}
		if got := CoverContentType(".webp", thumb); got != want {
			t.Fatalf("thumbnail type = %s, want %s", got, want)
		}
		if meta, err := SniffImageMeta(thumb); err != nil || meta.Width != 320 || meta.Height != 480 {
			t.Fatalf("thumbnail = %+v, %v", meta, err)
		}
	}

	// A small cover reaches the encoder without a resize.
	var small bytes.Buffer
	if err := jpeg.Encode(&small, opaque.SubImage(image.Rect(0, 0, 100, 150)), nil); err != nil {
		t.Fatal(err)
	}
	thumb, err := GenerateCoverThumb(small.Bytes(), 320)
	if err != nil || CoverContentType(".webp", thumb) != "image/jpeg" {
		t.Fatalf("small thumbnail: %v", err)
	}
}

func TestCoverContentTypeFallsBackToTheExtension(t *testing.T) {
	for ext, want := range map[string]string{".svg": "image/svg+xml", ".avif": "image/avif", ".webp": "image/webp", ".bin": "application/octet-stream"} {
		if got := CoverContentType(ext, []byte("<svg/>")); got != want {
			t.Errorf("CoverContentType(%q) = %s, want %s", ext, got, want)
		}
	}
}
