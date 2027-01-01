package books_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"reflect"
	"strings"
	"testing"
)

type object = map[string]any

func (e *metadataTestEnv) data(method, path string, body any) object {
	e.t.Helper()
	code, raw, out := e.doJSON(method, path, body)
	if code != http.StatusOK {
		e.t.Fatalf("%s %s = %d (%s)", method, path, code, raw)
	}
	data, _ := out["data"].(object)
	return data
}

func (e *metadataTestEnv) check(isbn, want string) object {
	e.t.Helper()
	got := e.data(http.MethodGet, "/api/wishlist/check?isbn="+isbn, nil)
	if got["outcome"] != want {
		e.t.Fatalf("check %s = %v, want %s", isbn, got, want)
	}
	return got
}

func (e *metadataTestEnv) addWish(body object) object {
	e.t.Helper()
	return e.data(http.MethodPost, "/api/wishlist", body)["wish"].(object)
}

func (e *metadataTestEnv) wishTitles() []string {
	e.t.Helper()
	titles := []string{}
	for _, w := range e.data(http.MethodGet, "/api/wishlist", nil)["wishes"].([]any) {
		titles = append(titles, w.(object)["title"].(string))
	}
	return titles
}

func (e *metadataTestEnv) wantTitles(want ...string) {
	e.t.Helper()
	if got := e.wishTitles(); !reflect.DeepEqual(got, append([]string{}, want...)) {
		e.t.Fatalf("wishlist = %v, want %v", got, want)
	}
}

func (e *metadataTestEnv) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.opened.DB.Exec(query, args...); err != nil {
		e.t.Fatal(err)
	}
}

func TestCheckSavesNothingAndKnowsTheWishlist(t *testing.T) {
	env, fake := newScanEnv(t)
	fake.volumes["isbn:9780306406157"] = volume("The Drowned Tide", "Maren Oldacre", "")

	env.check("9780000000019", "not_found")
	got := env.check("0-306-40615-2", "new")
	if env.count(`SELECT count(*) FROM books`)+env.count(`SELECT count(*) FROM wishlist_items`) != 0 {
		t.Fatal("a check saved something")
	}
	env.addWish(object{"form": "any", "isbn": got["isbn"], "provider": got["provider"], "item": got["item"]})
	env.wantTitles("The Drowned Tide")

	// The saved record answers the next check.
	fake.down = true
	again := env.check("9780306406157", "new")
	if again["wish"].(object)["form"] != "any" || again["item"] == nil {
		t.Fatalf("check = %v, want the wish and its record", again)
	}
	if code, _, _ := env.doJSON(http.MethodGet, "/api/wishlist/check?isbn=123", nil); code != http.StatusBadRequest {
		t.Fatalf("invalid ISBN = %d", code)
	}
}

func TestCheckTellsFormsAndEditionsApart(t *testing.T) {
	const scanned, other = "9780306406157", "9780000000019"
	for name, tc := range map[string]struct {
		isbn         string
		print, ebook bool
		want         object
	}{
		"nothing recorded":       {"", false, false, object{}},
		"ebook":                  {other, false, true, object{"hasEbook": true}},
		"print, unknown edition": {"", true, false, object{"hasPrint": true}},
		"print, this edition":    {scanned, true, false, object{"hasPrint": true, "sameEdition": true, "hasThisPrint": true}},
		"print, other edition":   {other, true, false, object{"hasPrint": true, "otherEdition": true}},
		"other ISBN with ebook":  {other, true, true, object{"hasPrint": true, "hasEbook": true}},
	} {
		t.Run(name, func(t *testing.T) {
			env, fake := newScanEnv(t)
			fake.volumes["isbn:"+scanned] = volume("Glass Harbor Light", "Tess Arden", scanned)
			id := env.addBook("Glass Harbor Light", "Tess Arden", "")
			if tc.isbn != "" {
				env.exec(`INSERT INTO book_identifiers (book_id, type, value) VALUES (?, 'isbn', ?)`, id, tc.isbn)
			}
			if tc.ebook {
				env.exec(`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES ('f', ?, 'epub', 'x.epub', 1)`, id)
			}
			env.exec(`UPDATE books SET has_physical_copy = ? WHERE id = ?`, tc.print, id)
			owned := env.check(scanned, "owned")["owned"].(object)
			for _, key := range []string{"hasPrint", "hasEbook", "sameEdition", "hasThisPrint", "otherEdition"} {
				if owned[key] != (tc.want[key] == true) {
					t.Errorf("%s = %v, want %v", key, owned[key], tc.want[key] == true)
				}
			}
		})
	}
}

func TestCheckReportsPossibleMatchesAndTheSeries(t *testing.T) {
	env, fake := newScanEnv(t)
	id := env.addBook("Harbor Lamp", "Tess Arden", "")
	env.addBook("Night Ferry", "Tess Arden", "")
	env.exec(`INSERT INTO series (id, name, created_at, updated_at) VALUES ('s', 'The Harbor Cycle', 1, 1)`)
	env.exec(`UPDATE books SET series_id = 's', series_index = 1 WHERE id = ?`, id)
	fake.volumes["isbn:9780306406157"] = `{"id":"v","volumeInfo":{"title":"Harbor Bell","authors":["Tess Arden"],"series":"the harbor cycle","seriesIndex":2}}`
	fake.volumes["isbn:9780000000019"] = volume("Night Ferry: A Novel", "Tess Arden", "")

	series := env.check("9780306406157", "new")["series"].(object)
	if series["number"] != 2.0 || !reflect.DeepEqual(series["owned"], []any{1.0}) {
		t.Fatalf("series = %v", series)
	}
	if got := env.check("9780000000019", "maybe")["candidates"].([]any); len(got) != 1 {
		t.Fatalf("candidates = %v", got)
	}
}

func TestWishlistOrderEditsAndDuplicates(t *testing.T) {
	env, _ := newScanEnv(t)
	ids := map[string]string{}
	for _, title := range []string{"A", "B", "C"} {
		ids[title] = env.addWish(object{"form": "any", "title": title, "authors": []string{"Mira Vale"}})["id"].(string)
	}
	env.data(http.MethodPut, "/api/wishlist/"+ids["C"], object{"rank": 1})
	env.wantTitles("C", "A", "B")
	env.data(http.MethodPut, "/api/wishlist/"+ids["C"], object{"rank": 99})
	env.wantTitles("A", "B", "C")

	again := env.data(http.MethodPost, "/api/wishlist", object{"form": "ebook", "title": "a ", "authors": []string{"mira vale"}})
	if again["created"] != false || again["wish"].(object)["form"] != "any" {
		t.Fatalf("second wish = %v, want the first one unchanged", again)
	}

	got := env.data(http.MethodPut, "/api/wishlist/"+ids["B"], object{"form": "ebook", "note": " For the trip "})["wish"].(object)
	if got["form"] != "ebook" || got["note"] != "For the trip" || got["rank"] != 2.0 {
		t.Fatalf("edited wish = %v", got)
	}
	for _, bad := range []object{{"form": "vinyl"}, {"thisEdition": true}, {"note": strings.Repeat("é", 501)}} {
		if code, _, _ := env.doJSON(http.MethodPut, "/api/wishlist/"+ids["B"], bad); code != http.StatusBadRequest {
			t.Errorf("update %v = %d, want 400", bad, code)
		}
	}

	env.data(http.MethodDelete, "/api/wishlist/"+ids["A"], nil)
	env.addWish(object{"form": "any", "title": "A", "authors": []string{"Mira Vale"}, "rank": 1})
	env.wantTitles("A", "B", "C")
}

func TestWishlistIsPrivateAndOpenToReaders(t *testing.T) {
	owner, fake := newScanEnv(t)
	fake.volumes["isbn:9780306406157"] = volume("The Quiet Ferry", "Jon Abbey", "9780306406157")
	hidden := owner.addBook("The Quiet Ferry", "Jon Abbey", "isbn:9780306406157")
	mine := owner.addWish(object{"form": "print", "bookId": hidden})["id"].(string)
	owner.exec(`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t', 'Private', 1, 1)`)
	owner.exec(`INSERT INTO book_tags (book_id, tag_id) VALUES (?, 't')`, hidden)

	reader := *owner
	jar, _ := cookiejar.New(nil)
	reader.client = &http.Client{Jar: jar}
	reader.data(http.MethodPost, "/api/auth/sign-up/email", object{"name": "Reader", "email": "reader@example.test", "password": "StrongPassword123!"})
	owner.exec(`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at) SELECT id, 't', 'block', 1 FROM users WHERE role = 'reader'`)

	reader.wantTitles()
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if code, _, _ := reader.doJSON(method, "/api/wishlist/"+mine, object{}); code != http.StatusNotFound {
			t.Errorf("%s someone else's wish = %d, want 404", method, code)
		}
	}
	// A hidden book is reported as if the library did not have it.
	got := reader.check("9780306406157", "new")
	if code, _, _ := reader.doJSON(http.MethodPost, "/api/wishlist", object{"form": "any", "bookId": hidden}); code != http.StatusNotFound {
		t.Errorf("wish for a hidden book = %d, want 404", code)
	}
	reader.addWish(object{"form": "print", "isbn": got["isbn"], "provider": got["provider"], "item": got["item"], "thisEdition": true})
	reader.wantTitles("The Quiet Ferry")
	owner.wantTitles("The Quiet Ferry")
	if code, _, _ := reader.doJSON(http.MethodPost, "/api/books/scan", object{"isbn": "9780306406157"}); code != http.StatusForbidden {
		t.Errorf("reader scan into the library = %d, want 403", code)
	}
}

func TestAddingTheWantedFormTakesTheWishOff(t *testing.T) {
	const scanned, other = "9780306406157", "9780000000019"
	for name, tc := range map[string]struct {
		wish object
		take bool
	}{
		"either":          {object{"form": "any"}, true},
		"print":           {object{"form": "print"}, true},
		"ebook":           {object{"form": "ebook"}, false},
		"this edition":    {object{"form": "print", "thisEdition": true, "isbn": scanned}, true},
		"another edition": {object{"form": "print", "thisEdition": true, "isbn": other}, false},
	} {
		t.Run(name, func(t *testing.T) {
			env, fake := newScanEnv(t)
			fake.volumes["isbn:"+scanned] = volume("Salt and Signal", "Ines Marlow", scanned)
			tc.wish["title"], tc.wish["authors"], tc.wish["note"] = "Salt and Signal", []string{"Ines Marlow"}, "Blue cover"
			env.addWish(tc.wish)
			got := env.wantOutcome(scanned, "added")
			taken, _ := got["takenWishes"].([]any)
			if (len(taken) == 1) != tc.take || (len(env.wishTitles()) == 0) != tc.take {
				t.Fatalf("taken = %v, wishlist = %v, want taken %v", taken, env.wishTitles(), tc.take)
			}
			if tc.take {
				// Undo sends the taken wish back as it was.
				back := env.addWish(taken[0].(object))
				if back["note"] != "Blue cover" || back["form"] != tc.wish["form"] {
					t.Fatalf("restored wish = %v", back)
				}
			}
		})
	}

	env, _ := newScanEnv(t)
	id := env.addBook("Salt and Signal", "Ines Marlow", "")
	env.addWish(object{"form": "print", "bookId": id})
	got := env.data(http.MethodPost, "/api/books/bulk/copies", object{"bookIds": []string{id}, "physical": true})
	if len(got["takenWishes"].([]any)) != 1 {
		t.Fatalf("bulk copies = %v, want the wish taken", got)
	}
	env.wantTitles()
}

func TestWishOutlivesItsLibraryBook(t *testing.T) {
	env, _ := newScanEnv(t)
	id := env.addBook("North of Evening", "Lena Croft", "")
	env.addWish(object{"form": "print", "bookId": id})
	env.data(http.MethodDelete, "/api/books/"+id, nil)
	w := env.data(http.MethodGet, "/api/wishlist", nil)["wishes"].([]any)[0].(object)
	if w["title"] != "North of Evening" || w["bookId"] != nil || w["owned"] != nil {
		t.Fatalf("wish = %v, want it kept without the book", w)
	}
}

const (
	editionA = "9780306406157"
	editionB = "9780000000019"
)

func saltAndSignal(extra object) object {
	out := object{"title": "Salt and Signal", "authors": []string{"Ines Marlow"}}
	for key, value := range extra {
		out[key] = value
	}
	return out
}

// wishKeys describes each wish as its form, with its ISBN if it is for one edition.
func wishKeys(wishes any) []string {
	keys := []string{}
	list, _ := wishes.([]any)
	for _, item := range list {
		w := item.(object)
		key := w["form"].(string)
		if w["thisEdition"] == true {
			key += " " + w["isbn"].(string)
		}
		keys = append(keys, key)
	}
	return keys
}

func (e *metadataTestEnv) wantWishes(want ...string) {
	e.t.Helper()
	got := wishKeys(e.data(http.MethodGet, "/api/wishlist", nil)["wishes"])
	if !reflect.DeepEqual(got, append([]string{}, want...)) {
		e.t.Fatalf("wishes = %v, want %v", got, want)
	}
}

func TestWishesForOneBookAreSeparateUnlessTheyOverlap(t *testing.T) {
	for name, tc := range map[string]struct {
		first, second object
		separate      bool
	}{
		"print and ebook":            {object{"form": "print"}, object{"form": "ebook"}, true},
		"print and ebook, same ISBN": {object{"form": "print", "isbn": editionA}, object{"form": "ebook", "isbn": editionA}, true},
		"print twice":                {object{"form": "print"}, object{"form": "print"}, false},
		"ebook twice, other ISBN":    {object{"form": "ebook", "isbn": editionA}, object{"form": "ebook", "isbn": editionB}, false},
		"either and print":           {object{"form": "any"}, object{"form": "print"}, false},
		"ebook and either":           {object{"form": "ebook"}, object{"form": "any"}, false},
		"two print editions": {
			object{"form": "print", "isbn": editionA, "thisEdition": true},
			object{"form": "print", "isbn": editionB, "thisEdition": true}, true,
		},
		"one edition and any other": {
			object{"form": "any", "isbn": editionA, "thisEdition": true},
			object{"form": "print", "isbn": editionB}, true,
		},
		"one edition twice": {
			object{"form": "print", "isbn": editionA, "thisEdition": true},
			object{"form": "any", "isbn": editionA}, false,
		},
		"one edition and no ISBN": {
			object{"form": "print", "isbn": editionA, "thisEdition": true},
			object{"form": "print"}, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			env, _ := newScanEnv(t)
			first := env.addWish(saltAndSignal(tc.first))
			got := env.data(http.MethodPost, "/api/wishlist", saltAndSignal(tc.second))
			if got["created"] != tc.separate || (got["wish"].(object)["id"] == first["id"]) == tc.separate {
				t.Fatalf("second wish = %v, want separate %v", got, tc.separate)
			}
		})
	}
}

func TestOneEditionNeedsAnISBNInEveryForm(t *testing.T) {
	for _, form := range []string{"any", "print", "ebook"} {
		env, _ := newScanEnv(t)
		body := saltAndSignal(object{"form": form, "thisEdition": true})
		code, raw, _ := env.doJSON(http.MethodPost, "/api/wishlist", body)
		if code != http.StatusBadRequest || !strings.Contains(raw, "Only a book with an ISBN can be limited to one edition") {
			t.Fatalf("%s without an ISBN = %d (%s)", form, code, raw)
		}
		body["isbn"] = editionA
		env.addWish(body)
		env.wantWishes(form + " " + editionA)
	}
}

func TestUpdateCannotMakeWishesOverlap(t *testing.T) {
	env, _ := newScanEnv(t)
	printID := env.addWish(saltAndSignal(object{"form": "print", "isbn": editionA}))["id"].(string)
	env.addWish(saltAndSignal(object{"form": "ebook", "isbn": editionB}))
	for _, form := range []string{"any", "ebook"} {
		if code, raw, _ := env.doJSON(http.MethodPut, "/api/wishlist/"+printID, object{"form": form}); code != http.StatusConflict {
			t.Fatalf("change to %s = %d (%s), want 409", form, code, raw)
		}
	}
	env.wantWishes("print", "ebook")
	env.data(http.MethodPut, "/api/wishlist/"+printID, object{"form": "any", "thisEdition": true})
	env.wantWishes("any "+editionA, "ebook")
	if code, _, _ := env.doJSON(http.MethodPut, "/api/wishlist/"+printID, object{"thisEdition": false}); code != http.StatusConflict {
		t.Fatalf("widening to every edition = %d, want 409", code)
	}

	// Wishes that overlap already can still be edited.
	env.exec(`UPDATE wishlist_items SET this_edition = 0, form = 'any'`)
	env.data(http.MethodPut, "/api/wishlist/"+printID, object{"note": "Blue cover", "form": "print", "rank": 2})
	env.wantWishes("any", "print")
}

func TestAddingABookLeavesItsOtherWishes(t *testing.T) {
	// A print and an ebook wish for each of two editions.
	seed := func(env *metadataTestEnv) {
		for _, isbn := range []string{editionA, editionB} {
			for _, form := range []string{"print", "ebook"} {
				env.addWish(saltAndSignal(object{"form": form, "isbn": isbn, "thisEdition": true}))
			}
		}
	}

	t.Run("print", func(t *testing.T) {
		env, fake := newScanEnv(t)
		fake.volumes["isbn:"+editionA] = volume("Salt and Signal", "Ines Marlow", editionA)
		seed(env)
		taken := env.wantOutcome(editionA, "added")["takenWishes"].([]any)
		if got := wishKeys(taken); !reflect.DeepEqual(got, []string{"print " + editionA}) {
			t.Fatalf("taken = %v", got)
		}
		env.wantWishes("ebook "+editionA, "print "+editionB, "ebook "+editionB)
		// Undo puts it back beside the others.
		env.addWish(taken[0].(object))
		env.wantWishes("print "+editionA, "ebook "+editionA, "print "+editionB, "ebook "+editionB)
	})

	t.Run("ebook without an ISBN", func(t *testing.T) {
		env, _ := newScanEnv(t)
		env.addWish(saltAndSignal(object{"form": "print"}))
		env.addWish(saltAndSignal(object{"form": "ebook"}))
		env.addWish(saltAndSignal(object{"form": "ebook", "isbn": editionA, "thisEdition": true}))
		env.upload("Salt and Signal", "Ines Marlow", "")
		env.wantWishes("print")
	})

	t.Run("ebook", func(t *testing.T) {
		env, _ := newScanEnv(t)
		seed(env)
		if got := wishKeys(env.upload("Salt and Signal", "Ines Marlow", editionB)); !reflect.DeepEqual(got, []string{"ebook " + editionB}) {
			t.Fatalf("taken = %v", got)
		}
		env.wantWishes("print "+editionA, "ebook "+editionA, "print "+editionB)
		for _, item := range env.data(http.MethodGet, "/api/wishlist", nil)["wishes"].([]any) {
			w := item.(object)
			if got := w["owned"].(object)["hasThisEbook"]; got != (w["isbn"] == editionB) {
				t.Errorf("hasThisEbook for %v = %v", w["isbn"], got)
			}
		}
	})
}

// upload sends an ebook that may record an ISBN, and returns the wishes that it
// took.
func (e *metadataTestEnv) upload(title, author, isbn string) any {
	e.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	var subjects []string
	if isbn != "" {
		// The fixture writes subjects as they are, which lets an identifier in.
		subjects = []string{`Sea</dc:subject><dc:identifier>urn:isbn:` + isbn + `</dc:identifier><dc:subject>Salt`}
	}
	file, err := form.CreateFormFile("file", "book.epub")
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = file.Write(makeTestEPUBBytes(e.t, title, author, subjects...))
	_ = form.Close()
	req, err := http.NewRequest(http.MethodPost, e.server.URL+"/api/books/upload", &body)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Origin", e.server.URL)
	req.Header.Set("Content-Type", form.FormDataContentType())
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Data struct {
			Results []object `json:"results"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		e.t.Fatal(err)
	}
	if len(out.Data.Results) != 1 || out.Data.Results[0]["success"] != true {
		e.t.Fatalf("upload = %d %v", resp.StatusCode, out)
	}
	return out.Data.Results[0]["takenWishes"]
}

func TestCheckPicksTheWishForTheScannedBook(t *testing.T) {
	env, fake := newScanEnv(t)
	fake.volumes["isbn:"+editionA] = volume("Salt and Signal", "Ines Marlow", editionA)
	env.addWish(saltAndSignal(object{"form": "print", "isbn": editionB, "thisEdition": true}))
	if got := env.check(editionA, "new"); got["wish"] != nil {
		t.Fatalf("wish = %v, want none for another edition", got["wish"])
	}
	env.addWish(saltAndSignal(object{"form": "ebook"}))
	if got := env.check(editionA, "new"); got["wish"].(object)["form"] != "ebook" || got["otherWishForms"] != nil {
		t.Fatalf("check = %v, want the ebook wish alone", got)
	}
	env.addWish(saltAndSignal(object{"form": "print", "isbn": editionA}))
	got := env.check(editionA, "new")
	if got["wish"].(object)["form"] != "print" || !reflect.DeepEqual(got["otherWishForms"], []any{"ebook"}) {
		t.Fatalf("check = %v, want the print wish first", got)
	}
}

func TestWishlistHoldsTenThousandWishes(t *testing.T) {
	env, _ := newScanEnv(t)
	env.exec(`
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 9999)
		INSERT INTO wishlist_items (id, user_id, position, form, title, authors, created_at)
		SELECT 'w' || i, (SELECT id FROM users), i, 'any', 'Book ' || i, '["Mira Vale"]', 1 FROM n
	`)
	last := env.addWish(object{"form": "any", "title": "Last", "authors": []string{"Mira Vale"}, "rank": 1})
	if last["rank"] != 1.0 || env.count(`SELECT position FROM wishlist_items WHERE id = 'w9999'`) != 10000 {
		t.Fatalf("last wish = %v, want it first and the rest moved down", last)
	}
	code, raw, _ := env.doJSON(http.MethodPost, "/api/wishlist", object{"form": "any", "title": "One more"})
	if code != http.StatusConflict {
		t.Fatalf("wish 10001 = %d (%s), want 409", code, raw)
	}
}
