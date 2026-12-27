// Command bench runs Delb's own Go code on files, so that the Blood ports can be
// compared with the same work and nothing else. It is part of an experiment and
// is not shipped. The Blood commands accept the same arguments.
//
//	bench out OP IN OUT           write one result, or "error: ..." on failure
//	bench time OP N IN...         one discarded warm-up, then N timed runs per file
package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/mobi"
	"golang.org/x/image/draw"
)

const thumbWidth = 320

// rgba writes an image as two little-endian uint32 sizes and straight RGBA
// pixels, so that a parity check can compare pixels without a decoder.
func rgba(img image.Image) []byte {
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	out := make([]byte, 8, 8+len(dst.Pix))
	binary.LittleEndian.PutUint32(out[0:], uint32(b.Dx()))
	binary.LittleEndian.PutUint32(out[4:], uint32(b.Dy()))
	return append(out, dst.Pix...)
}

func scaleRGBA(img image.Image) image.Image {
	b := img.Bounds()
	if b.Dx() <= thumbWidth {
		return img
	}
	h := max(1, int(float64(b.Dy())*thumbWidth/float64(b.Dx())+0.5))
	dst := image.NewRGBA(image.Rect(0, 0, thumbWidth, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

func readLazily(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, name := range []string{"META-INF/container.xml", "OEBPS/content.opf", "OEBPS/images/cover.jpg"} {
		f, err := zr.Open(name)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(f)
		if err != nil {
			return err
		}
		if !strings.HasSuffix(name, ".jpg") {
			if err := etree.NewDocument().ReadFromBytes(body); err != nil {
				return err
			}
		}
	}
	return nil
}

func contents(up epub.UploadContents) []byte {
	var b bytes.Buffer
	m := up.Metadata
	field := func(name, value string) { fmt.Fprintf(&b, "%s\t%d\t%s\n", name, len(value), value) }
	field("title", m.Title)
	field("author", m.Author)
	field("description", m.Description)
	field("language", m.Language)
	field("identifier", m.Identifier)
	field("publisher", m.Publisher)
	field("published", m.Published)
	field("subject", m.Subject)
	field("subjects", strings.Join(m.Subjects, "\x1f"))
	field("isbn", m.ISBN)
	field("uuid", m.UUID)
	if up.Cover != nil {
		field("cover", up.Cover.MediaType)
		b.Write(up.Cover.Data)
	}
	return b.Bytes()
}

// prepare returns the work to time. Anything done here is not timed.
func prepare(op string, data []byte) (func() ([]byte, error), error) {
	switch op {
	case "thumb":
		return func() ([]byte, error) { return books.GenerateCoverThumbWebP(data, thumbWidth) }, nil
	case "thumb-pixels":
		return func() ([]byte, error) {
			img, _, err := books.DecodeImageAndOrient(data)
			if err != nil {
				return nil, err
			}
			return rgba(books.ResizeMaxWidth(img, thumbWidth)), nil
		}, nil
	case "decode-pixels":
		return func() ([]byte, error) {
			img, _, err := books.DecodeImageAndOrient(data)
			if err != nil {
				return nil, err
			}
			return rgba(img), nil
		}, nil
	case "decode":
		return func() ([]byte, error) {
			_, _, err := books.DecodeImageAndOrient(data)
			return nil, err
		}, nil
	case "resize", "encode":
		img, _, err := books.DecodeImageAndOrient(data)
		if err != nil {
			return nil, err
		}
		if op == "resize" {
			return func() ([]byte, error) { books.ResizeMaxWidth(img, thumbWidth); return nil, nil }, nil
		}
		small := books.ResizeMaxWidth(img, thumbWidth)
		return func() ([]byte, error) { return books.EncodeWebP(small) }, nil
	// The next two are controls: cheap changes to Go, not what Delb does today.
	case "thumb-rgba": // scales into image.RGBA, for which x/image has a fast path
		return func() ([]byte, error) {
			img, _, err := books.DecodeImageAndOrient(data)
			if err != nil {
				return nil, err
			}
			return books.EncodeWebP(scaleRGBA(img))
		}, nil
	case "thumb-jpeg": // the same, stored as a lossy JPEG
		return func() ([]byte, error) {
			img, _, err := books.DecodeImageAndOrient(data)
			if err != nil {
				return nil, err
			}
			return books.EncodeJPEG(scaleRGBA(img), 85)
		}, nil
	case "epub":
		return func() ([]byte, error) {
			up, err := epub.ReadUpload(data, "Fallback title", true)
			if err != nil {
				return nil, err
			}
			return contents(up), nil
		}, nil
	// A control: open the archive but inflate only what an upload needs. It
	// skips the checks of the other entries that ReadUpload makes today.
	case "epub-lazy":
		return func() ([]byte, error) { return nil, readLazily(data) }, nil
	case "mobi-epub":
		return func() ([]byte, error) {
			res, err := mobi.ConvertToEPUB(data, mobi.ConvertOptions{Modified: time.Unix(1767225600, 0).UTC()})
			if err != nil {
				return nil, err
			}
			return res.EPUB, nil
		}, nil
	}
	return nil, fmt.Errorf("unknown operation %q", op)
}

func run(args []string) error {
	if len(args) == 4 && args[0] == "out" {
		data, err := os.ReadFile(args[2])
		if err != nil {
			return err
		}
		work, err := prepare(args[1], data)
		if err != nil {
			return err
		}
		out, err := work()
		if err != nil {
			out = []byte("error: " + err.Error())
		}
		return os.WriteFile(args[3], out, 0o644)
	}
	if len(args) >= 4 && args[0] == "time" {
		n, err := strconv.Atoi(args[2])
		if err != nil {
			return err
		}
		for _, path := range args[3:] {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			work, err := prepare(args[1], data)
			if err != nil {
				return err
			}
			for i := 0; i <= n; i++ {
				start := time.Now()
				_, err := work()
				elapsed := time.Since(start)
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				if i > 0 {
					fmt.Printf("%s\t%d\n", path, elapsed.Nanoseconds())
				}
			}
		}
		return nil
	}
	return fmt.Errorf("usage: bench out OP IN OUT | bench time OP N IN...")
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}
