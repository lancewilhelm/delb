package comic

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/nwaples/rardecode/v2"
)

const (
	maxUnpackedBytes   = 512 << 20
	maxDictionaryBytes = 128 << 20
	// Files that are skipped count here. The margin is for the tar headers.
	maxTarBytes = maxUnpackedBytes + maxUnpackedBytes/8
)

// convertedFormats are the comic archives that Delb stores as a CBZ.
var convertedFormats = []string{"cbr", "cb7", "cbt"}

// Converts reports whether Delb stores files of this format as a CBZ.
func Converts(format string) bool {
	return slices.Contains(convertedFormats, format)
}

// ToCBZ turns a comic in a RAR, 7z, or tar archive into a CBZ with the same
// pages, because only ZIP has a quick way to reach one page. The content
// decides the archive type: many comics have the wrong extension. A ZIP
// archive is returned as it is.
func ToCBZ(data []byte) (cbz []byte, err error) {
	if bytes.HasPrefix(data, []byte("PK")) {
		return data, nil
	}
	// The decoders read untrusted files, and the Dropbox watcher has no other
	// protection from a panic.
	defer func() {
		if r := recover(); r != nil {
			cbz, err = nil, fmt.Errorf("%w: %v", ErrInvalid, r)
		}
	}()
	var out bytes.Buffer
	pages := &pageWriter{zip: zip.NewWriter(&out)}
	switch {
	case bytes.HasPrefix(data, []byte("Rar!")):
		err = pages.addRAR(data)
	case bytes.HasPrefix(data, []byte("7z\xbc\xaf\x27\x1c")):
		err = pages.add7z(data)
	default:
		err = pages.addTar(data, maxTarBytes)
	}
	if err != nil {
		return nil, errors.Join(ErrInvalid, err)
	}
	if err := pages.zip.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// pageWriter copies the pages and ComicInfo.xml of an archive into a CBZ, and
// stops when they become too many or too large.
type pageWriter struct {
	zip      *zip.Writer
	entries  int
	unpacked int64
}

func wanted(name string) bool {
	name = strings.ReplaceAll(name, `\`, "/")
	return pageTypes[strings.ToLower(path.Ext(name))] != "" || strings.EqualFold(path.Base(name), "ComicInfo.xml")
}

func (p *pageWriter) add(name string, modified time.Time, r io.Reader) error {
	if p.entries++; p.entries > maxPages+1 {
		return errors.New("too many pages")
	}
	// Images do not get smaller in an archive, so they are stored as they are.
	w, err := p.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: modified})
	if err != nil {
		return err
	}
	n, err := io.Copy(w, io.LimitReader(r, maxUnpackedBytes-p.unpacked+1))
	if err != nil {
		return err
	}
	if p.unpacked += n; p.unpacked > maxUnpackedBytes {
		return errors.New("the pages are too large")
	}
	return nil
}

func (p *pageWriter) addRAR(data []byte) error {
	rr, err := rardecode.NewReader(bytes.NewReader(data), rardecode.MaxDictionarySize(maxDictionaryBytes))
	if err != nil {
		return err
	}
	for {
		header, err := rr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.ReplaceAll(header.Name, `\`, "/")
		if header.IsDir || !wanted(name) {
			continue
		}
		if err := p.add(name, header.ModificationTime, rr); err != nil {
			return err
		}
	}
}

func (p *pageWriter) add7z(data []byte) error {
	folders, files, err := read7z(data)
	if err != nil {
		return err
	}
	total := uint64(0)
	for _, folder := range folders {
		inside := make([]file7z, 0, len(folder.files))
		for len(inside) < len(folder.files) && len(files) > 0 {
			if files[0].hasData {
				inside = append(inside, files[0])
			}
			files = files[1:]
		}
		if len(inside) < len(folder.files) {
			return err7zFormat
		}
		if !slices.ContainsFunc(inside, func(file file7z) bool { return wanted(file.name) }) {
			continue
		}
		// A file that is skipped is unpacked too, and counts.
		if folder.size > maxUnpackedBytes-total {
			return err7zMemory
		}
		total += folder.size
		if err := folder.unpack(func(i int, r io.Reader) error {
			if !wanted(inside[i].name) {
				_, err := io.Copy(io.Discard, r)
				return err
			}
			return p.add(strings.ReplaceAll(inside[i].name, `\`, "/"), inside[i].modified, r)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (p *pageWriter) addTar(data []byte, maxBytes int64) error {
	var r io.Reader = bytes.NewReader(data)
	switch {
	case bytes.HasPrefix(data, []byte("\x1f\x8b")):
		gz, err := gzip.NewReader(r)
		if err != nil {
			return err
		}
		r = gz
	case bytes.HasPrefix(data, []byte("BZh")):
		r = bzip2.NewReader(r)
	}
	// A tar archive can end without an end marker, so a limit that falls between
	// two files looks like the end. The extra byte tells the two apart.
	limited := &io.LimitedReader{R: r, N: maxBytes + 1}
	tr := tar.NewReader(limited)
	for {
		header, err := tr.Next()
		if limited.N <= 0 {
			return errors.New("the archive is too large")
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.ReplaceAll(header.Name, `\`, "/")
		if !header.FileInfo().Mode().IsRegular() || !wanted(name) {
			continue
		}
		if err := p.add(name, header.ModTime, tr); err != nil {
			return err
		}
	}
}
