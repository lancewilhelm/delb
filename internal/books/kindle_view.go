package books

import (
	"database/sql"
	"embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

//go:embed kindle/*.html
var kindleFS embed.FS

// kindleView is what the shared layout renders. Page is the model of the
// page template named by the route.
type kindleView struct {
	Title  string
	Nav    kindleNav
	Reader string // the signed-in reader's name; empty on the sign-in page
	Error  string
	Notice string
	Page   any
}

// kindleNav names the top navigation item that a page belongs to.
type kindleNav string

// kindlePage is a GET route of the Kindle view. load returns the page title
// and the model for the page template.
type kindlePage struct {
	pattern  string
	template string
	nav      kindleNav
	load     func(s *Service, r *http.Request, userID string) (string, any, error)
}

// kindleForm is a POST route on a book page. It redirects back to the book
// with a notice, or renders the book page again with the request error.
type kindleForm struct {
	pattern string
	act     func(s *Service, r *http.Request, userID string) (kindleNotice, error)
}

// kindleNotice is the confirmation that a book page shows after a form.
type kindleNotice string

const kindleSent kindleNotice = "sent"

var kindleNotices = map[kindleNotice]string{
	kindleSent: kindleAccepted,
}

var kindleBookPage = kindlePage{"GET /kindle/books/{id}", "book", "", (*Service).kindleBook}

var kindlePages = []kindlePage{
	{"GET /kindle", "library", "", (*Service).kindleLibrary},
	kindleBookPage,
}

var kindleForms = []kindleForm{
	{"POST /kindle/books/{id}/send", (*Service).kindleSend},
}

var kindleTemplates = parseKindleTemplates("sign_in", "error", "library", "book")

func parseKindleTemplates(names ...string) map[string]*template.Template {
	layout := template.Must(template.ParseFS(kindleFS, "kindle/layout.html"))
	out := make(map[string]*template.Template, len(names))
	for _, name := range names {
		out[name] = template.Must(template.Must(layout.Clone()).ParseFS(kindleFS, "kindle/"+name+".html"))
	}
	return out
}

func (s *Service) registerKindleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /kindle/sign-in", s.handleKindleSignIn)
	mux.HandleFunc("POST /kindle/sign-in", s.handleKindleSignIn)
	mux.HandleFunc("POST /kindle/sign-out", s.handleKindleSignOut)
	for _, page := range kindlePages {
		mux.HandleFunc(page.pattern, func(w http.ResponseWriter, r *http.Request) {
			if session := s.kindleSession(w, r); session != nil {
				s.serveKindlePage(w, r, session, page, http.StatusOK, "")
			}
		})
	}
	for _, form := range kindleForms {
		mux.HandleFunc(form.pattern, func(w http.ResponseWriter, r *http.Request) {
			s.handleKindleForm(w, r, form)
		})
	}
}

func (s *Service) renderKindle(w http.ResponseWriter, r *http.Request, status int, name string, view kindleView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	if err := kindleTemplates[name].ExecuteTemplate(w, "layout.html", view); err != nil {
		s.logger.ErrorContext(r.Context(), "render Kindle view", "error", err)
	}
}

func (s *Service) serveKindlePage(w http.ResponseWriter, r *http.Request, session *auth.SessionWithUser, page kindlePage, status int, errorMessage string) {
	title, model, err := page.load(s, r, session.User.ID)
	if err != nil {
		s.kindlePageError(w, r, session, err)
		return
	}
	s.renderKindle(w, r, status, page.template, kindleView{
		Title: title, Nav: page.nav, Reader: session.User.Name, Error: errorMessage,
		Notice: kindleNotices[kindleNotice(r.URL.Query().Get("done"))], Page: model,
	})
}

func (s *Service) kindleSession(w http.ResponseWriter, r *http.Request) *auth.SessionWithUser {
	w.Header().Set("Cache-Control", "private, no-store")
	session, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.kindlePageError(w, r, nil, err)
		return nil
	}
	if session == nil {
		http.Redirect(w, r, "/kindle/sign-in", http.StatusSeeOther)
	}
	return session
}

func (s *Service) handleKindleSignIn(w http.ResponseWriter, r *http.Request) {
	view := kindleView{Title: "Sign in"}
	if r.Method == http.MethodPost {
		w.Header().Set("Cache-Control", "private, no-store")
		if err := s.auth.SignInForm(w, r); err != nil {
			view.Error = err.Message
			s.renderKindle(w, r, err.Status, "sign_in", view)
			return
		}
		http.Redirect(w, r, "/kindle", http.StatusSeeOther)
		return
	}
	s.renderKindle(w, r, http.StatusOK, "sign_in", view)
}

func (s *Service) handleKindleSignOut(w http.ResponseWriter, r *http.Request) {
	session := s.kindleSession(w, r)
	if session == nil {
		return
	}
	if err := s.auth.ValidateCSRF(r); err != nil {
		s.renderKindleError(w, r, session, err.Status, err.Message)
		return
	}
	s.auth.SignOut(w, r)
	http.Redirect(w, r, "/kindle/sign-in", http.StatusSeeOther)
}

func (s *Service) handleKindleForm(w http.ResponseWriter, r *http.Request, form kindleForm) {
	session := s.kindleSession(w, r)
	if session == nil {
		return
	}
	if err := s.auth.ValidateCSRF(r); err != nil {
		s.renderKindleError(w, r, session, err.Status, err.Message)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		s.renderKindleError(w, r, session, http.StatusBadRequest, "Invalid form")
		return
	}
	notice, err := form.act(s, r, session.User.ID)
	var requestError *httpapi.HTTPError
	switch {
	case errors.As(err, &requestError):
		s.serveKindlePage(w, r, session, kindleBookPage, requestError.Status, requestError.Message)
	case err != nil:
		s.kindlePageError(w, r, session, err)
	default:
		http.Redirect(w, r, "/kindle/books/"+url.PathEscape(r.PathValue("id"))+"?done="+string(notice), http.StatusSeeOther)
	}
}

func (s *Service) renderKindleError(w http.ResponseWriter, r *http.Request, session *auth.SessionWithUser, status int, message string) {
	view := kindleView{Title: "Delb", Error: message}
	if session != nil {
		view.Reader = session.User.Name
	}
	s.renderKindle(w, r, status, "error", view)
}

func (s *Service) kindlePageError(w http.ResponseWriter, r *http.Request, session *auth.SessionWithUser, err error) {
	var requestError *httpapi.HTTPError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		s.renderKindleError(w, r, session, http.StatusNotFound, "Book not found")
	case errors.As(err, &requestError):
		s.renderKindleError(w, r, session, requestError.Status, requestError.Message)
	default:
		s.logger.ErrorContext(r.Context(), "Kindle view request failed", "error", err)
		s.renderKindleError(w, r, session, http.StatusInternalServerError, "Delb could not load this page")
	}
}
