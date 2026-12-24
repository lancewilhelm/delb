// Package comic reads CBZ files: ZIP archives that hold one image per page
// and, often, a ComicInfo.xml file with metadata.
package comic

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // Page dimensions.
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lancewilhelm/delb/internal/epub"
	"golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

const (
	maxPages     = 5000
	maxInfoBytes = 1 << 20
	// PageLimit bounds the uncompressed size of one page.
	PageLimit = 64 << 20
)

var (
	// ErrInvalid reports a file that is not a ZIP archive with pages.
	ErrInvalid = errors.New("not a CBZ file with images")
	// ErrPageNotFound reports a page number outside the comic.
	ErrPageNotFound = errors.New("comic page not found")
)

var pageTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".webp": "image/webp", ".gif": "image/gif", ".avif": "image/avif",
	".jpe": "image/jpeg", ".jfif": "image/jpeg", ".bmp": "image/bmp",
}

// Page is one image. Width and height are 0 when they could not be read.
type Page struct {
	Width  int `json:"width"`
	Height int `json:"height"`
	name   string
}

// Bookmark names the page where a part of the comic starts. Pages count from 1.
type Bookmark struct {
	Label string `json:"label"`
	Page  int    `json:"page"`
}

// Comic is what the reader needs to know about a CBZ file.
type Comic struct {
	Pages       []Page     `json:"pages"`
	RightToLeft bool       `json:"rightToLeft"`
	Bookmarks   []Bookmark `json:"bookmarks"`
}

// comicInfo is the part of ComicInfo.xml that Delb uses.
type comicInfo struct {
	Title       string
	Series      string
	Number      string
	Volume      string
	Summary     string
	Year        int
	Month       int
	Day         int
	Writer      string
	Penciller   string
	Publisher   string
	Genre       string
	LanguageISO string
	Manga       string
	GTIN        string
	Pages       struct {
		Page []struct {
			Image    int    `xml:",attr"`
			Type     string `xml:",attr"`
			Bookmark string `xml:",attr"`
		}
	}
}

func readEntry(file *zip.File, limit int64) ([]byte, error) {
	rc, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = fmt.Errorf("%s is larger than %d bytes", file.Name, limit)
	}
	return data, err
}

// list finds the pages in reading order, and the metadata when there is any.
func list(zr *zip.Reader) ([]*zip.File, *comicInfo, error) {
	var pages []*zip.File
	info := &comicInfo{}
	for _, file := range zr.File {
		name := strings.ReplaceAll(file.Name, `\`, "/")
		base := path.Base(name)
		// Archivers leave folders, hidden files, and macOS resource forks.
		if strings.HasSuffix(name, "/") || strings.HasPrefix(base, ".") || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if strings.EqualFold(base, "ComicInfo.xml") {
			if data, err := readEntry(file, maxInfoBytes); err == nil {
				// A comic with broken metadata can still be read.
				parsed := &comicInfo{}
				if xml.Unmarshal(data, parsed) == nil {
					info = parsed
				}
			}
			continue
		}
		if pageTypes[strings.ToLower(path.Ext(base))] != "" {
			pages = append(pages, file)
		}
	}
	if len(pages) == 0 || len(pages) > maxPages {
		return nil, nil, ErrInvalid
	}
	slices.SortStableFunc(pages, func(a, b *zip.File) int { return compareNames(a.Name, b.Name) })
	return pages, info, nil
}

// compareNames orders names as people count: page2 comes before page10.
func compareNames(a, b string) int {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		an, bn := digits(a), digits(b)
		if an > 0 && bn > 0 {
			x, y := strings.TrimLeft(a[:an], "0"), strings.TrimLeft(b[:bn], "0")
			if c := cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)); c != 0 {
				return c
			}
			a, b = a[an:], b[bn:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(rank(a[0]), rank(b[0]))
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

// rank puts a folder before one with a longer name: "Part 1/" before "Part 1b/".
func rank(c byte) byte {
	if c == '/' {
		return 0
	}
	return c
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

func parse(zr *zip.Reader) (*Comic, error) {
	files, info, err := list(zr)
	if err != nil {
		return nil, err
	}
	out := &Comic{
		RightToLeft: strings.EqualFold(strings.TrimSpace(info.Manga), "YesAndRightToLeft"),
		Bookmarks:   []Bookmark{},
	}
	for _, file := range files {
		page := Page{name: file.Name}
		if rc, err := file.Open(); err == nil {
			if config, _, err := image.DecodeConfig(io.LimitReader(rc, PageLimit)); err == nil {
				page.Width, page.Height = config.Width, config.Height
			}
			_ = rc.Close()
		}
		out.Pages = append(out.Pages, page)
	}
	for _, page := range info.Pages.Page {
		label := strings.TrimSpace(page.Bookmark)
		if label != "" && page.Image >= 0 && page.Image < len(files) {
			out.Bookmarks = append(out.Bookmarks, Bookmark{Label: label, Page: page.Image + 1})
		}
	}
	slices.SortStableFunc(out.Bookmarks, func(a, b Bookmark) int { return cmp.Compare(a.Page, b.Page) })
	return out, nil
}

type cacheKey struct {
	path    string
	size    int64
	modTime time.Time
}

// cache keeps recently opened comics, because finding the size of every page
// reads the start of each one.
var cache = struct {
	sync.Mutex
	order []cacheKey
	items map[cacheKey]*Comic
}{items: map[cacheKey]*Comic{}}

const cacheSize = 16

func openZip(file string) (*os.File, *zip.Reader, os.FileInfo, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, nil, err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		_ = f.Close()
		return nil, nil, nil, errors.Join(ErrInvalid, err)
	}
	return f, zr, info, nil
}

// Open lists the pages of the CBZ at file.
func Open(file string) (*Comic, error) {
	f, zr, info, err := openZip(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	key := cacheKey{file, info.Size(), info.ModTime()}
	cache.Lock()
	known := cache.items[key]
	cache.Unlock()
	if known != nil {
		return known, nil
	}
	parsed, err := parse(zr)
	if err != nil {
		return nil, err
	}
	cache.Lock()
	defer cache.Unlock()
	if cache.items[key] == nil {
		cache.items[key] = parsed
		cache.order = append(cache.order, key)
		if len(cache.order) > cacheSize {
			delete(cache.items, cache.order[0])
			cache.order = cache.order[1:]
		}
	}
	return parsed, nil
}

// ReadPage returns one page of the CBZ at file and its media type. Pages
// count from 1.
func ReadPage(file string, number int) ([]byte, string, error) {
	parsed, err := Open(file)
	if err != nil {
		return nil, "", err
	}
	if number < 1 || number > len(parsed.Pages) {
		return nil, "", ErrPageNotFound
	}
	f, zr, _, err := openZip(file)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()
	name := parsed.Pages[number-1].name
	for _, entry := range zr.File {
		if entry.Name == name {
			data, err := readEntry(entry, PageLimit)
			return data, pageTypes[strings.ToLower(path.Ext(name))], err
		}
	}
	return nil, "", ErrPageNotFound
}

// ReadUpload reads the metadata and the cover of a CBZ file.
func ReadUpload(data []byte, fallbackTitle string, includeCover bool) (epub.UploadContents, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return epub.UploadContents{}, errors.Join(ErrInvalid, err)
	}
	files, info, err := list(zr)
	if err != nil {
		return epub.UploadContents{}, err
	}
	out := epub.UploadContents{Metadata: info.metadata(fallbackTitle)}
	if includeCover {
		cover := 0
		for _, page := range info.Pages.Page {
			if strings.EqualFold(page.Type, "FrontCover") && page.Image >= 0 && page.Image < len(files) {
				cover = page.Image
				break
			}
		}
		if raw, err := readEntry(files[cover], PageLimit); err == nil {
			out.Cover = coverImage(raw, pageTypes[strings.ToLower(path.Ext(files[cover].Name))])
		}
	}
	return out, nil
}

// coverImage keeps the page as it is, except for a BMP, which is not a cover
// format in the library and is very large.
func coverImage(raw []byte, mediaType string) *epub.CoverImage {
	if mediaType == "image/bmp" {
		config, err := bmp.DecodeConfig(bytes.NewReader(raw))
		if err != nil || config.Width*config.Height > PageLimit {
			return nil
		}
		decoded, err := bmp.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil
		}
		var out bytes.Buffer
		if png.Encode(&out, decoded) != nil {
			return nil
		}
		raw, mediaType = out.Bytes(), "image/png"
	}
	return &epub.CoverImage{Data: raw, MediaType: mediaType}
}

func (info *comicInfo) metadata(fallbackTitle string) epub.Metadata {
	number := cmp.Or(strings.TrimSpace(info.Number), strings.TrimSpace(info.Volume))
	series := strings.TrimSpace(info.Series)
	title := strings.TrimSpace(info.Title)
	if title == "" {
		title = fallbackTitle
		if series != "" {
			title = series
			if number != "" {
				title += " #" + number
			}
		}
	}
	out := epub.Metadata{
		Title:       title,
		Author:      cmp.Or(first(info.Writer), first(info.Penciller), "Unknown Author"),
		Description: strings.TrimSpace(info.Summary),
		Language:    strings.TrimSpace(info.LanguageISO),
		Publisher:   strings.TrimSpace(info.Publisher),
		Subjects:    split(info.Genre),
		Series:      series,
	}
	if series != "" {
		out.SeriesIndex = epub.ParseSeriesIndex(number)
	}
	if info.Year > 0 {
		out.Published = fmt.Sprintf("%04d", info.Year)
		if info.Month >= 1 && info.Month <= 12 {
			out.Published += fmt.Sprintf("-%02d", info.Month)
			if info.Day >= 1 && info.Day <= 31 {
				out.Published += fmt.Sprintf("-%02d", info.Day)
			}
		}
	}
	// A GTIN is an ISBN only for books, whose codes start with 978 or 979.
	code := strings.ReplaceAll(strings.TrimSpace(info.GTIN), "-", "")
	if _, err := strconv.ParseUint(code, 10, 64); err == nil && len(code) == 13 &&
		(strings.HasPrefix(code, "978") || strings.HasPrefix(code, "979")) {
		out.ISBN = code
	}
	return out
}

func split(list string) []string {
	var out []string
	for _, item := range strings.Split(list, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func first(list string) string {
	if items := split(list); len(items) > 0 {
		return items[0]
	}
	return ""
}
