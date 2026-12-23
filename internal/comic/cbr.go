package comic

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

const (
	maxUnpackedBytes   = 512 << 20
	maxDictionaryBytes = 128 << 20
)

// FromCBR turns a CBR file, which is a RAR archive, into a CBZ with the same
// pages. RAR has no quick way to reach one page, and Delb cannot write it. A
// CBR that is really a ZIP archive, as many are, is returned as it is.
func FromCBR(data []byte) (cbz []byte, err error) {
	if bytes.HasPrefix(data, []byte("PK")) {
		return data, nil
	}
	// The decoder reads untrusted files, and the Dropbox watcher has no other
	// protection from a panic.
	defer func() {
		if r := recover(); r != nil {
			cbz, err = nil, fmt.Errorf("%w: %v", ErrInvalid, r)
		}
	}()
	rr, err := rardecode.NewReader(bytes.NewReader(data), rardecode.MaxDictionarySize(maxDictionaryBytes))
	if err != nil {
		return nil, errors.Join(ErrInvalid, err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	unpacked, entries := int64(0), 0
	for {
		header, err := rr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
		name := strings.ReplaceAll(header.Name, `\`, "/")
		if header.IsDir || (pageTypes[strings.ToLower(path.Ext(name))] == "" && !strings.EqualFold(path.Base(name), "ComicInfo.xml")) {
			continue
		}
		if entries++; entries > maxPages+1 {
			return nil, fmt.Errorf("%w: too many pages", ErrInvalid)
		}
		// Images do not get smaller in an archive, so they are stored as they are.
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: header.ModificationTime})
		if err != nil {
			return nil, err
		}
		n, err := io.Copy(w, io.LimitReader(rr, maxUnpackedBytes-unpacked+1))
		if err != nil {
			return nil, errors.Join(ErrInvalid, err)
		}
		if unpacked += n; unpacked > maxUnpackedBytes {
			return nil, fmt.Errorf("%w: the pages are too large", ErrInvalid)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
