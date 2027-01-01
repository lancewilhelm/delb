package admin_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	fuzzyCheck  = "duplicates.fuzzy-title-author"
	filesCheck  = "book-files.missing-on-disk"
	coversCheck = "covers.cover-image-path-missing-on-disk"
	thumbsCheck = "covers.missing-thumb-when-cover-exists"
	syncCheck   = "epub.metadata-out-of-sync"
)

type healthPass struct {
	overall    string
	incomplete bool
	cursor     any
	checks     map[string]map[string]any
}

func runDeepHealth(t *testing.T, env *testEnv, user testUser, cursor any, limits map[string]any) healthPass {
	t.Helper()
	body := map[string]any{"mode": "deep"}
	for k, v := range limits {
		body[k] = v
	}
	if cursor != nil {
		body["cursor"] = cursor
	}
	status, resp := env.doJSON(&user, http.MethodPost, "/api/settings/admin/health", body)
	if status != http.StatusOK {
		t.Fatalf("deep health = %d (%v)", status, resp)
	}
	data := resp["data"].(map[string]any)
	pass := healthPass{
		overall:    data["overall"].(string),
		incomplete: data["incomplete"].(bool),
		cursor:     data["nextCursor"],
		checks:     make(map[string]map[string]any),
	}
	if pass.incomplete != (pass.cursor != nil) {
		t.Fatalf("incomplete = %v with nextCursor %v", pass.incomplete, pass.cursor)
	}
	for _, raw := range data["results"].([]any) {
		check := raw.(map[string]any)
		pass.checks[check["id"].(string)] = check
	}
	return pass
}

// sample returns the rows of a check. The response omits an empty sample.
func (p healthPass) sample(id string) []any {
	rows, _ := p.checks[id]["sample"].([]any)
	return rows
}

func (p healthPass) expect(t *testing.T, id, status string, checked, total, samples int) {
	t.Helper()
	check := p.checks[id]
	meta := check["meta"].(map[string]any)
	if check["status"] != status ||
		meta["checked"] != float64(checked) || meta["total"] != float64(total) ||
		meta["incomplete"] != (checked < total) ||
		len(p.sample(id)) != samples {
		t.Fatalf("%s: want %s, %d of %d, %d samples; got %+v", id, status, checked, total, samples, check)
	}
}

// seedHealthBook adds book id with one CBZ file, a cover, and a
// thumbnail, each in the folder named after the book.
func seedHealthBook(t *testing.T, env *testEnv, id, title string) {
	t.Helper()
	dir := filepath.Join(env.libraryDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"book.cbz", "cover.png", "thumb.webp"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := env.db.Exec(`INSERT INTO books (id, title, cover_image_path, created_at, updated_at) VALUES (?, ?, ?, 100, 100)`,
		id, title, "library/"+id+"/cover.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES (?, ?, 'cbz', ?, 100)`,
		"f-"+id, id, "library/"+id+"/book.cbz"); err != nil {
		t.Fatal(err)
	}
}

func removeLibraryFile(t *testing.T, env *testEnv, rel string) {
	t.Helper()
	if err := os.Remove(filepath.Join(env.libraryDir, rel)); err != nil {
		t.Fatal(err)
	}
}

func TestAdminHealthCappedChecksWarnAndResume(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner-resume@example.invalid")
	// The first and last books match, and every other fault is in the last
	// book, so a first pass over two books finds nothing.
	titles := []string{"Crimson Harbor", "Silent Orchard", "Winter Lantern", "Hollow Mountain", "Crimson Harbor"}
	for i, title := range titles {
		seedHealthBook(t, env, fmt.Sprintf("b%d", i+1), title)
	}
	removeLibraryFile(t, env, "b5/book.cbz")
	removeLibraryFile(t, env, "b5/thumb.webp")
	if _, err := env.db.Exec(`UPDATE books SET cover_image_path = 'library/b5/gone.png' WHERE id = 'b5'`); err != nil {
		t.Fatal(err)
	}

	limits := map[string]any{"maxFilesToStat": 2, "maxDirsToStat": 2, "maxBooksForFuzzy": 2}
	capped := []string{fuzzyCheck, filesCheck, coversCheck, thumbsCheck}

	first := runDeepHealth(t, env, owner, nil, limits)
	if !first.incomplete || first.overall != "warn" {
		t.Fatalf("first pass: overall %s, incomplete %v", first.overall, first.incomplete)
	}
	for _, id := range capped {
		first.expect(t, id, "warn", 2, 5, 0)
	}
	if got, want := first.checks[filesCheck]["message"], "Checked 2 of 5 book files; no missing files found so far. Continue scan to check the rest."; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}

	// Deleting a book that was already checked must not shift the position.
	if _, err := env.db.Exec(`DELETE FROM books WHERE id = 'b2'`); err != nil {
		t.Fatal(err)
	}
	second := runDeepHealth(t, env, owner, first.cursor, limits)
	for _, id := range capped {
		second.expect(t, id, "warn", 4, 5, 0)
	}

	last := runDeepHealth(t, env, owner, second.cursor, limits)
	if last.incomplete || last.overall != "error" {
		t.Fatalf("last pass: overall %s, incomplete %v", last.overall, last.incomplete)
	}
	last.expect(t, filesCheck, "error", 5, 5, 1)
	for _, id := range []string{fuzzyCheck, coversCheck, thumbsCheck} {
		last.expect(t, id, "warn", 5, 5, 1)
	}
	pair := last.sample(fuzzyCheck)[0].(map[string]any)["bookIds"].([]any)
	if !slices.Equal(pair, []any{"b1", "b5"}) {
		t.Fatalf("fuzzy pair across passes = %v", pair)
	}
}

func TestAdminHealthKeepsEarlierFindingsAndFinishedChecks(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner-findings@example.invalid")
	for i, title := range []string{"Crimson Harbor", "Silent Orchard", "Winter Lantern"} {
		seedHealthBook(t, env, fmt.Sprintf("b%d", i+1), title)
	}
	removeLibraryFile(t, env, "b1/book.cbz")

	first := runDeepHealth(t, env, owner, nil, map[string]any{"maxFilesToStat": 2})
	first.expect(t, filesCheck, "error", 2, 3, 1)
	if msg := first.checks[filesCheck]["message"].(string); !strings.Contains(msg, "Checked 2 of 3 book files") {
		t.Fatalf("message = %q", msg)
	}
	first.expect(t, thumbsCheck, "ok", 3, 3, 0)

	// The folder check finished in the first pass, so the next one skips it.
	removeLibraryFile(t, env, "b1/thumb.webp")
	last := runDeepHealth(t, env, owner, first.cursor, nil)
	last.expect(t, filesCheck, "error", 3, 3, 0)
	last.expect(t, thumbsCheck, "ok", 3, 3, 0)
	if last.incomplete || last.overall != "error" {
		t.Fatalf("last pass: overall %s, incomplete %v", last.overall, last.incomplete)
	}

	fresh := runDeepHealth(t, env, owner, nil, nil)
	fresh.expect(t, filesCheck, "error", 3, 3, 1)
	fresh.expect(t, thumbsCheck, "warn", 3, 3, 1)
}

func TestAdminHealthResumesWithinComparisonLimit(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner-compare@example.invalid")
	for i := range 4 {
		seedHealthBook(t, env, fmt.Sprintf("b%d", i+1), "Crimson Harbor")
	}

	// Four matching books make six pairs. One comparison per pass must visit
	// each pair once, including when it stops partway through a book.
	var cursor any
	var pairs []string
	for pass := 1; ; pass++ {
		got := runDeepHealth(t, env, owner, cursor, map[string]any{"maxFuzzyComparisons": 1})
		for _, raw := range got.sample(fuzzyCheck) {
			pairs = append(pairs, fmt.Sprint(raw.(map[string]any)["bookIds"]))
		}
		if !got.incomplete {
			if msg := got.checks[fuzzyCheck]["message"]; msg != "6 possible duplicate pair(s) found by fuzzy match" {
				t.Fatalf("message = %q", msg)
			}
			break
		}
		if pass == 10 {
			t.Fatal("scan did not finish")
		}
		cursor = got.cursor
	}
	want := []string{"[b1 b2]", "[b1 b3]", "[b2 b3]", "[b1 b4]", "[b2 b4]", "[b3 b4]"}
	if !slices.Equal(pairs, want) {
		t.Fatalf("pairs = %v, want %v", pairs, want)
	}
}

func TestAdminHealthMetadataSyncResumes(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner-meta@example.invalid")
	for i, fileTitle := range []string{"Crimson Harbor", "Old Title"} {
		id := fmt.Sprintf("b%d", i+1)
		title := []string{"Crimson Harbor", "Silent Orchard"}[i]
		status, resp := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{"title": title, "authors": []string{"Test Author"}})
		if status != http.StatusOK {
			t.Fatalf("create book = %d (%v)", status, resp)
		}
		created := resp["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
		attachMetadataFileOnDisk(t, env, "f-"+id, created, id+"/book.epub", makeAdminTestEPUB(t, fileTitle, "Test Author"))
	}
	limits := map[string]any{"maxFilesToStat": 1}
	first := runDeepHealth(t, env, owner, nil, limits)
	// Book IDs are random, so the mismatch can fall in either pass.
	found := len(first.sample(syncCheck))
	first.expect(t, syncCheck, "warn", 1, 2, found)
	last := runDeepHealth(t, env, owner, first.cursor, limits)
	last.expect(t, syncCheck, "warn", 2, 2, 1-found)
	if last.checks[syncCheck]["meta"].(map[string]any)["outOfSync"] != float64(1) {
		t.Fatalf("outOfSync is not cumulative: %+v", last.checks[syncCheck])
	}
}

func TestAdminHealthCursorInput(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner-cursor@example.invalid")
	for _, cursor := range []any{
		"next",
		map[string]any{filesCheck: 5},
		map[string]any{filesCheck: map[string]any{"checked": -1}},
	} {
		status, _ := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "deep", "cursor": cursor})
		if status != http.StatusBadRequest {
			t.Errorf("cursor %v = %d, want 400", cursor, status)
		}
	}
	status, resp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "quick", "cursor": nil})
	if data, _ := resp["data"].(map[string]any); status != http.StatusOK || data["incomplete"] != false || data["nextCursor"] != nil {
		t.Fatalf("quick health = %d (%v)", status, resp)
	}
}
