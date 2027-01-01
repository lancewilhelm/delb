package mcp_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/testfixture"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// textEpub has one section for each body, named "Chapter N" in its contents.
func textEpub(t *testing.T, bodies ...string) []byte {
	t.Helper()
	var manifest, spine, nav strings.Builder
	files := map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
	}
	for i, body := range bodies {
		n := i + 1
		fmt.Fprintf(&manifest, `<item id="c%d" href="c%d.xhtml" media-type="application/xhtml+xml"/>`, n, n)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, n)
		fmt.Fprintf(&nav, `<li><a href="c%d.xhtml">Chapter %d</a></li>`, n, n)
		files[fmt.Sprintf("c%d.xhtml", n)] = `<html xmlns="http://www.w3.org/1999/xhtml"><body>` + body + `</body></html>`
	}
	files["nav.xhtml"] = `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><body><nav epub:type="toc"><ol>` + nav.String() + `</ol></nav></body></html>`
	files["book.opf"] = `<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Synthetic Tide</dc:title></metadata><manifest><item id="nav" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/>` + manifest.String() + `</manifest><spine>` + spine.String() + `</spine></package>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (e *mcpEnv) addFile(bookID, format string, data []byte) {
	e.t.Helper()
	rel := bookID + "/book." + format
	if err := os.MkdirAll(filepath.Join(e.lib, bookID), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.lib, rel), data, 0o644); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.db.Exec(`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES (?, ?, ?, ?, 0)`,
		"file-"+bookID, bookID, format, rel); err != nil {
		e.t.Fatal(err)
	}
}

func (e *mcpEnv) textConnection(user actorUser, canReadText bool) (id string, sess *sdkmcp.ClientSession) {
	e.t.Helper()
	status, raw := e.reqJSON(&user, http.MethodPost, "/api/mcp-connections", map[string]any{
		"name": "Text test", "canWrite": true, "canReadText": canReadText,
	})
	var out struct {
		ID, Token   string
		CanReadText bool
	}
	if status != http.StatusOK || json.Unmarshal(raw, &out) != nil || out.CanReadText != canReadText {
		e.t.Fatalf("create connection: HTTP %d", status)
	}
	return out.ID, e.connectMCP(out.Token)
}

func toolNames(t *testing.T, sess *sdkmcp.ClientSession) []string {
	t.Helper()
	tools, err := sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestMCPBookTextPermission(t *testing.T) {
	env := newMCPEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	other := env.signUp("Other", "other@example.invalid")
	bookID := createMetadataBook(t, env, owner, map[string]any{})
	env.addFile(bookID, "epub", textEpub(t, "<p>Hello.</p>"))
	id, client := env.textConnection(owner, false)

	textTools := []string{"list_book_sections", "search_book_text", "read_book_section"}
	check := func(want bool) {
		t.Helper()
		names := toolNames(t, client)
		for _, tool := range textTools {
			if slices.Contains(names, tool) != want {
				t.Fatalf("%s listed = %v, want %v", tool, !want, want)
			}
		}
		if got := callToolJSON(t, client, "get_library_access", nil)["connectionCanReadText"]; got != want {
			t.Fatalf("connectionCanReadText = %v, want %v", got, want)
		}
		_, err := client.CallTool(context.Background(), &sdkmcp.CallToolParams{
			Name: "read_book_section", Arguments: map[string]any{"bookId": bookID, "section": 1},
		})
		if (err == nil) != want {
			t.Fatalf("read_book_section error = %v, allowed = %v", err, want)
		}
	}
	patch := func(user actorUser, body map[string]any) int {
		body["id"] = id
		status, _ := env.reqJSON(&user, http.MethodPatch, "/api/mcp-connections", body)
		return status
	}
	check(false)
	if got := patch(other, map[string]any{"canReadText": true}); got != http.StatusNotFound {
		t.Fatalf("another account's PATCH = %d, want 404", got)
	}
	for _, body := range []map[string]any{{}, {"canReadText": nil}, {"canReadText": "yes"}} {
		if got := patch(owner, body); got != http.StatusBadRequest {
			t.Fatalf("PATCH %v = %d, want 400", body, got)
		}
	}
	check(false)
	if got := patch(owner, map[string]any{"canReadText": true}); got != http.StatusOK {
		t.Fatalf("PATCH = %d", got)
	}
	check(true)
	// Changing the other permission leaves this one alone.
	if got := patch(owner, map[string]any{"canEditMetadata": true}); got != http.StatusOK {
		t.Fatalf("PATCH = %d", got)
	}
	check(true)
	if got := patch(owner, map[string]any{"canReadText": false}); got != http.StatusOK {
		t.Fatalf("PATCH = %d", got)
	}
	check(false)
}

func TestMCPBookText(t *testing.T) {
	env := newMCPEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	_, client := env.textConnection(owner, true)
	bookID := createMetadataBook(t, env, owner, map[string]any{})
	filler := strings.Repeat("<p>Waves and wind.</p>", 2000) // 32,000 characters with line ends.
	env.addFile(bookID, "epub", textEpub(t,
		"<p>The <b>Café</b>\n of tides opens.</p>"+filler,
		filler+"<p>The CAFE closes.</p>",
		"<p>Epilogue at the café.</p>"+filler,
	))
	args := func(extra map[string]any) map[string]any {
		out := map[string]any{"bookId": bookID}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}

	outline := callToolJSON(t, client, "list_book_sections", args(nil))
	sections := outline["sections"].([]any)
	if outline["title"] != "Synthetic Tide" || len(sections) != 3 || outline["readerPosition"] != nil {
		t.Fatalf("outline = %v", outline)
	}
	if second := sections[1].(map[string]any); second["label"] != "Chapter 2" || second["section"] != 2.0 || second["startPercent"].(float64) < 33 {
		t.Fatalf("second section = %v", second)
	}

	// Case and accents do not matter, and offsets point into the section text.
	matches := func(extra map[string]any) []any {
		return callToolJSON(t, client, "search_book_text", args(extra))["matches"].([]any)
	}
	all := matches(map[string]any{"query": "cafe"})
	if len(all) != 3 {
		t.Fatalf("matches = %v", all)
	}
	closing := all[1].(map[string]any)
	if !strings.Contains(closing["snippet"].(string), "The CAFE closes.") {
		t.Fatalf("match = %v", closing)
	}
	read := callToolJSON(t, client, "read_book_section", args(map[string]any{"section": 2, "offset": closing["offset"]}))
	if read["text"] != "CAFE closes." || read["nextOffset"] != nil || read["pastReaderPosition"] != true {
		t.Fatalf("read = %v", read)
	}
	if got := matches(map[string]any{"query": "café of  tides"}); len(got) != 1 || got[0].(map[string]any)["offset"] != 4.0 {
		t.Fatalf("phrase matches = %v", got)
	}
	limited := callToolJSON(t, client, "search_book_text", args(map[string]any{"query": "waves", "limit": 5}))
	if len(limited["matches"].([]any)) != 5 || limited["more"] != true {
		t.Fatalf("limited search = %v", limited)
	}

	// 6,000 matches in all three sections come in pages that join up.
	type place struct{ section, offset float64 }
	seen := map[place]bool{}
	var last place
	next := map[string]any{"query": "waves", "limit": 50}
	for calls := 1; ; calls++ {
		page := callToolJSON(t, client, "search_book_text", args(next))
		for _, match := range page["matches"].([]any) {
			m := match.(map[string]any)
			at := place{m["section"].(float64), m["offset"].(float64)}
			if seen[at] || at.section < last.section || (at.section == last.section && at.offset < last.offset) {
				t.Fatalf("match %v after %v is a repeat or out of order", at, last)
			}
			seen[at], last = true, at
		}
		if page["more"] != true {
			if page["nextSection"] != nil || page["nextOffset"] != nil {
				t.Fatalf("the last page continues at %v, %v", page["nextSection"], page["nextOffset"])
			}
			break
		}
		if calls > 200 {
			t.Fatal("the search never ends")
		}
		next["startSection"], next["startOffset"] = page["nextSection"], page["nextOffset"]
	}
	if len(seen) != 6000 {
		t.Fatalf("%d matches in all, want 6,000", len(seen))
	}

	// Long sections come in parts that join up.
	first := callToolJSON(t, client, "read_book_section", args(map[string]any{"section": 1}))
	rest := callToolJSON(t, client, "read_book_section", args(map[string]any{"section": 1, "offset": first["nextOffset"]}))
	if len([]rune(first["text"].(string))) != 20000 || rest["nextOffset"] != nil ||
		!strings.HasSuffix(first["text"].(string)+rest["text"].(string), "Waves and wind.\nWaves and wind.") {
		t.Fatalf("parts: next %v, then %v", first["nextOffset"], rest["nextOffset"])
	}

	// Before the book is started, everything is past the reader's place.
	if got := matches(map[string]any{"query": "cafe", "untilReaderPosition": true}); len(got) != 0 {
		t.Fatalf("matches before starting = %v", got)
	}
	callToolJSON(t, client, "log_reading_progress", args(map[string]any{"progressPercent": 50}))
	at := callToolJSON(t, client, "list_book_sections", args(nil))["readerPosition"].(map[string]any)
	if offset := at["offset"].(float64); at["section"] != 2.0 || offset < 14000 || offset > 18000 {
		t.Fatalf("position at 50%% = %v", at)
	}
	if got := matches(map[string]any{"query": "cafe", "untilReaderPosition": true}); len(got) != 1 {
		t.Fatalf("matches up to 50%% = %v", got)
	}
	upTo := callToolJSON(t, client, "read_book_section", args(map[string]any{"section": 2, "untilReaderPosition": true}))
	if float64(len([]rune(upTo["text"].(string)))) != at["offset"] || upTo["nextOffset"] != nil || upTo["pastReaderPosition"] != false {
		t.Fatalf("read up to the reader: %v characters, next %v", len(upTo["text"].(string)), upTo["nextOffset"])
	}
	ahead := callToolJSON(t, client, "read_book_section", args(map[string]any{"section": 3, "untilReaderPosition": true}))
	if ahead["text"] != "" {
		t.Fatal("a section past the reader's place returned text")
	}

	// Bad input, and books without text.
	for _, extra := range []map[string]any{{"section": 0}, {"section": 4}, {"section": 1, "offset": -1}, {"section": 1, "untilReaderPosition": "yes"}} {
		callToolExpectErr(t, client, "read_book_section", args(extra))
	}
	callToolExpectErr(t, client, "search_book_text", args(map[string]any{"query": " \u0301 "}))
	for _, extra := range []map[string]any{{"startSection": 0}, {"startSection": 4}, {"startSection": 1.5}, {"startOffset": -1}, {"startOffset": "1"}} {
		extra["query"] = "cafe"
		callToolExpectErr(t, client, "search_book_text", args(extra))
	}
	pdf := createMetadataBook(t, env, owner, map[string]any{})
	env.addFile(pdf, "pdf", []byte("%PDF-1.4"))
	if got := callToolExpectErr(t, client, "list_book_sections", map[string]any{"bookId": pdf}); !strings.Contains(got, "no EPUB or PDF file") {
		t.Fatalf("PDF error = %q", got)
	}
}

func TestMCPBookTextFollowsVisibility(t *testing.T) {
	env := newMCPEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	reader := env.signUp("Reader", "reader@example.invalid")
	bookID := createMetadataBook(t, env, owner, map[string]any{"tags": []string{"Hidden"}})
	env.addFile(bookID, "epub", textEpub(t, "<p>Secret tide.</p>"))
	_, client := env.textConnection(reader, true)
	calls := map[string]map[string]any{
		"list_book_sections": {"bookId": bookID},
		"search_book_text":   {"bookId": bookID, "query": "secret"},
		"read_book_section":  {"bookId": bookID, "section": 1},
	}
	for name, args := range calls {
		callToolJSON(t, client, name, args)
	}
	if _, err := env.db.Exec(`
		INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT ?, t.id, 'block', 0 FROM tags t WHERE t.name = 'Hidden'
	`, reader.ID); err != nil {
		t.Fatal(err)
	}
	for name, args := range calls {
		if got := callToolExpectErr(t, client, name, args); got != "Book or shelf not found." {
			t.Fatalf("%s on a hidden book: %q", name, got)
		}
	}
}

func TestMCPPDFText(t *testing.T) {
	env := newMCPEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	_, client := env.textConnection(owner, true)

	bookID := createMetadataBook(t, env, owner, map[string]any{})
	env.addFile(bookID, "pdf", testfixture.TextPDF(
		[]testfixture.OutlineItem{{Title: "The Harbor", Page: 2}, {Title: "The Storm", Page: 4}},
		"Synthetic Tide", "The keeper lit the\nlamp.", "The lamp went out.", "A storm came.", "The lamp was found.",
	))
	args := func(extra map[string]any) map[string]any {
		extra["bookId"] = bookID
		return extra
	}
	outline := callToolJSON(t, client, "list_book_sections", args(map[string]any{}))
	raw, _ := json.Marshal(outline["sections"])
	if want := `[{"label":"Front matter","page":1,"section":1,"startPercent":0},{"label":"The Harbor","page":2,"section":2,"startPercent":20},{"label":"The Storm","page":4,"section":3,"startPercent":60}]`; string(raw) != want || outline["readerPosition"] != nil {
		t.Fatalf("outline = %v", outline)
	}
	read := callToolJSON(t, client, "read_book_section", args(map[string]any{"section": 2}))
	if read["text"] != "The keeper lit the\nlamp.\nThe lamp went out.\n" || read["pastReaderPosition"] != true {
		t.Fatalf("section = %v", read)
	}
	pages := func(until bool) (out []any) {
		found := callToolJSON(t, client, "search_book_text", args(map[string]any{"query": "the lamp", "untilReaderPosition": until}))
		for _, match := range found["matches"].([]any) {
			out = append(out, match.(map[string]any)["page"])
		}
		return out
	}
	if got := fmt.Sprint(pages(false), pages(true)); got != "[2 3 5] []" {
		t.Fatalf("pages with a match = %s", got)
	}
	// The reader has page 3 of 5 on screen.
	callToolJSON(t, client, "log_reading_progress", args(map[string]any{"progressPercent": 60}))
	if got := fmt.Sprint(pages(true)); got != "[2 3]" {
		t.Fatalf("pages before the reader = %s", got)
	}
	at := callToolJSON(t, client, "list_book_sections", args(map[string]any{}))["readerPosition"].(map[string]any)
	if at["section"] != 2.0 || at["offset"] != 44.0 {
		t.Fatalf("position = %v", at)
	}

	// A copy-protected or broken EPUB does not hide the PDF, and a scan has no text.
	if _, err := env.db.Exec(`UPDATE book_files SET id = 'pdf'`); err != nil {
		t.Fatal(err)
	}
	env.addFile(bookID, "epub", []byte("not an EPUB"))
	callToolJSON(t, client, "read_book_section", args(map[string]any{"section": 1}))
	scan := createMetadataBook(t, env, owner, map[string]any{"title": "Scan"})
	env.addFile(scan, "pdf", testfixture.TextPDF(nil, "", ""))
	result, err := client.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name: "list_book_sections", Arguments: map[string]any{"bookId": scan},
	})
	message, _ := json.Marshal(result)
	if err == nil && (!result.IsError || !strings.Contains(string(message), "scanned PDF")) {
		t.Fatalf("scan = %s", message)
	}
}
