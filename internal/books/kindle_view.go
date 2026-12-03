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
	"github.com/lancewilhelm/delb/internal/kindle"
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

// kindleNavItems mirror the full app's main views that the Kindle view has.
var kindleNavItems = []struct {
	nav               kindleNav
	label, href, icon string
}{
	{"home", "Home", "/kindle", "house"},
	{"books", "Books", "/kindle/books", "book"},
	{"to-be-read", "To be read", "/kindle/to-be-read", "list-ordered"},
	{"shelves", "Shelves", "/kindle/shelves", "library"},
	{"more", "More", "/kindle/more", "ellipsis"},
}

type kindleNavLink struct {
	Label, Href, Icon string
	Current           bool
}

// NavLinks lists the top navigation with the page's own item marked.
func (v kindleView) NavLinks() []kindleNavLink {
	links := make([]kindleNavLink, len(kindleNavItems))
	for i, item := range kindleNavItems {
		links[i] = kindleNavLink{Label: item.label, Href: item.href, Icon: item.icon, Current: item.nav == v.Nav}
	}
	return links
}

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

const (
	kindleSent        kindleNotice = "sent"
	kindleStatusSaved kindleNotice = "status"
	kindleRatingSaved kindleNotice = "rating"

	kindleProgressSaved kindleNotice = "progress"
	kindleReviewSaved   kindleNotice = "review"
	kindleNoteSaved     kindleNotice = "note"
	kindleNoteDeleted   kindleNotice = "note-deleted"
)

var kindleNotices = map[kindleNotice]string{
	kindleSent:        kindleAccepted,
	kindleStatusSaved: "Your status is saved.",
	kindleRatingSaved: "Your rating is saved.",

	kindleProgressSaved: "Your progress is saved.",
	kindleReviewSaved:   "Your review is saved.",
	kindleNoteSaved:     "Your note is saved.",
	kindleNoteDeleted:   "Your note is deleted.",
}

// kindleNoticeSections are the book page sections that a form returns to.
var kindleNoticeSections = map[kindleNotice]string{
	kindleProgressSaved: "my-reading",
	kindleReviewSaved:   "review",
	kindleNoteSaved:     "notes",
	kindleNoteDeleted:   "notes",
}

var kindleBookRoute = kindlePage{"GET /kindle/books/{id}", "book", "books", (*Service).loadKindleBook}

var kindlePages = append([]kindlePage{
	{"GET /kindle", "home", "home", (*Service).loadKindleHome},
	{"GET /kindle/books", "books", "books", (*Service).loadKindleBooks},
	kindleBookRoute,
	{"GET /kindle/to-be-read", "to_be_read", "to-be-read", (*Service).loadKindleQueue},
	{"GET /kindle/shelves", "shelves", "shelves", (*Service).loadKindleShelves},
	{"GET /kindle/shelves/{id}", "shelf", "shelves", (*Service).loadKindleShelf},
}, kindleBrowsePages()...)

var kindleForms = []kindleForm{
	{"POST /kindle/books/{id}/status", (*Service).kindleSaveStatus},
	{"POST /kindle/books/{id}/rating", (*Service).kindleSaveRating},
	{"POST /kindle/books/{id}/progress", (*Service).kindleLogProgress},
	{"POST /kindle/books/{id}/review", (*Service).kindleSaveReview},
	{"POST /kindle/books/{id}/notes", (*Service).kindleAddNote},
	{"POST /kindle/books/{id}/notes/{noteId}", (*Service).kindleEditNote},
	{"POST /kindle/books/{id}/notes/{noteId}/delete", (*Service).kindleDeleteNote},
	{"POST /kindle/books/{id}/send", (*Service).kindleSend},
}

var kindleTemplates = func() map[string]*template.Template {
	names := []string{"sign_in", "error"}
	for _, page := range kindlePages {
		names = append(names, page.template)
	}
	return parseKindleTemplates(names...)
}()

func parseKindleTemplates(names ...string) map[string]*template.Template {
	layout := template.Must(template.New("layout.html").Funcs(template.FuncMap{"icon": kindleIcon}).ParseFS(kindleFS, "kindle/layout.html"))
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
	mux.HandleFunc("GET /kindle/full-app", func(w http.ResponseWriter, r *http.Request) {
		kindle.ChooseFullApp(w)
		w.Header().Set("Cache-Control", "private, no-store")
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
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
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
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

// kindleSession returns the signed-in reader, or redirects a guest to sign
// in. Opening the Kindle view makes it the default on a Kindle again.
func (s *Service) kindleSession(w http.ResponseWriter, r *http.Request) *auth.SessionWithUser {
	w.Header().Set("Cache-Control", "private, no-store")
	kindle.ChooseKindleView(w, r)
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
	kindle.ChooseKindleView(w, r)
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

func (s *Service) kindleFormSession(w http.ResponseWriter, r *http.Request) *auth.SessionWithUser {
	session := s.kindleSession(w, r)
	if session == nil {
		return nil
	}
	if err := s.auth.ValidateCSRF(r); err != nil {
		s.renderKindleError(w, r, session, err.Status, err.Message)
		return nil
	}
	return session
}

func (s *Service) handleKindleSignOut(w http.ResponseWriter, r *http.Request) {
	session := s.kindleFormSession(w, r)
	if session == nil {
		return
	}
	s.auth.SignOut(w, r)
	http.Redirect(w, r, "/kindle/sign-in", http.StatusSeeOther)
}

func (s *Service) handleKindleForm(w http.ResponseWriter, r *http.Request, form kindleForm) {
	session := s.kindleFormSession(w, r)
	if session == nil {
		return
	}
	// A review holds up to 50,000 characters, so a form may be large.
	r.Body = http.MaxBytesReader(w, r.Body, httpapi.DefaultMaxBodyBytes)
	if err := r.ParseForm(); err != nil {
		s.renderKindleError(w, r, session, http.StatusBadRequest, "Invalid form")
		return
	}
	notice, err := form.act(s, r, session.User.ID)
	var requestError *httpapi.HTTPError
	switch {
	case errors.As(err, &requestError):
		s.serveKindlePage(w, r, session, kindleBookRoute, requestError.Status, requestError.Message)
	case err != nil:
		s.kindlePageError(w, r, session, err)
	default:
		target := "/kindle/books/" + url.PathEscape(r.PathValue("id")) + "?done=" + string(notice)
		if section := kindleNoticeSections[notice]; section != "" {
			target += "#" + section
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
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

// kindleIcons are Lucide icons, the set that the full app uses.
var kindleIcons = map[string]string{
	"house":         `<path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-6a2 2 0 0 1 2.582 0l7 6A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`,
	"book":          `<path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H19a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H6.5a1 1 0 0 1 0-5H20"/>`,
	"list-ordered":  `<path d="M11 5h10m-10 7h10m-10 7h10M4 4h1v5M4 9h2m.5 11H3.4c0-1 2.6-1.925 2.6-3.5a1.5 1.5 0 0 0-2.6-1.02"/>`,
	"library":       `<path d="m16 6l4 14M12 6v14M8 8v12M4 4v16"/>`,
	"search":        `<path d="m21 21l-4.34-4.34"/><circle cx="11" cy="11" r="8"/>`,
	"download":      `<path d="M12 15V3m9 12v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10l5 5l5-5"/>`,
	"send":          `<path d="M14.536 21.686a.5.5 0 0 0 .937-.024l6.5-19a.496.496 0 0 0-.635-.635l-19 6.5a.5.5 0 0 0-.024.937l7.93 3.18a2 2 0 0 1 1.112 1.11zm7.318-19.539l-10.94 10.939"/>`,
	"chevron-left":  `<path d="m15 18l-6-6l6-6"/>`,
	"chevron-right": `<path d="m9 18l6-6l-6-6"/>`,
	"monitor":       `<rect width="20" height="14" x="2" y="3" rx="2"/><path d="M8 21h8m-4-4v4"/>`,
	"ellipsis":      `<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>`,
	"user":          `<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>`,
	"layers":        `<path d="M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83z"/><path d="M2 12a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 12"/><path d="M2 17a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 17"/>`,
	"building-2":    `<path d="M10 12h4m-4-4h4m0 13v-3a2 2 0 0 0-4 0v3"/><path d="M6 10H4a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-2"/><path d="M6 21V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v16"/>`,
	"shapes":        `<path d="M8.3 10a.7.7 0 0 1-.626-1.079L11.4 3a.7.7 0 0 1 1.198-.043L16.3 8.9a.7.7 0 0 1-.572 1.1Z"/><rect width="7" height="7" x="3" y="14" rx="1"/><circle cx="17.5" cy="17.5" r="3.5"/>`,
	"tag":           `<path d="M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.704 8.704a2.426 2.426 0 0 0 3.42 0l6.58-6.58a2.426 2.426 0 0 0 0-3.42z"/><circle cx="7.5" cy="7.5" r=".5" fill="currentColor"/>`,
}

func kindleIcon(name string) template.HTML {
	body, ok := kindleIcons[name]
	if !ok {
		panic("unknown Kindle view icon " + name)
	}
	return template.HTML(`<svg class="icon" viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`)
}
