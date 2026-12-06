package books_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/storage"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

func makeTestPNGBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 120, B: 200, A: 255})
		}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeTestMobiBytes(t *testing.T, title, author, description, publisher, published, isbn, lang string, subjects []string, cover []byte) []byte {
	t.Helper()

	type exthRec struct {
		typ  uint32
		data []byte
	}
	var exthRecs []exthRec
	addStr := func(typ uint32, val string) {
		if val != "" {
			exthRecs = append(exthRecs, exthRec{typ: typ, data: []byte(val)})
		}
	}
	addStr(503, title)
	addStr(100, author)
	addStr(101, publisher)
	addStr(103, description)
	addStr(104, isbn)
	addStr(106, published)
	addStr(524, lang)
	for _, s := range subjects {
		addStr(105, s)
	}

	var extraRecords [][]byte
	extraRecords = append(extraRecords, []byte("<html><body>hello</body></html>"))
	resourceStart := uint32(0xffffffff)
	if len(cover) > 0 {
		resourceStart = 2
		off := make([]byte, 4)
		binary.BigEndian.PutUint32(off, 0)
		exthRecs = append(exthRecs, exthRec{typ: 201, data: off})
		extraRecords = append(extraRecords, cover)
	}

	headerLen := uint32(232)
	rec0 := make([]byte, 16+headerLen)
	binary.BigEndian.PutUint16(rec0[0:2], 1)
	binary.BigEndian.PutUint16(rec0[8:10], 1)
	binary.BigEndian.PutUint16(rec0[10:12], 4096)
	copy(rec0[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec0[20:24], headerLen)
	binary.BigEndian.PutUint32(rec0[24:28], 2)
	binary.BigEndian.PutUint32(rec0[28:32], 65001)
	binary.BigEndian.PutUint32(rec0[32:36], 1001)
	binary.BigEndian.PutUint32(rec0[36:40], 6)
	binary.BigEndian.PutUint32(rec0[108:112], resourceStart)

	if len(exthRecs) > 0 {
		binary.BigEndian.PutUint32(rec0[128:132], 0x40)
		var body bytes.Buffer
		for _, r := range exthRecs {
			_ = binary.Write(&body, binary.BigEndian, r.typ)
			_ = binary.Write(&body, binary.BigEndian, uint32(8+len(r.data)))
			body.Write(r.data)
		}
		exthLen := uint32(12 + body.Len())
		exthHdr := make([]byte, 12)
		copy(exthHdr[0:4], "EXTH")
		binary.BigEndian.PutUint32(exthHdr[4:8], exthLen)
		binary.BigEndian.PutUint32(exthHdr[8:12], uint32(len(exthRecs)))
		rec0 = append(rec0, exthHdr...)
		rec0 = append(rec0, body.Bytes()...)
	}

	records := append([][]byte{rec0}, extraRecords...)
	hdr := make([]byte, 78)
	copy(hdr[0:32], "SyntheticMobi")
	copy(hdr[60:68], "BOOKMOBI")
	binary.BigEndian.PutUint16(hdr[76:78], uint16(len(records)))

	table := make([]byte, len(records)*8)
	offset := uint32(78 + len(table) + 2)
	for i, r := range records {
		binary.BigEndian.PutUint32(table[i*8:i*8+4], offset)
		offset += uint32(len(r))
	}

	var out bytes.Buffer
	out.Write(hdr)
	out.Write(table)
	out.Write([]byte{0, 0})
	for _, r := range records {
		out.Write(r)
	}
	return out.Bytes()
}

func TestReadUploadContentsDispatch(t *testing.T) {
	coverPNG := makeTestPNGBytes(t)
	mobiBytes := makeTestMobiBytes(
		t,
		"The Left Hand of Darkness",
		"Ursula K. Le Guin",
		"A winter world story.",
		"Ace Books",
		"1969-03",
		"9780441478125",
		"en-US",
		[]string{"Science Fiction", "Classics"},
		coverPNG,
	)

	for _, format := range []string{"mobi", "azw3"} {
		got, err := books.ReadUploadContents(format, mobiBytes, "fallback", true)
		if err != nil {
			t.Fatalf("ReadUploadContents(%s): %v", format, err)
		}
		if got.Metadata.Title != "The Left Hand of Darkness" {
			t.Fatalf("%s Title = %q", format, got.Metadata.Title)
		}
		if got.Metadata.Author != "Ursula K. Le Guin" {
			t.Fatalf("%s Author = %q", format, got.Metadata.Author)
		}
		if got.Metadata.Description != "A winter world story." {
			t.Fatalf("%s Description = %q", format, got.Metadata.Description)
		}
		if got.Metadata.Publisher != "Ace Books" {
			t.Fatalf("%s Publisher = %q", format, got.Metadata.Publisher)
		}
		if got.Metadata.Published != "1969-03" {
			t.Fatalf("%s Published = %q", format, got.Metadata.Published)
		}
		if got.Metadata.ISBN != "9780441478125" {
			t.Fatalf("%s ISBN = %q", format, got.Metadata.ISBN)
		}
		if got.Metadata.Language != "en-US" {
			t.Fatalf("%s Language = %q", format, got.Metadata.Language)
		}
		if !slices.Equal(got.Metadata.Subjects, []string{"Science Fiction", "Classics"}) {
			t.Fatalf("%s Subjects = %v", format, got.Metadata.Subjects)
		}
		if got.Cover == nil || got.Cover.MediaType != "image/png" || !bytes.Equal(got.Cover.Data, coverPNG) {
			t.Fatalf("%s unexpected cover: %+v", format, got.Cover)
		}
	}

	pdf, err := books.ReadUploadContents("pdf", testfixture.ClassicPDF(
		"/Title (File title) /Author (File author) /Subject (Overview) /Keywords (sample; PDF)", "", "",
	), "Fallback", true)
	if err != nil || pdf.Metadata.Title != "File title" || pdf.Metadata.Author != "File author" ||
		pdf.Metadata.Description != "Overview" || !slices.Equal(pdf.Metadata.Subjects, []string{"sample", "PDF"}) {
		t.Fatalf("unexpected embedded PDF metadata: %+v, %v", pdf, err)
	}
	pdfFallback, err := books.ReadUploadContents("pdf", []byte("%PDF-1.7"), "Manual", true)
	if err != nil {
		t.Fatalf("ReadUploadContents(pdf): %v", err)
	}
	if pdfFallback.Metadata.Title != "Manual" || pdfFallback.Metadata.Author != "Unknown Author" || pdfFallback.Cover != nil {
		t.Fatalf("unexpected pdf fallback: %+v", pdfFallback)
	}
}

func TestMobiUploadAndPerBookAttachValidation(t *testing.T) {
	env := newBooksTestEnv(t, "mobi-upload.db", "mobi-upload-secret-0123456789abcdef012345")
	srv, client, doJSON := env.srv, env.client, env.doJSON

	resp, _ := doJSON(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name":     "Owner",
		"email":    "owner@example.invalid",
		"password": "StrongPassword123!",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-up status = %d", resp.StatusCode)
	}

	uploadMultipart := func(url, filename string, payload []byte) (*http.Response, []byte) {
		var mp bytes.Buffer
		mw := multipart.NewWriter(&mp)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write(payload)
		_ = mw.Close()

		req, _ := http.NewRequest(http.MethodPost, url, &mp)
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("request %s: %v", url, err)
		}
		defer res.Body.Close()
		var body bytes.Buffer
		_, _ = body.ReadFrom(res.Body)
		return res, body.Bytes()
	}

	// 1. Valid MOBI upload extracts metadata, ISBN, subjects, and embedded cover.
	coverPNG := makeTestPNGBytes(t)
	validMobi := makeTestMobiBytes(
		t,
		"Solaris",
		"Stanislaw Lem",
		"Oceanic intelligence.",
		"Harcourt",
		"1961",
		"9780156027601",
		"en",
		[]string{"First Contact"},
		coverPNG,
	)

	upRes, upRaw := uploadMultipart(srv.URL+"/api/books/upload", "solaris.mobi", validMobi)
	if upRes.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", upRes.StatusCode, string(upRaw))
	}
	var upBody struct {
		Success bool `json:"success"`
		Data    struct {
			Results []struct {
				Success bool           `json:"success"`
				Error   string         `json:"error"`
				Book    map[string]any `json:"book"`
			} `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(upRaw, &upBody); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if len(upBody.Data.Results) != 1 || !upBody.Data.Results[0].Success {
		t.Fatalf("unexpected upload result: %s", string(upRaw))
	}
	bookMap := upBody.Data.Results[0].Book
	bookID, _ := bookMap["id"].(string)
	if bookID == "" {
		t.Fatalf("missing book id in %+v", bookMap)
	}
	if bookMap["title"] != "Solaris" {
		t.Fatalf("title = %v", bookMap["title"])
	}

	var dbTitle, dbDesc, dbLang, dbPub, dbCover, dbAuthor, dbISBN, dbGenre string
	if err := env.db.QueryRow(`SELECT title, description, language, published, cover_image_path FROM books WHERE id = ?`, bookID).
		Scan(&dbTitle, &dbDesc, &dbLang, &dbPub, &dbCover); err != nil {
		t.Fatalf("query book: %v", err)
	}
	if dbTitle != "Solaris" || dbDesc != "Oceanic intelligence." || dbLang != "en" || dbPub != "1961" || dbCover == "" {
		t.Fatalf("unexpected db book row: title=%q desc=%q lang=%q pub=%q cover=%q", dbTitle, dbDesc, dbLang, dbPub, dbCover)
	}
	coverAbs, err := storage.ResolveUnderLibrary(env.lib, dbCover)
	if err != nil {
		t.Fatalf("resolve cover: %v", err)
	}
	if _, err := os.Stat(coverAbs); err != nil {
		t.Fatalf("expected stored cover at %s: %v", coverAbs, err)
	}
	if err := env.db.QueryRow(`SELECT a.name FROM authors a JOIN book_authors ba ON ba.author_id = a.id WHERE ba.book_id = ?`, bookID).Scan(&dbAuthor); err != nil || dbAuthor != "Stanislaw Lem" {
		t.Fatalf("author = %q err=%v", dbAuthor, err)
	}
	if err := env.db.QueryRow(`SELECT value FROM book_identifiers WHERE book_id = ? AND type = 'isbn'`, bookID).Scan(&dbISBN); err != nil || dbISBN != "9780156027601" {
		t.Fatalf("isbn = %q err=%v", dbISBN, err)
	}
	if err := env.db.QueryRow(`SELECT g.name FROM genres g JOIN book_genres bg ON bg.genre_id = g.id WHERE bg.book_id = ?`, bookID).Scan(&dbGenre); err != nil || dbGenre != "First Contact" {
		t.Fatalf("genre = %q err=%v", dbGenre, err)
	}

	// 2. Invalid MOBI and AZW3 uploads return Invalid MOBI/AZW3 file.
	for _, filename := range []string{"broken.mobi", "broken.azw3"} {
		badRes, badRaw := uploadMultipart(srv.URL+"/api/books/upload", filename, []byte("not a valid mobi file"))
		if badRes.StatusCode != http.StatusOK {
			t.Fatalf("upload %s status = %d", filename, badRes.StatusCode)
		}
		var badBody struct {
			Data struct {
				Results []struct {
					Success bool   `json:"success"`
					Error   string `json:"error"`
				} `json:"results"`
			} `json:"data"`
		}
		if err := json.Unmarshal(badRaw, &badBody); err != nil {
			t.Fatalf("decode bad upload %s: %v", filename, err)
		}
		if len(badBody.Data.Results) != 1 || badBody.Data.Results[0].Success || badBody.Data.Results[0].Error != "Invalid MOBI/AZW3 file." {
			t.Fatalf("unexpected bad upload %s result: %s", filename, string(badRaw))
		}
	}

	// 3. Per-book file attach rejects invalid AZW3/MOBI with 400 and accepts valid AZW3.
	attachURL := srv.URL + "/api/books/" + bookID + "/files"
	badAttachRes, badAttachRaw := uploadMultipart(attachURL, "corrupt.azw3", []byte("corrupt azw3 payload"))
	if badAttachRes.StatusCode != http.StatusBadRequest || !strings.Contains(string(badAttachRaw), "Invalid MOBI/AZW3 file.") {
		t.Fatalf("expected 400 Invalid MOBI/AZW3 file., got %d %s", badAttachRes.StatusCode, string(badAttachRaw))
	}

	goodAttachRes, goodAttachRaw := uploadMultipart(attachURL, "solaris.azw3", validMobi)
	if goodAttachRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 attaching valid azw3, got %d %s", goodAttachRes.StatusCode, string(goodAttachRaw))
	}

	var azw3Rel string
	if err := env.db.QueryRow(`SELECT relative_path FROM book_files WHERE book_id = ? AND format = 'azw3'`, bookID).Scan(&azw3Rel); err != nil {
		t.Fatalf("expected azw3 row in book_files: %v", err)
	}
	if filepath.Ext(azw3Rel) != ".azw3" {
		t.Fatalf("unexpected azw3 relative_path: %q", azw3Rel)
	}
}
