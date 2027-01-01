package bookshelf_test

import (
	"bytes"
	"encoding/json"
	"image/color"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/bookshelf"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

type testEnv struct {
	t      *testing.T
	db     *db.OpenResult
	server *httptest.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	tmp := t.TempDir()
	opened := testfixture.OpenMigratedDB(t, tmp)

	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	secret := "test-bookshelf-secret-0123456789abcdef0123456789"
	libDir := filepath.Join(tmp, "library")
	authSvc := auth.NewService(auth.ServiceOptions{
		DB:     opened.DB,
		Secret: secret,
		Logger: discard,
	})
	booksSvc := books.NewService(books.ServiceOptions{
		DB:          opened.DB,
		AuthService: authSvc,
		LibraryDir:  libDir,
		Logger:      discard,
	})
	shelfSvc := bookshelf.NewService(bookshelf.ServiceOptions{
		DB:          opened.DB,
		AuthService: authSvc,
		TokenSecret: secret,
		Logger:      discard,
	})

	handler := httpapi.NewHandler(httpapi.RouterOptions{
		DB:          opened.DB,
		Logger:      discard,
		AuthService: authSvc,
		Services:    []httpapi.RouteRegistrar{booksSvc, shelfSvc},
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	return &testEnv{t: t, db: opened, server: srv}
}

type testUser struct {
	id     string
	email  string
	cookie string
}

func (e *testEnv) signUp(name, email string) testUser {
	e.t.Helper()
	id, cookie := testfixture.SignUp(e.t, e.server.URL, name, email, "very-strong-password-123456")
	return testUser{id: id, email: email, cookie: cookie}
}

func (e *testEnv) reqJSON(u *testUser, method, path string, payload any) (*http.Response, []byte) {
	e.t.Helper()
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.server.URL+path, body)
	req.Header.Set("Origin", e.server.URL)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if u != nil {
		req.Header.Set("Cookie", u.cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, raw
}

func TestGeometryParseReconcileAndCompose(t *testing.T) {
	// Parse rejects empty bookcases, duplicate books, overlapping items, oversized height.
	if bookshelf.ParseBookshelfJSON([]byte(`{"bookcases":[]}`)) != nil {
		t.Fatal("expected empty bookcases to fail")
	}
	valid := bookshelf.EmptyBookshelf()
	valid.Bookcases[0].Shelves[0].Items = []bookshelf.ShelfItem{
		{
			X:          2,
			Horizontal: false,
			Books: []bookshelf.ShelfBook{
				{ID: "a", Width: 30, Height: 200, ManualWidth: false, ManualHeight: false},
			},
		},
		{
			X:          32,
			Horizontal: false,
			Books: []bookshelf.ShelfBook{
				{ID: "b", Width: 30, Height: 200, ManualWidth: false, ManualHeight: false},
			},
		},
	}
	if bookshelf.ParseBookshelfStruct(valid) == nil {
		t.Fatal("expected valid shelf to parse")
	}
	valid.Bookcases[0].Shelves[0].Items[1].X = 31
	if bookshelf.ParseBookshelfStruct(valid) != nil {
		t.Fatal("expected overlapping items to fail")
	}
	valid.Bookcases[0].Shelves[0].Items[1].X = 32
	valid.Bookcases[0].Shelves[0].Height = 150
	if bookshelf.ParseBookshelfStruct(valid) != nil {
		t.Fatal("expected book taller than shelf to fail")
	}

	// Reconcile preserves gaps, appends returning books, updates auto width only when fitting.
	bs := bookshelf.EmptyBookshelf()
	bs.Bookcases[0].Shelves[0].Items = []bookshelf.ShelfItem{
		{X: 2, Horizontal: false, Books: []bookshelf.ShelfBook{{ID: "a", Width: 30, Height: 200}}},
		{X: 32, Horizontal: false, Books: []bookshelf.ShelfBook{{ID: "b", Width: 30, Height: 200}}},
		{X: 180, Horizontal: false, Books: []bookshelf.ShelfBook{{ID: "c", Width: 30, Height: 200, ManualWidth: true}}},
	}
	pages800 := 800
	rec, needsAdj, _ := bookshelf.ReconcileBookshelf(bs, []bookshelf.ShelfCatalogBook{
		{ID: "a", Pages: &pages800},
		{ID: "b"},
		{ID: "c", Pages: &pages800},
	})
	if len(needsAdj) != 1 || needsAdj[0] != "a" {
		t.Fatalf("needsAdj = %v, want [a]", needsAdj)
	}
	if rec.Bookcases[0].Shelves[0].Items[0].Books[0].Width != 30 {
		t.Fatalf("expected non-fitting book a to keep width 30")
	}
	if rec.Bookcases[0].Shelves[0].Items[2].Books[0].Width != 30 {
		t.Fatalf("expected manual book c to keep width 30")
	}

	// Compose handles staggered stacks and dormant/resized books without displacing unchanged books.
	geomRaw := []byte(`{"bookcases":[{"id":"case","width":340,"shelves":[{"id":"row","height":245,"items":[]}]}]}`)
	bx20, bx35 := 20, 35
	members := []bookshelf.BookLayoutEntry{
		{
			Book: bookshelf.ShelfBook{ID: "a", Width: 40, Height: 200},
			Placement: &bookshelf.BookPlacementAnchor{
				CaseID: "case", ShelfID: "row", StackID: "stack", X: 20, BookX: &bx20, Horizontal: true, Order: 0,
			},
		},
		{
			Book: bookshelf.ShelfBook{ID: "b", Width: 40, Height: 200},
			Placement: &bookshelf.BookPlacementAnchor{
				CaseID: "case", ShelfID: "row", StackID: "stack", X: 20, BookX: &bx35, Horizontal: true, Order: 1,
			},
		},
	}
	onlyB, _, err := bookshelf.ComposeBookshelfLayout(geomRaw, []bookshelf.BookLayoutEntry{members[1]}, "shelf")
	if err != nil {
		t.Fatalf("compose single: %v", err)
	}
	if onlyB.Bookcases[0].Shelves[0].Items[0].X != 35 {
		t.Fatalf("expected single visible stacked book at x=35, got %d", onlyB.Bookcases[0].Shelves[0].Items[0].X)
	}
	restored, _, err := bookshelf.ComposeBookshelfLayout(geomRaw, members, "shelf")
	if err != nil {
		t.Fatalf("compose restored: %v", err)
	}
	st := restored.Bookcases[0].Shelves[0].Items[0]
	if st.X != 20 || len(st.Books) != 2 || *st.Books[0].OffsetX != 0 || *st.Books[1].OffsetX != 15 {
		t.Fatalf("unexpected restored stack: %+v", st)
	}
}

func TestReconcileBookshelfCatalogChanges(t *testing.T) {
	bookItem := func(id string, x int) bookshelf.ShelfItem {
		return bookshelf.ShelfItem{
			X: x, Books: []bookshelf.ShelfBook{{ID: id, Width: 30, Height: 200}},
		}
	}

	t.Run("preserves gaps and appends restored books", func(t *testing.T) {
		layout := bookshelf.EmptyBookshelf()
		layout.Bookcases[0].Shelves[0].Items = []bookshelf.ShelfItem{
			bookItem("a", 2), bookItem("b", 100), bookItem("c", 200),
		}
		visible, _, _ := bookshelf.ReconcileBookshelf(layout, []bookshelf.ShelfCatalogBook{
			{ID: "a"}, {ID: "c"},
		})
		items := visible.Bookcases[0].Shelves[0].Items
		if len(items) != 2 || items[0].X != 2 || items[1].X != 200 {
			t.Fatalf("visible items = %+v, want a gap between x=2 and x=200", items)
		}
		restored, _, _ := bookshelf.ReconcileBookshelf(visible, []bookshelf.ShelfCatalogBook{
			{ID: "a"}, {ID: "b"}, {ID: "c"},
		})
		items = restored.Bookcases[0].Shelves[0].Items
		if len(items) != 3 || items[0].Books[0].ID != "a" || items[1].Books[0].ID != "c" || items[2].Books[0].ID != "b" {
			t.Fatalf("restored items = %+v, want a, c, b", items)
		}
	})

	t.Run("a new bookcase copies the last one and fits a tall book", func(t *testing.T) {
		layout := bookshelf.EmptyBookshelf()
		layout.Bookcases[0].Width = 120
		layout.Bookcases[0].Shelves = layout.Bookcases[0].Shelves[:2]
		for i := range layout.Bookcases[0].Shelves {
			layout.Bookcases[0].Shelves[i].Height = 150
		}
		size := bookshelf.BookDimensions{Width: 30, Height: 220, ManualWidth: true, ManualHeight: true}
		result, _, _ := bookshelf.ReconcileBookshelf(layout, []bookshelf.ShelfCatalogBook{{ID: "tall", Dimensions: &size}})
		if len(result.Bookcases) != 2 {
			t.Fatalf("bookcases = %d, want one new bookcase", len(result.Bookcases))
		}
		added := result.Bookcases[1]
		if added.Width != 120 || len(added.Shelves) != 2 || added.Shelves[0].Height != 234 || len(added.Shelves[0].Items) != 1 {
			t.Fatalf("new bookcase = %+v, want two shelves of 234 that are 120 wide", added)
		}
		if bookshelf.ParseBookshelfStruct(result) == nil {
			t.Fatal("reconciled layout must parse")
		}
	})

	t.Run("places new books from the first shelf with current dimensions", func(t *testing.T) {
		priorPages, pages := 100, 900
		auto := bookshelf.BookDimensions{Width: 24, Height: 200, SourcePages: &priorPages}
		manual := auto
		manual.ManualWidth = true
		layout, _, _ := bookshelf.ReconcileBookshelf(bookshelf.EmptyBookshelf(), []bookshelf.ShelfCatalogBook{
			{ID: "auto", Pages: &pages, Dimensions: &auto},
			{ID: "manual", Pages: &pages, Dimensions: &manual},
		})
		shelves := layout.Bookcases[0].Shelves
		if len(shelves[0].Items) != 2 || len(shelves[1].Items) != 0 || len(shelves[2].Items) != 0 {
			t.Fatalf("shelves = %+v, want both books on the first shelf", shelves)
		}
		first, second := shelves[0].Items[0].Books[0], shelves[0].Items[1].Books[0]
		if first.ID != "auto" || first.Width != 55 || first.SourcePages == nil || *first.SourcePages != 900 {
			t.Fatalf("automatic dimensions = %+v, want width 55 based on 900 pages", first)
		}
		if second.ID != "manual" || second.Width != 24 || !second.ManualWidth {
			t.Fatalf("manual dimensions = %+v, want manual width 24", second)
		}
		if bookshelf.ParseBookshelfStruct(layout) == nil {
			t.Fatal("reconciled layout must parse")
		}
	})

	t.Run("adds a bookcase when the last shelf is full", func(t *testing.T) {
		layout := bookshelf.EmptyBookshelf()
		layout.Bookcases[0].Shelves[2].Items = []bookshelf.ShelfItem{bookItem("existing", 300)}
		pages := 875
		layout, _, _ = bookshelf.ReconcileBookshelf(layout, []bookshelf.ShelfCatalogBook{
			{ID: "existing"}, {ID: "new", Pages: &pages},
		})
		if len(layout.Bookcases) != 2 {
			t.Fatalf("bookcases = %d, want 2", len(layout.Bookcases))
		}
		items := layout.Bookcases[0].Shelves[2].Items
		if len(items) != 1 || items[0].X != 300 {
			t.Fatalf("existing items = %+v, want existing book at x=300", items)
		}
		items = layout.Bookcases[1].Shelves[0].Items
		if len(items) != 1 || items[0].Books[0].ID != "new" {
			t.Fatalf("new items = %+v, want new book on the first shelf", items)
		}
	})
}

func TestUnifiedBookshelfLayoutsOnDemandAndConcurrency(t *testing.T) {
	env := newTestEnv(t)
	a := env.signUp("Alice", "alice@example.invalid")

	// Creating a personal shelf must NOT eagerly create a bookshelf_layouts row.
	resp, raw := env.reqJSON(&a, http.MethodPost, "/api/shelves", map[string]any{"name": "2026 Reads"})
	if resp.StatusCode != 200 {
		t.Fatalf("POST /api/shelves = %d %s", resp.StatusCode, string(raw))
	}
	var createRes struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &createRes)
	shelfID := createRes.Data.ID

	var layoutCount int
	if err := env.db.DB.QueryRow(`SELECT COUNT(*) FROM bookshelf_layouts WHERE scope_kind = 'personal' AND scope_id = ?`, shelfID).Scan(&layoutCount); err != nil {
		t.Fatalf("count layouts: %v", err)
	}
	if layoutCount != 0 {
		t.Fatalf("expected 0 layout rows on fresh personal shelf, got %d", layoutCount)
	}

	// Reading the shelf returns revision 0 and default arrangement without inserting a row.
	resp, raw = env.reqJSON(&a, http.MethodGet, "/api/shelves/"+shelfID, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET /api/shelves/{id} = %d %s", resp.StatusCode, string(raw))
	}
	var snap struct {
		Revision    int            `json:"revision"`
		Token       string         `json:"token"`
		Arrangement map[string]any `json:"arrangement"`
	}
	_ = json.Unmarshal(raw, &snap)
	if snap.Revision != 0 {
		t.Fatalf("initial revision = %d, want 0", snap.Revision)
	}
	_ = env.db.DB.QueryRow(`SELECT COUNT(*) FROM bookshelf_layouts WHERE scope_kind = 'personal' AND scope_id = ?`, shelfID).Scan(&layoutCount)
	if layoutCount != 0 {
		t.Fatalf("expected 0 layout rows after GET, got %d", layoutCount)
	}

	// Saving an arrangement creates the unified bookshelf_layouts row at revision 1.
	resp, raw = env.reqJSON(&a, http.MethodPut, "/api/shelves/"+shelfID, map[string]any{
		"revision":    snap.Revision,
		"token":       snap.Token,
		"arrangement": snap.Arrangement,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"revision":1`) {
		t.Fatalf("PUT rev 0 = %d %s", resp.StatusCode, string(raw))
	}
	_ = env.db.DB.QueryRow(`SELECT COUNT(*) FROM bookshelf_layouts WHERE scope_kind = 'personal' AND scope_id = ?`, shelfID).Scan(&layoutCount)
	if layoutCount != 1 {
		t.Fatalf("expected 1 layout row after PUT, got %d", layoutCount)
	}

	// Concurrent writes at rev 1 -> exactly one 200 and one 409.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r, _ := env.reqJSON(&a, http.MethodPut, "/api/shelves/"+shelfID, map[string]any{
				"revision":    1,
				"token":       snap.Token,
				"arrangement": snap.Arrangement,
			})
			codes[idx] = r.StatusCode
		}(i)
	}
	wg.Wait()
	if !((codes[0] == 200 && codes[1] == 409) || (codes[0] == 409 && codes[1] == 200)) {
		t.Fatalf("concurrent codes = %v, want [200,409]", codes)
	}

	// Deleting the shelf removes its bookshelf_layouts row too.
	resp, _ = env.reqJSON(&a, http.MethodDelete, "/api/shelves/"+shelfID, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("DELETE /api/shelves/{id} = %d", resp.StatusCode)
	}
	_ = env.db.DB.QueryRow(`SELECT COUNT(*) FROM bookshelf_layouts WHERE scope_kind = 'personal' AND scope_id = ?`, shelfID).Scan(&layoutCount)
	if layoutCount != 0 {
		t.Fatalf("expected 0 layout rows after shelf deletion, got %d", layoutCount)
	}
}

func TestLibraryBookshelfPicturesAndPersonalShelves(t *testing.T) {
	env := newTestEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	viewer := env.signUp("Viewer", "viewer@example.invalid")
	outsider := env.signUp("Outsider", "outsider@example.invalid")

	// New accounts are readers. Make the outsider an editor whose tag rules
	// hide the book, so the shared layout is read-only for that account.
	if _, err := env.db.DB.Exec(`UPDATE users SET role = 'editor' WHERE email = ?`, outsider.email); err != nil {
		t.Fatalf("promote outsider: %v", err)
	}

	// Create book
	resp, raw := env.reqJSON(&owner, http.MethodPost, "/api/books", map[string]any{
		"title":   "Dune",
		"authors": []string{"Frank Herbert"},
		"pages":   500,
		"tags":    []string{"Desert"},
	})
	if resp.StatusCode != 200 {
		t.Fatalf("create book: %d %s", resp.StatusCode, string(raw))
	}
	var bookRes struct {
		Data struct {
			Book struct {
				ID string `json:"id"`
			} `json:"book"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &bookRes)
	bookID := bookRes.Data.Book.ID

	if _, err := env.db.DB.Exec(`
		INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT u.id, t.id, 'block', 0 FROM users u, tags t WHERE u.email = ? AND t.name = 'Desert'
	`, outsider.email); err != nil {
		t.Fatalf("add block rule: %v", err)
	}

	// Library bookshelf: owner can edit, reader read-only, restricted editor
	// sees no hidden books and cannot rearrange the shared layout.
	resp, raw = env.reqJSON(&owner, http.MethodGet, "/api/library/bookshelf", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET library bookshelf: %d %s", resp.StatusCode, string(raw))
	}
	var snap map[string]any
	_ = json.Unmarshal(raw, &snap)
	if snap["canEdit"] != true {
		t.Fatalf("owner canEdit = %v", snap["canEdit"])
	}
	if books, _ := snap["books"].([]any); len(books) != 1 {
		t.Fatalf("owner library bookshelf books = %v", snap["books"])
	}
	resp, raw = env.reqJSON(&outsider, http.MethodGet, "/api/library/bookshelf", nil)
	var restrictedSnap map[string]any
	_ = json.Unmarshal(raw, &restrictedSnap)
	if resp.StatusCode != 200 || restrictedSnap["canEdit"] != false {
		t.Fatalf("restricted editor GET = %d canEdit=%v", resp.StatusCode, restrictedSnap["canEdit"])
	}
	if books, _ := restrictedSnap["books"].([]any); len(books) != 0 || strings.Contains(string(raw), bookID) {
		t.Fatalf("restricted editor sees hidden book: %s", string(raw))
	}
	resp, _ = env.reqJSON(&outsider, http.MethodPut, "/api/library/bookshelf", map[string]any{
		"revision":    restrictedSnap["revision"],
		"token":       restrictedSnap["token"],
		"arrangement": restrictedSnap["arrangement"],
	})
	if resp.StatusCode != 403 {
		t.Fatalf("restricted editor PUT = %d, want 403", resp.StatusCode)
	}
	resp, raw = env.reqJSON(&viewer, http.MethodGet, "/api/library/bookshelf", nil)
	var viewerSnap map[string]any
	_ = json.Unmarshal(raw, &viewerSnap)
	if resp.StatusCode != 200 || viewerSnap["canEdit"] != false {
		t.Fatalf("reader GET = %d canEdit=%v", resp.StatusCode, viewerSnap["canEdit"])
	}
	resp, _ = env.reqJSON(&viewer, http.MethodPut, "/api/library/bookshelf", map[string]any{
		"revision":    snap["revision"],
		"token":       snap["token"],
		"arrangement": snap["arrangement"],
	})
	if resp.StatusCode != 403 {
		t.Fatalf("viewer PUT = %d, want 403", resp.StatusCode)
	}

	// Upload picture to library bookshelf
	uploadPic := func(u *testUser, path string, img []byte) (*http.Response, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", "pic.png")
		_, _ = fw.Write(img)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, env.server.URL+path, &buf)
		req.Header.Set("Origin", env.server.URL)
		req.Header.Set("Cookie", u.cookie)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("uploadPic: %v", err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		return r, b
	}

	pngBytes := testfixture.SolidPNG(t, 40, 20, color.RGBA{R: 180, G: 100, B: 50, A: 255})
	picPath := "/api/bookshelf-pictures/library/main"
	resp, _ = uploadPic(&viewer, picPath, pngBytes)
	if resp.StatusCode != 403 {
		t.Fatalf("viewer upload picture = %d, want 403", resp.StatusCode)
	}
	resp, raw = uploadPic(&owner, picPath, pngBytes)
	if resp.StatusCode != 200 {
		t.Fatalf("owner upload picture = %d %s", resp.StatusCode, string(raw))
	}
	var picRes struct {
		ID     string `json:"id"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	_ = json.Unmarshal(raw, &picRes)
	if picRes.ID == "" || picRes.Width != 40 || picRes.Height != 20 {
		t.Fatalf("unexpected picture result: %+v", picRes)
	}
	// Viewer cannot see unreferenced picture yet
	resp, _ = env.reqJSON(&viewer, http.MethodGet, picPath+"?asset="+picRes.ID, nil)
	if resp.StatusCode != 404 {
		t.Fatalf("viewer unreferenced picture = %d, want 404", resp.StatusCode)
	}

	// Attach picture & save library bookshelf
	arrMap := snap["arrangement"].(map[string]any)
	arrMap["pictures"] = []any{
		map[string]any{
			"id": "p1", "assetId": picRes.ID, "x": 10, "y": 20, "width": 80, "height": 40, "rotation": 15,
		},
	}
	resp, raw = env.reqJSON(&owner, http.MethodPut, "/api/library/bookshelf", map[string]any{
		"revision":    snap["revision"],
		"token":       snap["token"],
		"arrangement": arrMap,
	})
	if resp.StatusCode != 200 {
		t.Fatalf("save library bookshelf with picture = %d %s", resp.StatusCode, string(raw))
	}
	// Now viewer CAN read picture as image/webp with private caching + ETag + 304 support
	resp, _ = env.reqJSON(&viewer, http.MethodGet, picPath+"?asset="+picRes.ID, nil)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/webp") {
		t.Fatalf("viewer referenced picture = %d ct=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Cache-Control") != "private, max-age=300, stale-while-revalidate=3600" ||
		resp.Header.Get("ETag") == "" ||
		resp.Header.Get("Vary") != "Cookie" {
		t.Fatalf("unexpected picture cache headers: cc=%q etag=%q vary=%q",
			resp.Header.Get("Cache-Control"), resp.Header.Get("ETag"), resp.Header.Get("Vary"))
	}
	inmReq, _ := http.NewRequest(http.MethodGet, env.server.URL+picPath+"?asset="+picRes.ID, nil)
	inmReq.Header.Set("Cookie", viewer.cookie)
	inmReq.Header.Set("If-None-Match", resp.Header.Get("ETag"))
	inmResp, err := http.DefaultClient.Do(inmReq)
	if err != nil {
		t.Fatalf("picture 304: %v", err)
	}
	inmResp.Body.Close()
	if inmResp.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified for picture ETag, got %d", inmResp.StatusCode)
	}

	// Personal shelf lifecycle & viewer resize protection
	resp, raw = env.reqJSON(&viewer, http.MethodPost, "/api/shelves", map[string]any{"name": "My Favs"})
	if resp.StatusCode != 200 {
		t.Fatalf("create personal shelf: %d %s", resp.StatusCode, string(raw))
	}
	var shelfCreate struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &shelfCreate)
	shelfID := shelfCreate.Data.ID

	// Add book to personal shelf
	resp, raw = env.reqJSON(&viewer, http.MethodPost, "/api/shelves/"+shelfID+"/books", map[string]any{
		"action":  "add",
		"bookIds": []string{bookID},
	})
	if resp.StatusCode != 200 {
		t.Fatalf("add book to shelf: %d %s", resp.StatusCode, string(raw))
	}

	// Check GET /api/books/{id}/shelves
	resp, raw = env.reqJSON(&viewer, http.MethodGet, "/api/books/"+bookID+"/shelves", nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"containsBook":true`) {
		t.Fatalf("GET book shelves = %d %s", resp.StatusCode, string(raw))
	}

	// Rename & delete shelf
	resp, _ = env.reqJSON(&viewer, http.MethodPatch, "/api/shelves/"+shelfID, map[string]any{"name": "Renamed"})
	if resp.StatusCode != 200 {
		t.Fatalf("PATCH shelf = %d", resp.StatusCode)
	}
	resp, raw = env.reqJSON(&viewer, http.MethodGet, "/api/shelves", nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"Renamed"`) {
		t.Fatalf("GET /api/shelves = %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = env.reqJSON(&viewer, http.MethodGet, "/api/shelves?previews=25", nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), bookID) || !strings.Contains(string(raw), `"spineRevision"`) || !strings.Contains(string(raw), `"coverVersion":null`) ||
		!strings.Contains(string(raw), `"pages"`) || !strings.Contains(string(raw), `"shelfWidth"`) {
		t.Fatalf("GET /api/shelves?previews=25 = %d %s", resp.StatusCode, string(raw))
	}
	for _, bad := range []string{"0", "26", "x"} {
		resp, _ = env.reqJSON(&viewer, http.MethodGet, "/api/shelves?previews="+bad, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET /api/shelves?previews=%s = %d, want 400", bad, resp.StatusCode)
		}
	}
	for _, bad := range []string{"0", "251", "x"} {
		resp, _ = env.reqJSON(&viewer, http.MethodGet, "/api/shelves?pile="+bad, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET /api/shelves?pile=%s = %d, want 400", bad, resp.StatusCode)
		}
	}
	// A pile sample comes only when asked for, and holds the shelf's visible books.
	if strings.Contains(string(raw), `"pile"`) {
		t.Fatalf("GET /api/shelves?previews=25 includes a pile: %s", string(raw))
	}
	resp, raw = env.reqJSON(&viewer, http.MethodGet, "/api/shelves?previews=25&pile=100", nil)
	var withPile struct {
		Data struct {
			Shelves []struct {
				ID   string `json:"id"`
				Pile []struct {
					ID string `json:"id"`
				} `json:"pile"`
			} `json:"shelves"`
		} `json:"data"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(raw, &withPile) != nil {
		t.Fatalf("GET /api/shelves?pile=10 = %d %s", resp.StatusCode, string(raw))
	}
	for _, shelf := range withPile.Data.Shelves {
		if shelf.ID == shelfID && (len(shelf.Pile) != 1 || shelf.Pile[0].ID != bookID) {
			t.Fatalf("shelf pile = %+v, want only %s", shelf.Pile, bookID)
		}
	}
	resp, _ = env.reqJSON(&viewer, http.MethodDelete, "/api/shelves/"+shelfID, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("DELETE shelf = %d", resp.StatusCode)
	}
	resp, _ = env.reqJSON(&viewer, http.MethodGet, "/api/shelves/"+shelfID, nil)
	if resp.StatusCode != 404 {
		t.Fatalf("GET deleted shelf = %d, want 404", resp.StatusCode)
	}
}

func TestLibraryBookshelfSuppliesSortFields(t *testing.T) {
	env := newTestEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	for _, book := range []map[string]any{
		{
			"title":       "The Drowned Bell",
			"authors":     []string{"Ines Marrow"},
			"seriesName":  "The Saltglass Cycle",
			"seriesIndex": 2,
			"genres":      []string{"Fantasy", "Adventure"},
		},
		{"title": "Wool", "authors": []string{"Nell Haverford"}},
	} {
		resp, raw := env.reqJSON(&owner, http.MethodPost, "/api/books", book)
		if resp.StatusCode != 200 {
			t.Fatalf("create book: %d %s", resp.StatusCode, string(raw))
		}
	}
	resp, raw := env.reqJSON(&owner, http.MethodGet, "/api/library/bookshelf", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET library bookshelf: %d %s", resp.StatusCode, string(raw))
	}
	type row struct {
		Title      string  `json:"title"`
		TitleSort  string  `json:"titleSort"`
		AuthorSort *string `json:"authorSort"`
		Series     *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"series"`
		SeriesIndex *float64 `json:"seriesIndex"`
		Genre       *string  `json:"genre"`
	}
	var snap struct {
		Books []row `json:"books"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("decode bookshelf: %v", err)
	}
	found := map[string]row{}
	for _, book := range snap.Books {
		found[book.Title] = book
	}
	bell, wool := found["The Drowned Bell"], found["Wool"]
	if bell.TitleSort != "Drowned Bell" || bell.AuthorSort == nil || *bell.AuthorSort != "Marrow, Ines" {
		t.Errorf("sort names = %q, %v", bell.TitleSort, bell.AuthorSort)
	}
	if bell.Series == nil || bell.Series.ID == "" || bell.Series.Name != "The Saltglass Cycle" ||
		bell.SeriesIndex == nil || *bell.SeriesIndex != 2 {
		t.Errorf("series = %+v, index = %v", bell.Series, bell.SeriesIndex)
	}
	if bell.Genre == nil || *bell.Genre != "Adventure" || wool.Genre != nil {
		t.Errorf("genres = %v, %v", bell.Genre, wool.Genre)
	}
	if wool.TitleSort != "Wool" || wool.Series != nil || wool.SeriesIndex != nil {
		t.Errorf("a book without a series = %+v", wool)
	}
}

// Reading shelves must not queue behind a write: Delb opens every ordinary
// transaction with BEGIN IMMEDIATE, so only read-only ones avoid the write lock.
func TestBookshelfReadsDoNotWaitForWriters(t *testing.T) {
	env := newTestEnv(t)
	owner := env.signUp("Shelf Owner", "shelf-owner@example.invalid")
	res, body := env.reqJSON(&owner, http.MethodPost, "/api/shelves", map[string]any{"name": "Held"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create shelf = %d %s", res.StatusCode, body)
	}
	var shelfID string
	if err := env.db.DB.QueryRow(`SELECT id FROM personal_shelves`).Scan(&shelfID); err != nil {
		t.Fatal(err)
	}

	// A read that wants the write lock waits for the ten-second busy timeout.
	writer, err := env.db.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writer.Rollback() }()
	for _, path := range []string{"/api/library/bookshelf", "/api/shelves", "/api/shelves/" + shelfID} {
		start := time.Now()
		res, body := env.reqJSON(&owner, http.MethodGet, path, nil)
		if res.StatusCode != http.StatusOK || time.Since(start) > 5*time.Second {
			t.Errorf("GET %s during a write = %d after %s: %s", path, res.StatusCode, time.Since(start), body)
		}
	}
}

// seedBooks inserts count generated books. Later books have later dates.
func (e *testEnv) seedBooks(from, count int) {
	e.t.Helper()
	// The widest spines need the most bookcases.
	if _, err := e.db.DB.Exec(`
		WITH RECURSIVE nums(n) AS (VALUES (?) UNION ALL SELECT n+1 FROM nums WHERE n+1 < ?)
		INSERT INTO books (id, title, pages, created_at, updated_at)
		SELECT printf('bulk-%05d', n), 'Fixture ' || n, 2000, n, n FROM nums
	`, from, from+count); err != nil {
		e.t.Fatal(err)
	}
}

func TestLibraryBookshelfShowsFirstBooksOfLargeLibrary(t *testing.T) {
	env := newTestEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	type snapshot struct {
		Revision       int             `json:"revision"`
		Token          string          `json:"token"`
		Arrangement    json.RawMessage `json:"arrangement"`
		Truncated      *bool           `json:"truncated"`
		TotalBookCount int             `json:"totalBookCount"`
		Books          []struct {
			ID string `json:"id"`
		} `json:"books"`
	}
	read := func(wantTotal int, wantTruncated bool) snapshot {
		t.Helper()
		resp, raw := env.reqJSON(&owner, http.MethodGet, "/api/library/bookshelf", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET library bookshelf = %d %.300s", resp.StatusCode, raw)
		}
		var snap snapshot
		if err := json.Unmarshal(raw, &snap); err != nil {
			t.Fatal(err)
		}
		if len(snap.Books) != bookshelf.BookshelfMaxBooks || snap.TotalBookCount != wantTotal ||
			snap.Truncated == nil || *snap.Truncated != wantTruncated {
			t.Fatalf("bookshelf has %d of %d books, truncated = %v", len(snap.Books), snap.TotalBookCount, snap.Truncated)
		}
		if first, last := snap.Books[0].ID, snap.Books[len(snap.Books)-1].ID; first != "bulk-00000" || last != "bulk-19999" {
			t.Fatalf("bookshelf runs from %s to %s", first, last)
		}
		layout := bookshelf.ParseBookshelfJSON(snap.Arrangement)
		if layout == nil {
			t.Fatal("the arrangement is not valid")
		}
		placed := 0
		for _, bookcase := range layout.Bookcases {
			for _, shelf := range bookcase.Shelves {
				for _, item := range shelf.Items {
					placed += len(item.Books)
				}
			}
		}
		if placed != len(snap.Books) {
			t.Fatalf("the arrangement places %d books, want %d", placed, len(snap.Books))
		}
		return snap
	}

	env.seedBooks(0, bookshelf.BookshelfMaxBooks)
	read(bookshelf.BookshelfMaxBooks, false)
	env.seedBooks(bookshelf.BookshelfMaxBooks, 5)
	snap := read(bookshelf.BookshelfMaxBooks+5, true)

	// A capped bookshelf can still be saved and read again.
	resp, raw := env.reqJSON(&owner, http.MethodPut, "/api/library/bookshelf", map[string]any{
		"revision": snap.Revision, "token": snap.Token, "arrangement": snap.Arrangement,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT capped bookshelf = %d %.300s", resp.StatusCode, raw)
	}
	read(bookshelf.BookshelfMaxBooks+5, true)
}

func TestPersonalShelfRefusesMoreThanMaximumBooks(t *testing.T) {
	env := newTestEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	env.seedBooks(0, bookshelf.BookshelfMaxBooks+1)
	if _, err := env.db.DB.Exec(`
		INSERT INTO personal_shelves (id, owner_id, name, created_at) VALUES ('full', ?, 'Full', 0)
	`, owner.id); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.DB.Exec(`
		INSERT INTO personal_shelf_books (shelf_id, book_id, placement, added_at)
		SELECT 'full', id, NULL, 0 FROM books ORDER BY id LIMIT ?
	`, bookshelf.BookshelfMaxBooks); err != nil {
		t.Fatal(err)
	}
	resp, raw := env.reqJSON(&owner, http.MethodGet, "/api/shelves/full", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET full Shelf = %d %.300s", resp.StatusCode, raw)
	}
	resp, raw = env.reqJSON(&owner, http.MethodPost, "/api/shelves/full/books", map[string]any{
		"action": "add", "bookIds": []string{"bulk-20000"},
	})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "at most 20,000 books") {
		t.Fatalf("add to full Shelf = %d %.300s", resp.StatusCode, raw)
	}
}
