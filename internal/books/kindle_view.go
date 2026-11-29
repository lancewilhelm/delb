package books

import (
	"database/sql"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
)

//go:embed kindle_view.html
var kindleHTML string

var kindleTemplate = template.Must(template.New("kindle").Parse(kindleHTML))

type kindleBook struct {
	Link, Title, Authors string
}

type kindleFile struct {
	ID, Label, Download string
}

type kindlePage struct {
	SignIn, MailEnabled                       bool
	Title, Search, Email, Error, Confirmation string
	Previous, Next, SendURL                   string
	Books                                     []kindleBook
	Book                                      *kindleBook
	Files, SendFiles                          []kindleFile
}

func (s *Service) renderKindle(w http.ResponseWriter, r *http.Request, status int, page kindlePage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	if err := kindleTemplate.Execute(w, page); err != nil {
		s.logger.ErrorContext(r.Context(), "render Kindle view", "error", err)
	}
}

func (s *Service) kindleSession(w http.ResponseWriter, r *http.Request) *auth.SessionWithUser {
	w.Header().Set("Cache-Control", "private, no-store")
	session, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.kindlePageError(w, r, err)
		return nil
	}
	if session == nil {
		http.Redirect(w, r, "/kindle/sign-in", http.StatusSeeOther)
	}
	return session
}

func (s *Service) handleKindleSignIn(w http.ResponseWriter, r *http.Request) {
	page := kindlePage{SignIn: true, Title: "Sign in"}
	if r.Method == http.MethodPost {
		w.Header().Set("Cache-Control", "private, no-store")
		if err := s.auth.SignInForm(w, r); err != nil {
			page.Error = err.Message
			s.renderKindle(w, r, err.Status, page)
			return
		}
		http.Redirect(w, r, "/kindle", http.StatusSeeOther)
		return
	}
	s.renderKindle(w, r, http.StatusOK, page)
}

func (s *Service) handleKindleSignOut(w http.ResponseWriter, r *http.Request) {
	if s.kindleSession(w, r) == nil {
		return
	}
	if err := s.auth.ValidateCSRF(r); err != nil {
		s.renderKindle(w, r, err.Status, kindlePage{Title: "Sign out", Error: err.Message})
		return
	}
	s.auth.SignOut(w, r)
	http.Redirect(w, r, "/kindle/sign-in", http.StatusSeeOther)
}

const kindlePageSize = 24

const kindleAuthorSQL = `COALESCE((SELECT group_concat(a.name, ', ') FROM book_authors ba
	JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = b.id), '')`

func (s *Service) handleKindleLibrary(w http.ResponseWriter, r *http.Request) {
	session := s.kindleSession(w, r)
	if session == nil {
		return
	}
	query := r.URL.Query()
	search := strings.TrimSpace(query.Get("q"))
	if len(search) > 512 {
		s.renderKindle(w, r, http.StatusBadRequest, kindlePage{Title: "Library", Error: "Search terms are too long"})
		return
	}

	pageNum := clampIntQuery(query.Get("page"), 1, 100_000, 1)
	page := kindlePage{Title: "Library", Search: search}
	pattern := TitleFilterGlob(search)
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT b.id, b.title, `+kindleAuthorSQL+`
		FROM books b
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE ? = '' OR b.title GLOB ? OR EXISTS (
			SELECT 1 FROM book_authors ba JOIN authors a ON a.id = ba.author_id
			WHERE ba.book_id = b.id AND a.name GLOB ?
		)
		ORDER BY b.sort_title, b.id LIMIT ? OFFSET ?
	`, session.User.ID, search, pattern, pattern, kindlePageSize+1, (pageNum-1)*kindlePageSize)
	if err != nil {
		s.kindlePageError(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var book kindleBook
		if err := rows.Scan(&id, &book.Title, &book.Authors); err != nil {
			s.kindlePageError(w, r, err)
			return
		}
		book.Link = "/kindle/books/" + url.PathEscape(id)
		page.Books = append(page.Books, book)
	}
	if err := rows.Err(); err != nil {
		s.kindlePageError(w, r, err)
		return
	}
	pageLink := func(number int) string {
		params := url.Values{"q": {search}, "page": {strconv.Itoa(number)}}
		return "/kindle?" + params.Encode()
	}
	if len(page.Books) > kindlePageSize {
		page.Next = pageLink(pageNum + 1)
		page.Books = page.Books[:kindlePageSize]
	}
	if pageNum > 1 {
		page.Previous = pageLink(pageNum - 1)
	}
	s.renderKindle(w, r, http.StatusOK, page)
}

func (s *Service) handleKindleBook(w http.ResponseWriter, r *http.Request) {
	session := s.kindleSession(w, r)
	if session == nil {
		return
	}
	s.renderKindleBook(w, r, session.User.ID, nil)
}

func (s *Service) renderKindleBook(w http.ResponseWriter, r *http.Request, userID string, deliveryError *httpapi.HTTPError) {
	id := r.PathValue("id")
	book := kindleBook{Link: "/kindle/books/" + url.PathEscape(id)}
	err := s.db.QueryRowContext(r.Context(), `
		SELECT b.title, `+kindleAuthorSQL+` FROM books b
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE b.id = ?
	`, userID, id).Scan(&book.Title, &book.Authors)
	if err != nil {
		s.kindlePageError(w, r, err)
		return
	}
	files, err := listBookFilesDTO(r.Context(), s.db, id)
	if err != nil {
		s.kindlePageError(w, r, err)
		return
	}

	page := kindlePage{
		Book: &book, Title: book.Title, MailEnabled: s.kindleSMTP != nil,
		SendURL: book.Link + "/send",
	}
	if r.URL.Query().Get("sent") == "1" {
		page.Confirmation = kindleAccepted
	}
	for _, file := range files {
		format := strings.ToLower(strings.TrimSpace(file.Format))
		if !isSupportedBookFormat(format) {
			continue
		}
		item := kindleFile{
			ID: file.ID, Label: strings.ToUpper(format),
			Download: "/api/books/" + url.PathEscape(id) + "/download?fileId=" + url.QueryEscape(file.ID),
		}
		page.Files = append(page.Files, item)
		if kindle.SupportedFormat(format) {
			page.SendFiles = append(page.SendFiles, item)
		}
	}
	if page.MailEnabled && len(page.SendFiles) > 0 {
		page.Email, err = s.savedKindleEmail(r.Context(), userID)
		if err != nil {
			s.kindlePageError(w, r, err)
			return
		}
	}
	status := http.StatusOK
	if deliveryError != nil {
		status, page.Error = deliveryError.Status, deliveryError.Message
	}
	s.renderKindle(w, r, status, page)
}

func (s *Service) handleKindleSend(w http.ResponseWriter, r *http.Request) {
	session := s.kindleSession(w, r)
	if session == nil {
		return
	}
	if err := s.auth.ValidateCSRF(r); err != nil {
		s.renderKindle(w, r, err.Status, kindlePage{Title: "Send to Kindle", Error: err.Message})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		s.renderKindle(w, r, http.StatusBadRequest, kindlePage{Title: "Send to Kindle", Error: "Invalid delivery form"})
		return
	}
	input := kindleDelivery{FileID: r.PostForm.Get("fileId"), Email: r.PostForm.Get("email")}
	if err := s.sendToKindle(r.Context(), session.User.ID, r.PathValue("id"), input); err != nil {
		var requestError *httpapi.HTTPError
		if errors.As(err, &requestError) {
			s.renderKindleBook(w, r, session.User.ID, requestError)
		} else {
			s.kindlePageError(w, r, err)
		}
		return
	}
	http.Redirect(w, r, "/kindle/books/"+url.PathEscape(r.PathValue("id"))+"?sent=1", http.StatusSeeOther)
}

func (s *Service) kindlePageError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		s.renderKindle(w, r, http.StatusNotFound, kindlePage{Title: "Book not found", Error: "Book not found"})
		return
	}
	s.logger.ErrorContext(r.Context(), "Kindle view request failed", "error", err)
	s.renderKindle(w, r, http.StatusInternalServerError, kindlePage{Title: "Delb", Error: "Delb could not load this page"})
}
