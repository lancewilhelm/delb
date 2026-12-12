package books_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/storage"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

const (
	bulkMetadataPath = "/api/books/bulk/metadata"
	bulkDeletePath   = "/api/books/bulk/delete"
)

type bulkMetadataCounts struct {
	Updated                  int `json:"updated"`
	Skipped                  int `json:"skipped"`
	SyncQueued               int `json:"syncQueued"`
	PreservedLastAuthorCount int `json:"preservedLastAuthorCount"`
}

type bulkDeleteCounts struct {
	Deleted int `json:"deleted"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

func bulkRequest[Counts comparable](t *testing.T, env *readingEnv, path string, body map[string]any, want Counts) {
	t.Helper()
	var out struct {
		Success bool   `json:"success"`
		Data    Counts `json:"data"`
	}
	env.do(http.MethodPost, path, body, &out)
	if !out.Success || out.Data != want {
		t.Fatalf("%s response = %+v, want success with %+v", path, out, want)
	}
}

func bulkExec(t *testing.T, env *readingEnv, query string, args ...any) {
	t.Helper()
	if _, err := env.db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func bulkCount(t *testing.T, env *readingEnv, want int, query string, args ...any) {
	t.Helper()
	var got int
	if err := env.db.QueryRow(query, args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s %v = %d, want %d", query, args, got, want)
	}
}

type bulkTestName struct {
	Name     string `json:"name"`
	Position *int64 `json:"position"`
	Index    *int   `json:"index"`
}

type bulkTestDetails struct {
	Book struct {
		UpdatedAt string        `json:"updatedAt"`
		Language  *string       `json:"language"`
		Publisher *bulkTestName `json:"publisher"`
		Series    *bulkTestName `json:"series"`
	} `json:"book"`
	Authors []bulkTestName `json:"authors"`
	Tags    []bulkTestName `json:"tags"`
	Genres  []bulkTestName `json:"genres"`
}

func bulkDetails(t *testing.T, env *readingEnv, bookID string) bulkTestDetails {
	t.Helper()
	var out struct {
		Data bulkTestDetails `json:"data"`
	}
	env.do(http.MethodGet, "/api/books/"+bookID, nil, &out)
	return out.Data
}

func checkBulkNames(t *testing.T, got []bulkTestName, want ...string) {
	t.Helper()
	names := make([]string, 0, len(got))
	for _, item := range got {
		names = append(names, item.Name)
	}
	if !slices.Equal(names, want) {
		t.Fatalf("names = %q, want %q", names, want)
	}
}

func seedBulkDetails(t *testing.T, env *readingEnv, id string, fields map[string]any) {
	t.Helper()
	env.do(http.MethodPut, "/api/books/"+id, fields, nil)
}

func TestBulkCatalogMetadataChangesAndOrphanCleanup(t *testing.T) {
	env := newReadingEnv(t)
	first, second := env.book("First"), env.book("Second")
	ids := []string{first, second}

	seedBulkDetails(t, env, first, map[string]any{
		"authors": []string{"First Author", "Remove Author", "Keep Author"},
		"tags":    []string{"Remove Tag", "Keep Tag"}, "genres": []string{"Remove Genre", "Keep Genre"},
		"seriesName": "Old Series", "seriesIndex": 3, "publisherName": "Old Press", "language": "en",
	})
	seedBulkDetails(t, env, second, map[string]any{"authors": []string{"Remove Author"}, "seriesIndex": 6})
	bulkExec(t, env, `UPDATE book_authors SET position = NULL
		WHERE book_id = ? AND author_id = (SELECT id FROM authors WHERE name = 'First Author')`, first)
	bulkExec(t, env, `UPDATE book_authors SET position = 8
		WHERE book_id = ? AND author_id = (SELECT id FROM authors WHERE name = 'Keep Author')`, first)
	bulkExec(t, env, `UPDATE books SET updated_at = 0`)
	before := bulkDetails(t, env, first).Book.UpdatedAt

	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds": []string{first, first, second, "missing"},
		"tags":    map[string]any{"mode": "add_remove", "add": []string{" Add Tag ", "add tag"}, "remove": []string{"remove tag"}},
		"genres":  map[string]any{"mode": "add_remove", "add": []string{"Add Genre"}, "remove": []string{"Remove Genre"}},
		"authors": map[string]any{"mode": "add_remove", "add": []string{"New Author", "Another Author"}, "remove": []string{"Remove Author"}},
		"series":  map[string]any{"mode": "set", "name": " New Series "}, "publisher": map[string]any{"mode": "set", "name": "New Press"},
		"language": map[string]any{"mode": "set", "value": " fr "},
	}, bulkMetadataCounts{Updated: 2, Skipped: 1})

	details := bulkDetails(t, env, first)
	checkBulkNames(t, details.Authors, "First Author", "Keep Author", "New Author", "Another Author")
	if details.Authors[0].Position != nil {
		t.Fatalf("legacy null author position changed: %+v", details.Authors[0])
	}
	for i, want := range []int64{8, 9, 10} {
		if got := details.Authors[i+1].Position; got == nil || *got != want {
			t.Fatalf("author %s position = %v, want %d", details.Authors[i+1].Name, got, want)
		}
	}
	checkBulkNames(t, details.Tags, "Add Tag", "Keep Tag")
	checkBulkNames(t, details.Genres, "Add Genre", "Keep Genre")
	for i, id := range ids {
		got := bulkDetails(t, env, id).Book
		if got.Publisher == nil || got.Publisher.Name != "New Press" || got.Series == nil ||
			got.Series.Name != "New Series" || got.Series.Index == nil || *got.Series.Index != []int{3, 6}[i] ||
			got.Language == nil || *got.Language != "fr" || got.UpdatedAt == before {
			t.Fatalf("unexpected set metadata for book %d: %+v", i+1, got)
		}
	}

	for table, name := range map[string]string{
		"tags": "Remove Tag", "genres": "Remove Genre", "authors": "Remove Author",
		"series": "Old Series", "publishers": "Old Press",
	} {
		bulkCount(t, env, 0, `SELECT count(*) FROM `+table+` WHERE name = ?`, name)
	}

	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds":   ids,
		"tags":      map[string]any{"mode": "replace", "replace": []string{"Replacement Tag"}},
		"genres":    map[string]any{"mode": "replace", "replace": []string{"Replacement Genre"}},
		"authors":   map[string]any{"mode": "replace", "replace": []string{"Another Author", "New Author"}},
		"series":    map[string]any{"mode": "clear"},
		"publisher": map[string]any{"mode": "clear"},
		"language":  map[string]any{"mode": "clear"},
	}, bulkMetadataCounts{Updated: 2})

	for _, id := range ids {
		details := bulkDetails(t, env, id)
		checkBulkNames(t, details.Authors, "Another Author", "New Author")
		checkBulkNames(t, details.Tags, "Replacement Tag")
		checkBulkNames(t, details.Genres, "Replacement Genre")
		if details.Book.Publisher != nil || details.Book.Series != nil || details.Book.Language != nil {
			t.Fatalf("clear did not remove metadata: %+v", details.Book)
		}
		bulkCount(t, env, 1, `SELECT count(*) FROM books WHERE id = ? AND series_index IS NULL`, id)
	}
	for table, name := range map[string]string{
		"tags": "Add Tag", "genres": "Add Genre", "authors": "First Author",
		"series": "New Series", "publishers": "New Press",
	} {
		bulkCount(t, env, 0, `SELECT count(*) FROM `+table+` WHERE name = ?`, name)
	}

	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds": ids,
		"tags":    map[string]any{"mode": "replace"},
		"genres":  map[string]any{"mode": "replace", "replace": []string{}},
		"authors": map[string]any{"mode": "add_remove", "remove": []string{"Another Author", "New Author"}},
	}, bulkMetadataCounts{Updated: 2, PreservedLastAuthorCount: 2})
	for _, id := range ids {
		details := bulkDetails(t, env, id)
		checkBulkNames(t, details.Authors, "New Author")
		checkBulkNames(t, details.Tags)
		checkBulkNames(t, details.Genres)
	}
	beforeDetails := bulkDetails(t, env, first)
	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds": ids,
		"authors": map[string]any{"mode": "add_remove", "remove": []string{"New Author"}},
	}, bulkMetadataCounts{PreservedLastAuthorCount: 2})
	if got := bulkDetails(t, env, first); !reflect.DeepEqual(got, beforeDetails) {
		t.Fatalf("preserving the only author changed the book: %+v", got)
	}
}

func TestBulkCatalogFileMetadataSync(t *testing.T) {
	env := newReadingEnv(t)
	optedIn, optedOut, byDefault, withoutFile := env.book("Opted in"), env.book("Opted out"), env.book("Default"), env.book("No file")
	for _, id := range []string{optedIn, optedOut} {
		env.attachFile(id, "book.epub", buildMinimalTestEPUB(t, "Example Book", "Example Author", false))
	}
	env.attachFile(byDefault, "book.pdf", testfixture.ClassicPDF("/Title (Example Book)", "", ""))
	language := map[string]any{"mode": "set", "value": "fr"}
	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds": []string{optedIn, withoutFile}, "language": language, "syncEpubMetadata": true,
	}, bulkMetadataCounts{Updated: 2, SyncQueued: 1})
	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds": []string{optedOut}, "language": language, "syncEpubMetadata": false,
	}, bulkMetadataCounts{Updated: 1})
	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds": []string{byDefault}, "language": language,
	}, bulkMetadataCounts{Updated: 1, SyncQueued: 1})
	bulkRequest(t, env, bulkMetadataPath, map[string]any{
		"bookIds": []string{optedOut}, "language": language,
	}, bulkMetadataCounts{})

	for _, id := range []string{optedIn, byDefault} {
		tasks := env.getFileTasks(id).Data.Tasks
		if len(tasks) != 1 || tasks[0].Kind != books.FileTaskKindSyncMetadata || tasks[0].Status != books.FileTaskStatusQueued {
			t.Fatalf("tasks = %+v, want one queued metadata sync", tasks)
		}
	}
	for _, id := range []string{optedOut, withoutFile} {
		if tasks := env.getFileTasks(id).Data.Tasks; len(tasks) != 0 {
			t.Fatalf("unexpected tasks: %+v", tasks)
		}
	}
}

func TestBulkCatalogMetadataRejectsInvalidChangesAndRollsBack(t *testing.T) {
	env := newReadingEnv(t)
	first, second := env.book("First"), env.book("Second")
	for name, fields := range map[string]map[string]any{
		"empty selection": {"bookIds": []string{}, "language": map[string]any{"mode": "clear"}},
		"blank ID":        {"bookIds": []string{first, " "}, "language": map[string]any{"mode": "clear"}},
		"unchanged":       {"tags": map[string]any{"mode": "keep"}},
		"empty edit":      {"genres": map[string]any{"mode": "add_remove", "add": []string{" "}}},
		"no authors":      {"authors": map[string]any{"mode": "replace", "replace": []string{" "}}},
		"no series":       {"series": map[string]any{"mode": "set", "name": " "}},
		"no publisher":    {"publisher": map[string]any{"mode": "set"}},
		"no language":     {"language": map[string]any{"mode": "set", "value": " "}},
		"invalid mode":    {"tags": map[string]any{"mode": "clear"}, "genres": map[string]any{"mode": "replace"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := fields["bookIds"]; !ok {
				fields["bookIds"] = []string{first}
			}
			if got := env.jsonStatus(http.MethodPost, bulkMetadataPath, fields); got != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", got)
			}
		})
	}

	bulkExec(t, env, `CREATE TRIGGER fail_bulk_language BEFORE UPDATE OF language ON books
		WHEN old.title = 'Second' BEGIN SELECT RAISE(ABORT, 'synthetic failure'); END`)
	if got := env.jsonStatus(http.MethodPost, bulkMetadataPath, map[string]any{
		"bookIds": []string{first, second}, "language": map[string]any{"mode": "set", "value": "fr"},
		"tags": map[string]any{"mode": "replace", "replace": []string{"New Tag"}},
	}); got != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", got)
	}
	for _, id := range []string{first, second} {
		details := bulkDetails(t, env, id)
		if details.Book.Language != nil || len(details.Tags) != 0 {
			t.Fatalf("failed batch changed a book: %+v", details)
		}
	}
	bulkCount(t, env, 0, `SELECT count(*) FROM tags WHERE name = 'New Tag'`)
}

func TestBulkCatalogMetadataSkipsHiddenAndRetainsVisibilityRules(t *testing.T) {
	env := newReadingEnv(t)
	editor := env.newReader("Editor", "bulk-editor@example.invalid")
	reader := env.newReader("Reader", "bulk-reader@example.invalid")
	bulkExec(t, env, `UPDATE users SET role = 'editor' WHERE email = ?`, "bulk-editor@example.invalid")
	visible, hidden := env.book("Visible"), env.book("Hidden")
	seedBulkDetails(t, env, visible, map[string]any{"tags": []string{"Visible Tag"}})
	seedBulkDetails(t, env, hidden, map[string]any{"tags": []string{"Hidden Tag"}})
	bulkExec(t, env, `INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT u.id, t.id, 'allow', 0 FROM users u CROSS JOIN tags t
		WHERE u.email IN ('bulk-editor@example.invalid', 'bulk-reader@example.invalid') AND t.name = 'Visible Tag'`)
	hiddenBefore := bulkDetails(t, env, hidden)

	bulkRequest(t, editor, bulkMetadataPath, map[string]any{
		"bookIds":   []string{visible, hidden},
		"tags":      map[string]any{"mode": "replace"},
		"publisher": map[string]any{"mode": "set", "name": "New Press"},
	}, bulkMetadataCounts{Updated: 1, Skipped: 1})
	if got := bulkDetails(t, env, hidden); !reflect.DeepEqual(got, hiddenBefore) {
		t.Fatalf("hidden book changed: %+v", got)
	}
	visibleAfter := bulkDetails(t, env, visible)
	if len(visibleAfter.Tags) != 0 || visibleAfter.Book.Publisher == nil || visibleAfter.Book.Publisher.Name != "New Press" {
		t.Fatalf("visible book did not receive all requested changes: %+v", visibleAfter)
	}
	for _, account := range []*readingEnv{editor, reader} {
		if got := account.jsonStatus(http.MethodGet, "/api/books/"+visible, nil); got != http.StatusNotFound {
			t.Fatalf("book with recently removed allow tag is still visible: %d", got)
		}
	}
	bulkCount(t, env, 2, `SELECT count(*) FROM user_tag_rules r JOIN tags t ON t.id = r.tag_id WHERE t.name = 'Visible Tag'`)
}

func TestBulkCatalogRequiresSessionEditorAndValidOrigin(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("Reader", "bulk-reader@example.invalid")
	bookID := owner.book("Protected")
	body := map[string]any{
		"bookIds": []string{bookID}, "language": map[string]any{"mode": "set", "value": "fr"},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{bulkMetadataPath, bulkDeletePath} {
		if got := reader.jsonStatus(http.MethodPost, path, body); got != http.StatusForbidden {
			t.Fatalf("Reader %s = %d, want 403", path, got)
		}
		for _, request := range []struct {
			client *http.Client
			origin string
			want   int
		}{
			{http.DefaultClient, owner.srv.URL, http.StatusUnauthorized},
			{owner.client, "", http.StatusForbidden},
			{owner.client, "https://different.example.invalid", http.StatusForbidden},
		} {
			req, err := http.NewRequest(http.MethodPost, owner.srv.URL+path, bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", request.origin)
			resp, err := request.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != request.want {
				t.Fatalf("%s with Origin %q = %d, want %d", path, request.origin, resp.StatusCode, request.want)
			}
		}
	}
	if got := bulkDetails(t, owner, bookID).Book.Language; got != nil {
		t.Fatalf("forbidden request changed language to %q", *got)
	}
}

func TestBulkCatalogDeleteFilesRowsAndOrphans(t *testing.T) {
	owner := newReadingEnv(t)
	editor := owner.newReader("Editor", "bulk-delete-editor@example.invalid")
	bulkExec(t, owner, `UPDATE users SET role = 'editor' WHERE email = ?`, "bulk-delete-editor@example.invalid")
	visible, hidden, second := owner.book("Delete First"), owner.book("Keep Hidden"), owner.book("Delete Second")
	seedBulkDetails(t, owner, hidden, map[string]any{"tags": []string{"Hidden Tag"}})
	bulkExec(t, owner, `INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT u.id, t.id, 'block', 0 FROM users u CROSS JOIN tags t
		WHERE u.email = 'bulk-delete-editor@example.invalid' AND t.name = 'Hidden Tag'`)
	seedBulkDetails(t, owner, visible, map[string]any{
		"authors": []string{"Delete Author"}, "tags": []string{"Delete Tag"}, "genres": []string{"Delete Genre"},
		"seriesName": "Delete Series", "publisherName": "Delete Press",
	})
	owner.setStatus(visible, map[string]any{"status": "reading"})
	owner.setStatus(hidden, map[string]any{"status": "reading"})

	bookPaths := make(map[string]string)
	for _, id := range []string{visible, hidden, second} {
		owner.attachFile(id, "book.epub", buildMinimalTestEPUB(t, "Example Book", "Example Author", false))
		files := owner.listBookFiles(id)
		if len(files) != 1 {
			t.Fatalf("expected one file, got %+v", files)
		}
		path, err := storage.ResolveUnderLibrary(owner.lib, files[0].RelativePath)
		if err != nil {
			t.Fatal(err)
		}
		bookPaths[id] = path
	}
	keepFile := filepath.Join(filepath.Dir(bookPaths[second]), "unmanaged.txt")
	if err := os.WriteFile(keepFile, []byte("synthetic unmanaged file"), 0o600); err != nil {
		t.Fatal(err)
	}

	bulkRequest(t, editor, bulkDeletePath, map[string]any{
		"bookIds": []string{visible, hidden, second, visible, "missing"},
	}, bulkDeleteCounts{Deleted: 2, Skipped: 2})
	for _, id := range []string{visible, second} {
		if _, err := os.Stat(bookPaths[id]); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("deleted book's storage file still exists: %v", err)
		}
		bulkCount(t, owner, 0, `SELECT count(*) FROM books WHERE id = ?`, id)
		bulkCount(t, owner, 0, `SELECT count(*) FROM book_files WHERE book_id = ?`, id)
		bulkCount(t, owner, 0, `SELECT count(*) FROM user_book_status WHERE book_id = ?`, id)
	}
	if _, err := os.Stat(filepath.Dir(bookPaths[visible])); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty book directory still exists: %v", err)
	}
	for _, path := range []string{bookPaths[hidden], keepFile} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("file should have been kept: %v", err)
		}
	}
	bulkCount(t, owner, 1, `SELECT count(*) FROM books WHERE id = ?`, hidden)
	bulkCount(t, owner, 1, `SELECT count(*) FROM user_book_status WHERE book_id = ?`, hidden)
	for table, name := range map[string]string{
		"tags": "Delete Tag", "genres": "Delete Genre", "authors": "Delete Author",
		"series": "Delete Series", "publishers": "Delete Press",
	} {
		bulkCount(t, owner, 0, `SELECT count(*) FROM `+table+` WHERE name = ?`, name)
	}
	bulkCount(t, owner, 0, `SELECT count(*) FROM storage_operations`)
}

func TestBulkCatalogDeleteContinuesAfterOneFailure(t *testing.T) {
	env := newReadingEnv(t)
	failed, deleted := env.book("Fails"), env.book("Succeeds")
	env.attachFile(failed, "book.epub", buildMinimalTestEPUB(t, "Fails", "Example Author", false))
	bulkExec(t, env, `CREATE TRIGGER fail_bulk_delete BEFORE DELETE ON books
		WHEN old.title = 'Fails' BEGIN SELECT RAISE(ABORT, 'synthetic failure'); END`)
	bulkRequest(t, env, bulkDeletePath, map[string]any{
		"bookIds": []string{failed, deleted},
	}, bulkDeleteCounts{Deleted: 1, Failed: 1})
	files := env.listBookFiles(failed)
	if len(files) != 1 {
		t.Fatalf("failed deletion changed file rows: %+v", files)
	}
	path, err := storage.ResolveUnderLibrary(env.lib, files[0].RelativePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("failed deletion changed the file: %v", err)
	}
}

type bulkStatusCounts struct {
	Requested         int     `json:"requested"`
	Visible           int     `json:"visible"`
	Updated           int     `json:"updated"`
	Cleared           int     `json:"cleared"`
	IgnoredNotVisible int     `json:"ignoredNotVisible"`
	Status            *string `json:"status"`
}

func TestBulkStatusReportsVisibleUpdatedAndClearedCounts(t *testing.T) {
	env := newReadingEnv(t)
	first := env.book("Bulk Status First")
	second := env.book("Bulk Status Second")
	reading := "reading"

	check := func(body map[string]any, want bulkStatusCounts) {
		t.Helper()
		var out struct {
			Success bool             `json:"success"`
			Data    bulkStatusCounts `json:"data"`
		}
		env.do(http.MethodPost, "/api/books/bulk/status", body, &out)
		if !out.Success || !reflect.DeepEqual(out.Data, want) {
			t.Fatalf("bulk status %v = %+v, want %+v", body, out.Data, want)
		}
	}

	check(map[string]any{"bookIds": []string{first, second, "missing-book"}, "status": reading},
		bulkStatusCounts{Requested: 3, Visible: 2, Updated: 2, IgnoredNotVisible: 1, Status: &reading})
	check(map[string]any{"bookIds": []string{first, "missing-book"}, "status": nil},
		bulkStatusCounts{Requested: 2, Visible: 1, Cleared: 1, IgnoredNotVisible: 1})
	check(map[string]any{"bookIds": []string{first}, "status": nil},
		bulkStatusCounts{Requested: 1, Visible: 1})
	bulkCount(t, env, 0, `SELECT COUNT(*) FROM user_book_status WHERE book_id = ?`, first)
	bulkCount(t, env, 1, `SELECT COUNT(*) FROM user_book_status WHERE book_id = ? AND status = 'reading'`, second)
}
