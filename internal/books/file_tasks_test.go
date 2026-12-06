package books_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/storage"
)

const tinyCoverPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aWLsAAAAASUVORK5CYII="

func mustTinyPNG(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(tinyCoverPNGBase64)
	if err != nil {
		t.Fatalf("decode tiny png: %v", err)
	}
	return b
}

func makeDistinctPNG(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	c := color.RGBA{R: r, G: g, B: b, A: 255}
	for y := range 8 {
		for x := range 8 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

type testEXTH struct {
	typ  uint32
	data []byte
}

func buildTestPDB(name string, records [][]byte) []byte {
	hdr := make([]byte, 78)
	copy(hdr[0:32], name)
	copy(hdr[60:64], "BOOK")
	copy(hdr[64:68], "MOBI")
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

func buildTestMOBI6(t *testing.T, title, author, bodyHTML string, encryption uint16, coverPNG []byte) []byte {
	t.Helper()
	headerLen := uint32(232)
	rec := make([]byte, 16+headerLen)
	binary.BigEndian.PutUint16(rec[0:2], 1) // uncompressed
	binary.BigEndian.PutUint16(rec[8:10], 1)
	binary.BigEndian.PutUint16(rec[10:12], 4096)
	binary.BigEndian.PutUint16(rec[12:14], encryption)
	copy(rec[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec[20:24], headerLen)
	binary.BigEndian.PutUint32(rec[24:28], 2)
	binary.BigEndian.PutUint32(rec[28:32], 65001)
	binary.BigEndian.PutUint32(rec[36:40], 6)
	rec[95] = 9 // English

	exthRecs := []testEXTH{
		{typ: 100, data: []byte(author)},
		{typ: 503, data: []byte(title)},
	}
	extra := [][]byte{[]byte(bodyHTML)}
	if len(coverPNG) > 0 {
		binary.BigEndian.PutUint32(rec[108:112], 2)
		coverOff := make([]byte, 4)
		binary.BigEndian.PutUint32(coverOff, 0)
		exthRecs = append(exthRecs, testEXTH{typ: 201, data: coverOff})
		extra = append(extra, coverPNG)
	} else {
		binary.BigEndian.PutUint32(rec[108:112], 0xffffffff)
	}

	binary.BigEndian.PutUint32(rec[128:132], 0x40)
	var body bytes.Buffer
	for _, r := range exthRecs {
		_ = binary.Write(&body, binary.BigEndian, r.typ)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(r.data)))
		body.Write(r.data)
	}
	exth := make([]byte, 12+body.Len())
	copy(exth[0:4], "EXTH")
	binary.BigEndian.PutUint32(exth[4:8], uint32(len(exth)))
	binary.BigEndian.PutUint32(exth[8:12], uint32(len(exthRecs)))
	copy(exth[12:], body.Bytes())

	rec0 := append(rec, exth...)
	titleOff := uint32(len(rec0))
	binary.BigEndian.PutUint32(rec0[84:88], titleOff)
	binary.BigEndian.PutUint32(rec0[88:92], uint32(len(title)))
	rec0 = append(rec0, []byte(title)...)

	records := append([][]byte{rec0}, extra...)
	return buildTestPDB("SyntheticM6", records)
}

func encodeTestVarLen(v uint32) []byte {
	var tmp [4]byte
	n := 0
	for {
		tmp[n] = byte(v & 0x7f)
		n++
		v >>= 7
		if v == 0 || n == 4 {
			break
		}
	}
	out := make([]byte, n)
	for i := range n {
		out[i] = tmp[n-1-i]
	}
	out[n-1] |= 0x80
	return out
}

func buildTestINDX(tagDefs [][4]byte, entries []struct {
	name string
	ctrl []byte
	vals []uint32
}, cncxStrings []string) ([][]byte, []uint32) {
	var cncxRec []byte
	cncxOffsets := make([]uint32, len(cncxStrings))
	for i, s := range cncxStrings {
		cncxOffsets[i] = uint32(len(cncxRec))
		cncxRec = append(cncxRec, encodeTestVarLen(uint32(len(s)))...)
		cncxRec = append(cncxRec, []byte(s)...)
	}

	subHeaderLen := uint32(56)
	var dataBuf bytes.Buffer
	dataBuf.Write(make([]byte, subHeaderLen))
	entryOffsets := make([]uint16, len(entries))
	for i, e := range entries {
		entryOffsets[i] = uint16(dataBuf.Len())
		dataBuf.WriteByte(byte(len(e.name)))
		dataBuf.WriteString(e.name)
		dataBuf.Write(e.ctrl)
		for _, v := range e.vals {
			dataBuf.Write(encodeTestVarLen(v))
		}
	}
	idxtOff := uint32(dataBuf.Len())
	dataBuf.WriteString("IDXT")
	for _, off := range entryOffsets {
		_ = binary.Write(&dataBuf, binary.BigEndian, off)
	}
	subBytes := dataBuf.Bytes()
	copy(subBytes[0:4], "INDX")
	binary.BigEndian.PutUint32(subBytes[4:8], subHeaderLen)
	binary.BigEndian.PutUint32(subBytes[20:24], idxtOff)
	binary.BigEndian.PutUint32(subBytes[24:28], uint32(len(entries)))
	binary.BigEndian.PutUint32(subBytes[28:32], 65001)

	masterHeaderLen := uint32(56)
	tagxLen := uint32(12 + len(tagDefs)*4)
	master := make([]byte, masterHeaderLen+tagxLen)
	copy(master[0:4], "INDX")
	binary.BigEndian.PutUint32(master[4:8], masterHeaderLen)
	binary.BigEndian.PutUint32(master[24:28], 1)
	binary.BigEndian.PutUint32(master[28:32], 65001)
	if len(cncxStrings) > 0 {
		binary.BigEndian.PutUint32(master[52:56], 1)
	}
	copy(master[masterHeaderLen:masterHeaderLen+4], "TAGX")
	binary.BigEndian.PutUint32(master[masterHeaderLen+4:masterHeaderLen+8], tagxLen)
	numCtrl := uint32(1)
	for _, td := range tagDefs {
		if (td[3] & 1) != 0 {
			numCtrl++
		}
	}
	binary.BigEndian.PutUint32(master[masterHeaderLen+8:masterHeaderLen+12], numCtrl)
	for i, td := range tagDefs {
		copy(master[masterHeaderLen+12+uint32(i*4):], td[:])
	}

	recs := [][]byte{master, subBytes}
	if len(cncxStrings) > 0 {
		recs = append(recs, cncxRec)
	}
	return recs, cncxOffsets
}

func buildTestAZW3(t *testing.T, title, author, paragraph string, coverPNG []byte) []byte {
	t.Helper()
	skelHTML := `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>S</title></head><body aid="B0"></body></html>`
	insertOff := uint32(strings.Index(skelHTML, `</body>`))
	fragHTML := `<p id="p1">` + paragraph + `</p>`
	textStream := []byte(skelHTML + fragHTML)

	fdstRec := make([]byte, 12+8)
	copy(fdstRec[0:4], "FDST")
	binary.BigEndian.PutUint32(fdstRec[8:12], 1)
	binary.BigEndian.PutUint32(fdstRec[12:16], 0)
	binary.BigEndian.PutUint32(fdstRec[16:20], uint32(len(textStream)))

	skelRecs, _ := buildTestINDX(
		[][4]byte{
			{1, 1, 0x01, 0},
			{6, 2, 0x02, 0},
		},
		[]struct {
			name string
			ctrl []byte
			vals []uint32
		}{
			{
				name: "SKEL0000000000",
				ctrl: []byte{0x03},
				vals: []uint32{1, 0, uint32(len(skelHTML))},
			},
		},
		nil,
	)

	fragRecs, _ := buildTestINDX(
		[][4]byte{
			{2, 1, 0x01, 0},
			{4, 1, 0x02, 0},
			{6, 2, 0x04, 0},
		},
		[]struct {
			name string
			ctrl []byte
			vals []uint32
		}{
			{
				name: string([]byte{
					byte('0' + (insertOff/100)%10),
					byte('0' + (insertOff/10)%10),
					byte('0' + insertOff%10),
				}),
				ctrl: []byte{0x07},
				vals: []uint32{0, 0, 0, uint32(len(fragHTML))},
			},
		},
		[]string{"body[@aid='B0']"},
	)

	// Record layout:
	// 0: rec0, 1: textStream, 2: fdstRec, 3..4: skelRecs, 5..7: fragRecs, 8: coverPNG
	headerLen := uint32(248)
	rec := make([]byte, 16+headerLen)
	binary.BigEndian.PutUint16(rec[0:2], 1)
	binary.BigEndian.PutUint16(rec[8:10], 1)
	binary.BigEndian.PutUint16(rec[10:12], 4096)
	copy(rec[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec[20:24], headerLen)
	binary.BigEndian.PutUint32(rec[24:28], 2)
	binary.BigEndian.PutUint32(rec[28:32], 65001)
	binary.BigEndian.PutUint32(rec[36:40], 8)
	rec[95] = 9
	binary.BigEndian.PutUint32(rec[108:112], 8)
	binary.BigEndian.PutUint32(rec[112:116], 0xffffffff)
	binary.BigEndian.PutUint32(rec[192:196], 2)
	binary.BigEndian.PutUint32(rec[196:200], 1)
	binary.BigEndian.PutUint32(rec[244:248], 0xffffffff)
	binary.BigEndian.PutUint32(rec[248:252], 5)
	binary.BigEndian.PutUint32(rec[252:256], 3)
	binary.BigEndian.PutUint32(rec[260:264], 0xffffffff)

	exthRecs := []testEXTH{
		{typ: 100, data: []byte(author)},
		{typ: 503, data: []byte(title)},
	}
	if len(coverPNG) > 0 {
		coverOff := make([]byte, 4)
		binary.BigEndian.PutUint32(coverOff, 0)
		exthRecs = append(exthRecs, testEXTH{typ: 201, data: coverOff})
	}
	binary.BigEndian.PutUint32(rec[128:132], 0x40)
	var body bytes.Buffer
	for _, r := range exthRecs {
		_ = binary.Write(&body, binary.BigEndian, r.typ)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(r.data)))
		body.Write(r.data)
	}
	exth := make([]byte, 12+body.Len())
	copy(exth[0:4], "EXTH")
	binary.BigEndian.PutUint32(exth[4:8], uint32(len(exth)))
	binary.BigEndian.PutUint32(exth[8:12], uint32(len(exthRecs)))
	copy(exth[12:], body.Bytes())

	rec0 := append(rec, exth...)
	titleOff := uint32(len(rec0))
	binary.BigEndian.PutUint32(rec0[84:88], titleOff)
	binary.BigEndian.PutUint32(rec0[88:92], uint32(len(title)))
	rec0 = append(rec0, []byte(title)...)

	records := [][]byte{rec0, textStream, fdstRec}
	records = append(records, skelRecs...)
	records = append(records, fragRecs...)
	if len(coverPNG) > 0 {
		records = append(records, coverPNG)
	}
	return buildTestPDB("SyntheticKF8", records)
}

func (e *readingEnv) uploadBookMultipart(method, path, fieldName, filename string, data []byte) (*http.Response, []byte) {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(fieldName, filename)
	if err != nil {
		e.t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		e.t.Fatalf("write multipart: %v", err)
	}
	_ = mw.Close()

	req, err := http.NewRequest(method, e.srv.URL+path, &buf)
	if err != nil {
		e.t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Origin", e.srv.URL)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

type testBookFile struct {
	ID           string `json:"id"`
	Format       string `json:"format"`
	RelativePath string `json:"relativePath"`
}

func (e *readingEnv) listBookFiles(bookID string) []testBookFile {
	e.t.Helper()
	var out struct {
		Data struct {
			Files []testBookFile `json:"files"`
		} `json:"data"`
	}
	e.do(http.MethodGet, "/api/books/"+bookID+"/files", nil, &out)
	return out.Data.Files
}

type fileTasksResp struct {
	Data struct {
		LatestConversion *books.BookFileTaskDTO  `json:"latestConversion"`
		Tasks            []books.BookFileTaskDTO `json:"tasks"`
	} `json:"data"`
}

func (e *readingEnv) getFileTasks(bookID string) fileTasksResp {
	e.t.Helper()
	var out fileTasksResp
	e.do(http.MethodGet, "/api/books/"+bookID+"/file-tasks", nil, &out)
	return out
}

func (e *readingEnv) attachFile(bookID, filename string, data []byte) {
	e.t.Helper()
	resp, raw := e.uploadBookMultipart(http.MethodPost, "/api/books/"+bookID+"/files", "file", filename, data)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("attach %s: status=%d body=%s", filename, resp.StatusCode, raw)
	}
}

func (e *readingEnv) setReadingPosition(bookID, cfi string, progress float64) {
	e.t.Helper()
	resp, raw := e.requestJSON(http.MethodPut, "/api/books/"+bookID+"/reading-position", map[string]any{
		"location": cfi,
		"progress": progress,
	})
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("PUT reading-position: status=%d body=%s", resp.StatusCode, raw)
	}
}

func (e *readingEnv) getReadingPosition(bookID string) *string {
	e.t.Helper()
	var out struct {
		Data struct {
			Location *string `json:"location"`
		} `json:"data"`
	}
	e.do(http.MethodGet, "/api/books/"+bookID+"/reading-position", nil, &out)
	return out.Data.Location
}

func (e *readingEnv) addProgressLog(bookID string, pct float64) {
	e.t.Helper()
	resp, raw := e.requestJSON(http.MethodPost, "/api/books/"+bookID+"/progress-logs", map[string]any{
		"progressPercent": pct,
	})
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("POST progress-logs: status=%d body=%s", resp.StatusCode, raw)
	}
}

func TestConvertMOBIAndAZW3ToEPUBEndToEnd(t *testing.T) {
	ctx := context.Background()
	env := newReadingEnv(t)

	// 1. MOBI6 conversion with catalog metadata + disk cover override.
	embeddedCover := mustTinyPNG(t)
	catalogCover := makeDistinctPNG(t, 20, 140, 220)
	mobiBytes := buildTestMOBI6(
		t,
		"Original MOBI Title",
		"Original MOBI Author",
		"<html><body><h1>Chapter One</h1><p>Hello from MOBI6.</p></body></html>",
		0,
		embeddedCover,
	)

	bookID := env.book("Original MOBI Title")
	env.attachFile(bookID, "sample.mobi", mobiBytes)

	// Update catalog metadata and upload a distinct cover on disk.
	env.do(http.MethodPut, "/api/books/"+bookID, map[string]any{
		"title":    "Catalog Revised Title",
		"authors":  []string{"Catalog Primary Author", "Catalog Co-Author"},
		"language": "fr",
	}, nil)
	coverResp, coverRaw := env.uploadBookMultipart(http.MethodPost, "/api/books/"+bookID+"/cover", "file", "cover.png", catalogCover)
	if coverResp.StatusCode != http.StatusOK {
		t.Fatalf("upload cover: status=%d body=%s", coverResp.StatusCode, coverRaw)
	}

	filesBefore := env.listBookFiles(bookID)
	if len(filesBefore) != 1 || filesBefore[0].Format != "mobi" {
		t.Fatalf("filesBefore = %+v, want 1 mobi", filesBefore)
	}
	mobiFile := filesBefore[0]

	// Enqueue conversion.
	resp, raw := env.requestJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
		"sourceFileId":    mobiFile.ID,
		"replaceExisting": false,
	})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST conversions status = %d, want 202 (%s)", resp.StatusCode, raw)
	}
	var created struct {
		Data struct {
			Task books.BookFileTaskDTO `json:"task"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatalf("unmarshal conversion response: %v", err)
	}
	if created.Data.Task.Status != books.FileTaskStatusQueued || created.Data.Task.Kind != books.FileTaskKindConvertEPUB {
		t.Fatalf("created task = %+v", created.Data.Task)
	}

	// Second request while queued must be rejected with 409 conversion_in_progress.
	dupResp, dupBody := env.doJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
		"sourceFileId":    mobiFile.ID,
		"replaceExisting": false,
	})
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate conversion status = %d, want 409", dupResp.StatusCode)
	}
	if dataMap, _ := dupBody["data"].(map[string]any); dataMap["code"] != "conversion_in_progress" {
		t.Fatalf("duplicate conversion code = %v, want conversion_in_progress", dupBody)
	}

	// Drive background runner deterministically.
	if err := env.booksSvc.ProcessPendingFileTasks(ctx); err != nil {
		t.Fatalf("ProcessPendingFileTasks: %v", err)
	}

	tasks := env.getFileTasks(bookID)
	if tasks.Data.LatestConversion == nil || tasks.Data.LatestConversion.Status != books.FileTaskStatusSucceeded {
		t.Fatalf("latestConversion = %+v, want succeeded", tasks.Data.LatestConversion)
	}

	filesAfter := env.listBookFiles(bookID)
	var epubFile *testBookFile
	for i := range filesAfter {
		if filesAfter[i].Format == "epub" {
			epubFile = &filesAfter[i]
		}
	}
	if epubFile == nil {
		t.Fatalf("expected attached EPUB file, got %+v", filesAfter)
	}

	// Verify EPUB is valid and carries catalog title, author, language, and cover.
	epubAbs, err := storage.ResolveUnderLibrary(env.lib, epubFile.RelativePath)
	if err != nil {
		t.Fatalf("ResolveUnderLibrary epub: %v", err)
	}
	epubBytes, err := os.ReadFile(epubAbs)
	if err != nil {
		t.Fatalf("read epub: %v", err)
	}
	parsed, err := epub.ReadUpload(epubBytes, "Fallback", true)
	if err != nil {
		t.Fatalf("epub.ReadUpload failed: %v", err)
	}
	if parsed.Metadata.Title != "Catalog Revised Title" {
		t.Fatalf("EPUB title = %q, want Catalog Revised Title", parsed.Metadata.Title)
	}
	if !strings.Contains(parsed.Metadata.Author, "Catalog Primary Author") {
		t.Fatalf("EPUB author = %q, want Catalog Primary Author", parsed.Metadata.Author)
	}
	if parsed.Metadata.Language != "fr" {
		t.Fatalf("EPUB language = %q, want fr", parsed.Metadata.Language)
	}
	if parsed.Cover == nil || !bytes.Equal(parsed.Cover.Data, catalogCover) {
		t.Fatalf("expected catalog cover embedded in EPUB")
	}

	// Verify source MOBI bytes were not modified.
	mobiAbs, err := storage.ResolveUnderLibrary(env.lib, mobiFile.RelativePath)
	if err != nil {
		t.Fatalf("ResolveUnderLibrary mobi: %v", err)
	}
	gotMobi, err := os.ReadFile(mobiAbs)
	if err != nil {
		t.Fatalf("read mobi: %v", err)
	}
	if !bytes.Equal(gotMobi, mobiBytes) {
		t.Fatalf("source MOBI file bytes changed during conversion")
	}

	// 2. AZW3 (KF8) conversion with embedded cover fallback (no disk cover uploaded).
	azw3Bytes := buildTestAZW3(t, "KF8 Source Title", "KF8 Author", "Hello from AZW3.", embeddedCover)
	azw3BookID := env.book("KF8 Catalog Title")
	env.attachFile(azw3BookID, "sample.azw3", azw3Bytes)
	azw3Files := env.listBookFiles(azw3BookID)
	if len(azw3Files) != 1 || azw3Files[0].Format != "azw3" {
		t.Fatalf("azw3Files = %+v", azw3Files)
	}

	azw3Resp, azw3Raw := env.requestJSON(http.MethodPost, "/api/books/"+azw3BookID+"/conversions", map[string]any{
		"sourceFileId":    azw3Files[0].ID,
		"replaceExisting": false,
	})
	if azw3Resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST azw3 conversion status = %d (%s)", azw3Resp.StatusCode, azw3Raw)
	}
	if err := env.booksSvc.ProcessPendingFileTasks(ctx); err != nil {
		t.Fatalf("ProcessPendingFileTasks azw3: %v", err)
	}
	azw3Tasks := env.getFileTasks(azw3BookID)
	if azw3Tasks.Data.LatestConversion == nil || azw3Tasks.Data.LatestConversion.Status != books.FileTaskStatusSucceeded {
		t.Fatalf("azw3 latestConversion = %+v", azw3Tasks.Data.LatestConversion)
	}
	azw3FilesAfter := env.listBookFiles(azw3BookID)
	var azw3EPUB *testBookFile
	for i := range azw3FilesAfter {
		if azw3FilesAfter[i].Format == "epub" {
			azw3EPUB = &azw3FilesAfter[i]
		}
	}
	if azw3EPUB == nil {
		t.Fatalf("expected attached EPUB from AZW3, got %+v", azw3FilesAfter)
	}
	azw3EPUBAbs, err := storage.ResolveUnderLibrary(env.lib, azw3EPUB.RelativePath)
	if err != nil {
		t.Fatalf("ResolveUnderLibrary azw3 epub: %v", err)
	}
	azw3EPUBBytes, err := os.ReadFile(azw3EPUBAbs)
	if err != nil {
		t.Fatalf("read azw3 epub: %v", err)
	}
	azw3Parsed, err := epub.ReadUpload(azw3EPUBBytes, "Fallback", true)
	if err != nil {
		t.Fatalf("epub.ReadUpload azw3: %v", err)
	}
	if azw3Parsed.Metadata.Title != "KF8 Catalog Title" {
		t.Fatalf("AZW3 EPUB title = %q, want KF8 Catalog Title", azw3Parsed.Metadata.Title)
	}
	if azw3Parsed.Cover == nil || !bytes.Equal(azw3Parsed.Cover.Data, embeddedCover) {
		t.Fatalf("expected embedded AZW3 cover fallback in EPUB")
	}
	azw3Abs, err := storage.ResolveUnderLibrary(env.lib, azw3Files[0].RelativePath)
	if err != nil {
		t.Fatalf("ResolveUnderLibrary azw3: %v", err)
	}
	gotAZW3, err := os.ReadFile(azw3Abs)
	if err != nil || !bytes.Equal(gotAZW3, azw3Bytes) {
		t.Fatalf("source AZW3 file modified or unreadable: err=%v", err)
	}
}

func TestConvertDRMProtectedMOBIFailsAndKeepsExistingEPUB(t *testing.T) {
	ctx := context.Background()
	env := newReadingEnv(t)

	bookID := env.book("Protected Book")
	origEPUB := makeTestEPUBBytes(t, "Protected Book", "Author")
	drmMOBI := buildTestMOBI6(t, "Protected Book", "Author", "<html><body>secret</body></html>", 2, nil)

	env.attachFile(bookID, "existing.epub", origEPUB)
	env.attachFile(bookID, "locked.mobi", drmMOBI)
	env.setReadingPosition(bookID, "epubcfi(/6/2!/4/2/1:0)", 42)

	var mobiID, epubRelPath string
	for _, f := range env.listBookFiles(bookID) {
		if f.Format == "mobi" {
			mobiID = f.ID
		}
		if f.Format == "epub" {
			epubRelPath = f.RelativePath
		}
	}

	resp, raw := env.requestJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
		"sourceFileId":    mobiID,
		"replaceExisting": true,
	})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST drm conversion status = %d (%s)", resp.StatusCode, raw)
	}
	if err := env.booksSvc.ProcessPendingFileTasks(ctx); err != nil {
		t.Fatalf("ProcessPendingFileTasks: %v", err)
	}

	tasks := env.getFileTasks(bookID)
	lc := tasks.Data.LatestConversion
	if lc == nil || lc.Status != books.FileTaskStatusFailed {
		t.Fatalf("latestConversion = %+v, want failed", lc)
	}
	const wantErr = "This file is DRM-protected and cannot be converted."
	if lc.Error == nil || *lc.Error != wantErr {
		t.Fatalf("latestConversion.error = %v, want %q", lc.Error, wantErr)
	}

	// Existing EPUB and reading position must stay untouched.
	epubAbs, err := storage.ResolveUnderLibrary(env.lib, epubRelPath)
	if err != nil {
		t.Fatalf("ResolveUnderLibrary: %v", err)
	}
	gotEPUB, err := os.ReadFile(epubAbs)
	if err != nil || !bytes.Equal(gotEPUB, origEPUB) {
		t.Fatalf("existing EPUB was altered after failed conversion: err=%v", err)
	}
	if pos := env.getReadingPosition(bookID); pos == nil || *pos != "epubcfi(/6/2!/4/2/1:0)" {
		t.Fatalf("reading position after failed conversion = %v, want preserved", pos)
	}
}

func TestConvertReplaceExistingEPUBResetsReadingPositionsForAllReaders(t *testing.T) {
	ctx := context.Background()
	owner := newReadingEnv(t)
	reader := owner.newReader("Second Reader", "second-reader@example.invalid")

	bookID := owner.book("Shared Replacement Book")
	origEPUB := makeTestEPUBBytes(t, "Old Edition", "Author")
	mobiBytes := buildTestMOBI6(t, "New Edition", "Author", "<html><body><p>Updated text.</p></body></html>", 0, nil)

	owner.attachFile(bookID, "old.epub", origEPUB)
	owner.attachFile(bookID, "source.mobi", mobiBytes)

	// Both owner and reader record status, progress log, and reading position.
	owner.setStatus(bookID, map[string]any{"status": "reading", "startedAt": "2026-04-01"})
	owner.addProgressLog(bookID, 35)
	owner.setReadingPosition(bookID, "epubcfi(/6/2!/4/2/1:10)", 35)

	reader.setStatus(bookID, map[string]any{"status": "reading", "startedAt": "2026-04-02"})
	reader.addProgressLog(bookID, 60)
	reader.setReadingPosition(bookID, "epubcfi(/6/4!/4/2/1:20)", 60)

	var mobiID string
	for _, f := range owner.listBookFiles(bookID) {
		if f.Format == "mobi" {
			mobiID = f.ID
		}
	}

	// Without replaceExisting, API returns 409 epub_exists.
	conflictResp, conflictBody := owner.doJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
		"sourceFileId":    mobiID,
		"replaceExisting": false,
	})
	if conflictResp.StatusCode != http.StatusConflict {
		t.Fatalf("status without replaceExisting = %d, want 409", conflictResp.StatusCode)
	}
	if dataMap, _ := conflictBody["data"].(map[string]any); dataMap["code"] != "epub_exists" {
		t.Fatalf("conflict code = %v, want epub_exists", conflictBody)
	}
	if pos := owner.getReadingPosition(bookID); pos == nil {
		t.Fatalf("owner reading position cleared on 409 conflict")
	}

	// Confirm replacement.
	okResp, okRaw := owner.requestJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
		"sourceFileId":    mobiID,
		"replaceExisting": true,
	})
	if okResp.StatusCode != http.StatusAccepted {
		t.Fatalf("replaceExisting POST status = %d (%s)", okResp.StatusCode, okRaw)
	}
	if err := owner.booksSvc.ProcessPendingFileTasks(ctx); err != nil {
		t.Fatalf("ProcessPendingFileTasks: %v", err)
	}

	tasks := owner.getFileTasks(bookID)
	if tasks.Data.LatestConversion == nil || tasks.Data.LatestConversion.Status != books.FileTaskStatusSucceeded {
		t.Fatalf("latestConversion = %+v, want succeeded", tasks.Data.LatestConversion)
	}

	// Verify exact reading positions were cleared for BOTH readers.
	if pos := owner.getReadingPosition(bookID); pos != nil {
		t.Fatalf("owner reading position = %q, want nil after EPUB replacement", *pos)
	}
	if pos := reader.getReadingPosition(bookID); pos != nil {
		t.Fatalf("reader reading position = %q, want nil after EPUB replacement", *pos)
	}

	// Verify status and progress logs were preserved for BOTH readers.
	if owner.progressCount(bookID) != 1 || reader.progressCount(bookID) != 1 {
		t.Fatalf("progress counts = (%d, %d), want (1, 1)", owner.progressCount(bookID), reader.progressCount(bookID))
	}
	var readingStatusCount int
	if err := owner.db.QueryRow(`SELECT count(*) FROM user_book_status WHERE book_id = ? AND status = 'reading'`, bookID).Scan(&readingStatusCount); err != nil || readingStatusCount != 2 {
		t.Fatalf("reading status rows = (%d, %v), want 2", readingStatusCount, err)
	}

	// Verify the EPUB file was actually replaced with converted content.
	var epubRel string
	for _, f := range owner.listBookFiles(bookID) {
		if f.Format == "epub" {
			epubRel = f.RelativePath
		}
	}
	epubAbs, err := storage.ResolveUnderLibrary(owner.lib, epubRel)
	if err != nil {
		t.Fatalf("ResolveUnderLibrary: %v", err)
	}
	gotEPUB, err := os.ReadFile(epubAbs)
	if err != nil {
		t.Fatalf("read replaced epub: %v", err)
	}
	if bytes.Equal(gotEPUB, origEPUB) {
		t.Fatalf("EPUB bytes were not replaced")
	}
	if _, err := epub.ReadUpload(gotEPUB, "Fallback", false); err != nil {
		t.Fatalf("replaced EPUB invalid: %v", err)
	}
}

func TestManualEPUBReplacementResetsReadingPositions(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("Manual Replace Reader", "manual-replace@example.invalid")

	bookID := owner.book("Manual Replace Book")
	oldEPUB := makeTestEPUBBytes(t, "Old", "Author")
	newEPUB := makeTestEPUBBytes(t, "New", "Author")

	owner.attachFile(bookID, "book.epub", oldEPUB)
	files := owner.listBookFiles(bookID)
	if len(files) != 1 || files[0].Format != "epub" {
		t.Fatalf("files = %+v", files)
	}

	owner.setStatus(bookID, map[string]any{"status": "reading", "startedAt": "2026-04-01"})
	owner.addProgressLog(bookID, 25)
	owner.setReadingPosition(bookID, "epubcfi(/6/2!/4/2/1:4)", 25)

	reader.setStatus(bookID, map[string]any{"status": "reading", "startedAt": "2026-04-02"})
	reader.addProgressLog(bookID, 50)
	reader.setReadingPosition(bookID, "epubcfi(/6/2!/4/2/1:8)", 50)

	resp, raw := owner.uploadBookMultipart(http.MethodPut, "/api/books/"+bookID+"/files/"+files[0].ID, "file", "replacement.epub", newEPUB)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT replace epub status = %d (%s)", resp.StatusCode, raw)
	}

	if pos := owner.getReadingPosition(bookID); pos != nil {
		t.Fatalf("owner position = %q, want nil", *pos)
	}
	if pos := reader.getReadingPosition(bookID); pos != nil {
		t.Fatalf("reader position = %q, want nil", *pos)
	}
	if owner.progressCount(bookID) != 1 || reader.progressCount(bookID) != 1 {
		t.Fatalf("progress counts = (%d, %d), want (1, 1)", owner.progressCount(bookID), reader.progressCount(bookID))
	}
	var statusCount int
	if err := owner.db.QueryRow(`SELECT count(*) FROM user_book_status WHERE book_id = ? AND status = 'reading'`, bookID).Scan(&statusCount); err != nil || statusCount != 2 {
		t.Fatalf("statusCount = (%d, %v), want 2", statusCount, err)
	}
}

func TestFileTaskRunnerStartupRecoveryAndQueuedProcessing(t *testing.T) {
	env := newReadingEnv(t)
	bookID := env.book("Startup Recovery Book")
	mobiBytes := buildTestMOBI6(t, "Startup Recovery Book", "Author", "<html><body><p>Recovered.</p></body></html>", 0, nil)
	env.attachFile(bookID, "book.mobi", mobiBytes)
	mobiFile := env.listBookFiles(bookID)[0]

	// Seed a stale running task from a crashed prior server and a queued task waiting to run.
	now := time.Now().UTC().Unix()
	if _, err := env.db.Exec(`
		INSERT INTO book_file_tasks (
			id, book_id, kind, source_file_id, target_format,
			replace_existing, status, error, requested_by,
			created_at, started_at, finished_at, updated_at
		) VALUES
			('stale-task', ?, 'convert_epub', ?, 'epub', 0, 'running', NULL, NULL, ?, ?, NULL, ?),
			('queued-task', ?, 'convert_epub', ?, 'epub', 0, 'queued', NULL, NULL, ?, NULL, NULL, ?)
	`, bookID, mobiFile.ID, now-10, now-9, now-9,
		bookID, mobiFile.ID, now-5, now-5); err != nil {
		t.Fatalf("seed tasks: %v", err)
	}

	runCtx, cancel := context.WithCancel(context.Background())
	env.booksSvc.Start(runCtx, nil)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var status string
		if err := env.db.QueryRow(`SELECT status FROM book_file_tasks WHERE id = 'queued-task'`).Scan(&status); err == nil && status == books.FileTaskStatusSucceeded {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	env.booksSvc.Wait()

	var staleStatus, staleErr string
	if err := env.db.QueryRow(`SELECT status, COALESCE(error, '') FROM book_file_tasks WHERE id = 'stale-task'`).Scan(&staleStatus, &staleErr); err != nil {
		t.Fatalf("query stale-task: %v", err)
	}
	if staleStatus != books.FileTaskStatusFailed || staleErr != "Interrupted by server restart. Retry to run again." {
		t.Fatalf("stale-task = (%q, %q), want failed with restart message", staleStatus, staleErr)
	}

	var queuedStatus string
	if err := env.db.QueryRow(`SELECT status FROM book_file_tasks WHERE id = 'queued-task'`).Scan(&queuedStatus); err != nil {
		t.Fatalf("query queued-task: %v", err)
	}
	if queuedStatus != books.FileTaskStatusSucceeded {
		t.Fatalf("queued-task status = %q, want succeeded", queuedStatus)
	}
}

func TestFileTasksPermissionsAndVisibility(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("Read Only", "readonly-convert@example.invalid")
	blockedEditor := owner.newReader("Blocked Editor", "blocked-editor@example.invalid")
	if _, err := owner.db.Exec(`UPDATE users SET role = 'editor' WHERE email = 'blocked-editor@example.invalid'`); err != nil {
		t.Fatalf("promote blocked editor: %v", err)
	}

	bookID := owner.book("Permission Test Book")
	mobiBytes := buildTestMOBI6(t, "Permission Test Book", "Author", "<html><body><p>Hi</p></body></html>", 0, nil)
	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")
	owner.attachFile(bookID, "book.mobi", mobiBytes)
	owner.attachFile(bookID, "book.pdf", pdfBytes)

	var mobiID, pdfID string
	for _, f := range owner.listBookFiles(bookID) {
		if f.Format == "mobi" {
			mobiID = f.ID
		}
		if f.Format == "pdf" {
			pdfID = f.ID
		}
	}

	// Reader can view file-tasks on a visible book, but gets 403 on POST conversions.
	if resp, _ := reader.requestJSON(http.MethodGet, "/api/books/"+bookID+"/file-tasks", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("reader GET file-tasks = %d, want 200", resp.StatusCode)
	}
	if resp, _ := reader.requestJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
		"sourceFileId":    mobiID,
		"replaceExisting": false,
	}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader POST conversions = %d, want 403", resp.StatusCode)
	}

	// Invalid source format (PDF) returns 400.
	if resp, _ := owner.requestJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
		"sourceFileId":    pdfID,
		"replaceExisting": false,
	}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("owner POST pdf conversion = %d, want 400", resp.StatusCode)
	}

	// Hide book via tag block rule for both reader and blockedEditor.
	for _, stmt := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-hidden', 'hidden-tag', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + bookID + `', 't-hidden')`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 't-hidden', 'block', 0 FROM users WHERE email IN ('readonly-convert@example.invalid', 'blocked-editor@example.invalid')`,
	} {
		if _, err := owner.db.Exec(stmt); err != nil {
			t.Fatalf("seed visibility rule: %v", err)
		}
	}

	for _, actor := range []*readingEnv{reader, blockedEditor} {
		if resp, _ := actor.requestJSON(http.MethodGet, "/api/books/"+bookID+"/file-tasks", nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("hidden book GET file-tasks = %d, want 404", resp.StatusCode)
		}
		if resp, _ := actor.requestJSON(http.MethodPost, "/api/books/"+bookID+"/conversions", map[string]any{
			"sourceFileId":    mobiID,
			"replaceExisting": false,
		}); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("hidden book POST conversions = %d, want 404", resp.StatusCode)
		}
	}
}
