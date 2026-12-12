package spines_test

import (
	"bytes"
	"encoding/json"
	"image/color"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/storage"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

// TestSpineRoutesShareFlowWithOwnMessages runs the bookshelf spine route and
// the mini cover spine route through the same requests and pins the parts
// that differ between them: messages, file names, settings, and DELETE.
func TestSpineRoutesShareFlowWithOwnMessages(t *testing.T) {
	opened, libDir, handler, owner, reader, bookID := setupSpineTestEnv(t)
	png := testfixture.SolidPNG(t, 150, 450, color.RGBA{R: 30, G: 90, B: 160, A: 255})
	const edits = `{"left":0,"right":0,"top":0,"bottom":0,"stretch":true}`
	const settings = `{"spineSource":"mini","spineFit":"fit","spineOffset":0,"backStyle":"blur","orientation":"ltr","resolution":"high","bleedMm":2,"foldMarks":false,"trimMarks":true}`

	do := func(t *testing.T, method, path string, body io.Reader, contentType string, actor *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://example.invalid"+path, body)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		req.Header.Set("Origin", "http://example.invalid")
		if actor != nil {
			req.AddCookie(actor)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	post := func(t *testing.T, path string, withFile bool, revision, settingsPart string) *httptest.ResponseRecorder {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if withFile {
			fw, _ := mw.CreateFormFile("file", "spine.png")
			_, _ = fw.Write(png)
		}
		_ = mw.WriteField("revision", revision)
		_ = mw.WriteField("edits", edits)
		if settingsPart != "" {
			_ = mw.WriteField("settings", settingsPart)
		}
		_ = mw.Close()
		return do(t, http.MethodPost, path, &buf, mw.FormDataContentType(), owner)
	}
	del := func(t *testing.T, path, revision string) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"revision": revision})
		return do(t, http.MethodDelete, path, bytes.NewReader(body), "application/json", owner)
	}
	expect := func(t *testing.T, rec *httptest.ResponseRecorder, status int, message string) map[string]any {
		t.Helper()
		var got map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != status || (message != "" && got["message"] != message) {
			t.Fatalf("got %d %s, want %d %q", rec.Code, rec.Body, status, message)
		}
		return got
	}
	exists := func(t *testing.T, rel string) bool {
		t.Helper()
		abs, err := storage.ResolveUnderLibrary(libDir, rel)
		if err != nil {
			t.Fatal(err)
		}
		_, err = os.Stat(abs)
		return err == nil
	}

	// A settings-only mini cover row has no spine, so the mini spine route treats it as missing.
	if rec := do(t, http.MethodPut, "/api/books/"+bookID+"/mini-cover", strings.NewReader(`{"settings":`+settings+`}`), "application/json", owner); rec.Code != http.StatusOK {
		t.Fatalf("PUT mini-cover = %d %s", rec.Code, rec.Body)
	}

	routes := []struct {
		path, table, revCol, imageCol, sourceCol, fileBase string
		badVariant, missing, conflict                      string
		acceptsSettings                                    bool
	}{
		{
			path: "/spine", table: "book_spines", revCol: "revision", imageCol: "image_path", sourceCol: "original_path", fileBase: "spine",
			badVariant: "Invalid spine variant", missing: "No spine artwork", conflict: "Spine artwork changed. Reload before saving.",
		},
		{
			path: "/mini-cover/spine", table: "book_mini_covers", revCol: "spine_revision", imageCol: "spine_image_path", sourceCol: "spine_source_path", fileBase: "mini-spine",
			badVariant: "Invalid mini spine variant", missing: "No mini cover spine", conflict: "Mini cover spine changed. Reload before saving.",
			acceptsSettings: true,
		},
	}
	for _, route := range routes {
		t.Run(route.path, func(t *testing.T) {
			path := "/api/books/" + bookID + route.path

			expect(t, do(t, http.MethodGet, path+"?variant=thumbnail", nil, "", reader), http.StatusBadRequest, route.badVariant)
			expect(t, do(t, http.MethodGet, path, nil, "", reader), http.StatusNotFound, route.missing)
			expect(t, do(t, http.MethodGet, path+"?variant=source", nil, "", owner), http.StatusNotFound, route.missing)
			expect(t, do(t, http.MethodPut, path, strings.NewReader("{}"), "application/json", owner), http.StatusMethodNotAllowed, "Method not allowed")
			expect(t, post(t, path, false, "", ""), http.StatusBadRequest, "Choose a spine image")
			expect(t, post(t, path, true, "stale", ""), http.StatusConflict, route.conflict)
			expect(t, del(t, path, ""), http.StatusConflict, route.conflict)

			// The settings part is validated and saved only on the mini cover spine route.
			settingsPart := `{"bleedMm":7}`
			if route.acceptsSettings {
				expect(t, post(t, path, true, "", settingsPart), http.StatusBadRequest, "Invalid mini cover settings")
				settingsPart = settings
			}
			saved := expect(t, post(t, path, true, "", settingsPart), http.StatusOK, "")
			rev, _ := saved["revision"].(string)
			if _, hasSettings := saved["settings"]; rev == "" || hasSettings != route.acceptsSettings {
				t.Fatalf("POST response = %v", saved)
			}

			var imgRel, srcRel string
			if err := opened.DB.QueryRow(`SELECT `+route.imageCol+`, `+route.sourceCol+` FROM `+route.table+` WHERE book_id = ?`, bookID).Scan(&imgRel, &srcRel); err != nil {
				t.Fatal(err)
			}
			if filepath.Base(imgRel) != route.fileBase+".webp" || filepath.Base(srcRel) != route.fileBase+".source.png" || !exists(t, imgRel) || !exists(t, srcRel) {
				t.Fatalf("stored paths = %q %q", imgRel, srcRel)
			}
			src := do(t, http.MethodGet, path+"?variant=source", nil, "", owner)
			if src.Code != http.StatusOK || src.Header().Get("Content-Type") != "image/png" || !bytes.Equal(src.Body.Bytes(), png) {
				t.Fatalf("GET source = %d %v", src.Code, src.Header())
			}

			// An edits-only save re-renders from the stored source and needs the current revision.
			expect(t, post(t, path, false, "stale", ""), http.StatusConflict, route.conflict)
			resaved := expect(t, post(t, path, false, rev, ""), http.StatusOK, "")
			newRev, _ := resaved["revision"].(string)
			if newRev == "" || newRev == rev {
				t.Fatalf("edits-only POST response = %v", resaved)
			}
			expect(t, del(t, path, rev), http.StatusConflict, route.conflict)
			if got := expect(t, del(t, path, newRev), http.StatusOK, ""); got["success"] != true || len(got) != 1 {
				t.Fatalf("DELETE response = %v", got)
			}
			if exists(t, imgRel) || exists(t, srcRel) {
				t.Fatalf("DELETE left %q or %q on disk", imgRel, srcRel)
			}
			expect(t, do(t, http.MethodGet, path, nil, "", reader), http.StatusNotFound, route.missing)
			expect(t, del(t, path, newRev), http.StatusConflict, route.conflict)

			// DELETE removes the bookshelf spine row but keeps the mini cover row and its settings.
			var rows int
			_ = opened.DB.QueryRow(`SELECT COUNT(*) FROM `+route.table+` WHERE book_id = ? AND `+route.revCol+` = ''`, bookID).Scan(&rows)
			if rows != map[bool]int{false: 0, true: 1}[route.acceptsSettings] {
				t.Fatalf("%s rows with an empty revision after DELETE = %d", route.table, rows)
			}
		})
	}

	mini := do(t, http.MethodGet, "/api/books/"+bookID+"/mini-cover", nil, "", reader)
	if !strings.Contains(mini.Body.String(), `"hasSpine":false`) || !strings.Contains(mini.Body.String(), `"backStyle":"blur"`) {
		t.Fatalf("GET mini-cover after DELETE = %s", mini.Body)
	}

	// An empty stored source type is served as WebP on the mini route and as an empty type on the bookshelf route.
	if err := os.WriteFile(filepath.Join(libDir, "fixture.bin"), []byte("synthetic source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := opened.DB.Exec(`INSERT INTO book_spines (book_id, original_base64, original_type, image_base64, edits, revision, image_path, original_path)
		VALUES (?, '', '', '', '{}', 'r1', '', 'fixture.bin')`, bookID); err != nil {
		t.Fatal(err)
	}
	if _, err := opened.DB.Exec(`UPDATE book_mini_covers SET spine_revision = 'r1', spine_source_path = 'fixture.bin', spine_original_type = '' WHERE book_id = ?`, bookID); err != nil {
		t.Fatal(err)
	}
	for path, wantType := range map[string]string{"/spine": "", "/mini-cover/spine": "image/webp"} {
		rec := do(t, http.MethodGet, "/api/books/"+bookID+path+"?variant=source", nil, "", owner)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != wantType || rec.Body.String() != "synthetic source" {
			t.Fatalf("GET %s source = %d %q %q", path, rec.Code, rec.Header().Get("Content-Type"), rec.Body)
		}
	}
}
