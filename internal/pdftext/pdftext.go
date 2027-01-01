// Package pdftext reads the text and the outline of PDF files.
//
// PDFium does the work. It runs as WebAssembly inside this process, without
// access to files or the network, because PDFs are untrusted input.
package pdftext

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

const (
	maxPages       = 10_000
	maxTextBytes   = 32 << 20
	maxOutline     = 5_000
	maxMemoryPages = 1 << 30 >> 16 // 1 GiB in WebAssembly pages.
	readTimeout    = 3 * time.Minute
	// Starting PDFium takes seconds and a lot of memory, so it stays for the
	// next questions about a book, but not for long.
	idleTimeout = 5 * time.Minute
	cachedFiles = 3
)

// ErrUnreadable reports a PDF that is damaged, needs a password, or has no page
// that could be read within the limits.
var ErrUnreadable = errors.New("the PDF could not be read")

// OutlineEntry is one line of the table of contents. Pages count from 1.
type OutlineEntry struct {
	Title string
	Page  int
}

// Document is the text of a PDF.
type Document struct {
	// Pages holds the text of each page that was reached. A scanned page and a
	// page that could not be read have none.
	Pages   []string
	Outline []OutlineEntry
	// TotalPages is the length of the PDF. It is more than len(Pages) when
	// Truncated is true, because a limit stopped the reading.
	TotalPages int
	Truncated  bool
	// FailedPages is how many of Pages could not be read.
	FailedPages int
}

// HasText is false for a PDF that holds only pictures, such as a scan.
func (d *Document) HasText() bool {
	for _, page := range d.Pages {
		if page != "" {
			return true
		}
	}
	return false
}

type fileKey struct {
	path     string
	size     int64
	modified time.Time
}

type cachedFile struct {
	key fileKey
	doc *Document
}

// Reader reads one PDF at a time and remembers the last few. Its zero value
// is ready to use.
type Reader struct {
	mu     sync.Mutex
	pool   pdfium.Pool
	idle   *time.Timer
	recent []cachedFile // The newest is last.
}

// Read returns the text of the PDF at path.
func (r *Reader) Read(path string) (*Document, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	key := fileKey{path, info.Size(), info.ModTime()}

	r.mu.Lock()
	defer r.mu.Unlock()
	for i, cached := range r.recent {
		if cached.key == key {
			r.recent = append(append(r.recent[:i:i], r.recent[i+1:]...), cached)
			return cached.doc, nil
		}
	}
	doc, err := r.extract(file, info.Size())
	if err != nil {
		return nil, err
	}
	r.recent = append(r.recent, cachedFile{key, doc})
	if len(r.recent) > cachedFiles {
		r.recent = append([]cachedFile(nil), r.recent[1:]...)
	}
	return doc, nil
}

func (r *Reader) start() error {
	if r.idle != nil {
		r.idle.Stop()
	}
	if r.pool != nil {
		return nil
	}
	pool, err := webassembly.Init(webassembly.Config{
		MaxIdle:  1,
		MaxTotal: 1,
		FSConfig: wazero.NewFSConfig(), // The default mounts the whole disk.
		RuntimeConfig: wazero.NewRuntimeConfig().
			WithMemoryLimitPages(maxMemoryPages).
			WithCloseOnContextDone(true). // Lets Kill stop a page that never ends.
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling),
	})
	if err != nil {
		return fmt.Errorf("start PDFium: %w", err)
	}
	r.pool = pool
	return nil
}

func (r *Reader) stop() {
	if r.pool != nil {
		_ = r.pool.Close()
		r.pool = nil
	}
}

// extract reads the pages, up to the limits. The caller holds the lock.
func (r *Reader) extract(file *os.File, size int64) (doc *Document, err error) {
	if err := r.start(); err != nil {
		return nil, err
	}
	killed := false
	defer func() {
		if p := recover(); p != nil {
			doc, err = nil, fmt.Errorf("%w: %v", ErrUnreadable, p)
		}
		if err != nil || killed {
			// A broken file or a killed instance can leave PDFium in any state.
			r.stop()
			return
		}
		r.idle = time.AfterFunc(idleTimeout, func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.stop()
		})
	}()

	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	pdf, err := r.pool.GetInstanceWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("start PDFium: %w", err)
	}
	killDone := make(chan struct{})
	release := context.AfterFunc(ctx, func() {
		defer close(killDone)
		_ = pdf.Kill()
	})
	defer func() {
		if release() {
			_ = pdf.Close()
			return
		}
		<-killDone
		killed = true
	}()

	opened, err := pdf.OpenDocument(&requests.OpenDocument{FileReader: file, FileReaderSize: size})
	if err != nil {
		return nil, errors.Join(ErrUnreadable, err)
	}
	count, err := pdf.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: opened.Document})
	if err != nil {
		return nil, errors.Join(ErrUnreadable, err)
	}
	doc, err = readPages(ctx, count.PageCount, func(index int) (string, error) {
		page, err := pdf.GetPageText(&requests.GetPageText{
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: opened.Document, Index: index}},
		})
		if err != nil {
			return "", err
		}
		return page.Text, nil
	})
	if err != nil {
		return nil, err
	}
	// A PDF with a broken outline can still be read.
	if marks, err := pdf.GetBookmarks(&requests.GetBookmarks{Document: opened.Document}); err == nil {
		doc.addOutline(marks.Bookmarks)
	}
	return doc, nil
}

// readPages collects the text of a PDF with total pages. When a limit stops it
// early, it returns the pages before that point, or ErrUnreadable when they
// have no text.
func readPages(ctx context.Context, total int, read func(index int) (string, error)) (*Document, error) {
	if total < 1 {
		return nil, fmt.Errorf("%w: it has %d pages", ErrUnreadable, total)
	}
	doc := &Document{TotalPages: total, Truncated: total > maxPages}
	stop := func(reason string) (*Document, error) {
		if !doc.HasText() {
			return nil, fmt.Errorf("%w: %s", ErrUnreadable, reason)
		}
		doc.Truncated = true
		return doc, nil
	}
	size := 0
	for i := range min(total, maxPages) {
		text, err := read(i)
		if ctx.Err() != nil {
			return stop("it takes too long")
		}
		if err != nil {
			// One broken page does not hide the others.
			doc.FailedPages++
			text = ""
		}
		text = cleanText(text)
		if size += len(text); size > maxTextBytes {
			return stop("it has too much text")
		}
		doc.Pages = append(doc.Pages, text)
	}
	if doc.FailedPages == len(doc.Pages) {
		return nil, fmt.Errorf("%w: every page is broken", ErrUnreadable)
	}
	return doc, nil
}

func (d *Document) addOutline(marks []responses.GetBookmarksBookmark) {
	for _, mark := range marks {
		if len(d.Outline) == maxOutline {
			return
		}
		dest := mark.DestInfo
		if dest == nil && mark.ActionInfo != nil {
			dest = mark.ActionInfo.DestInfo
		}
		title := strings.Join(strings.Fields(mark.Title), " ")
		if dest != nil && dest.PageIndex >= 0 && dest.PageIndex < len(d.Pages) && title != "" {
			d.Outline = append(d.Outline, OutlineEntry{Title: title, Page: dest.PageIndex + 1})
		}
		d.addOutline(mark.Children)
	}
}

// cleanText joins words that a line end hyphenates, which PDFium marks with
// U+0002, and drops the spaces around line ends.
func cleanText(text string) string {
	text = strings.NewReplacer("\x02", "", "￾", "", "\x00", "", "\r\n", "\n", "\r", "\n").Replace(text)
	lines := strings.Split(strings.ToValidUTF8(text, ""), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
