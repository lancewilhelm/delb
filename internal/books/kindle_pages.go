package books

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
)

type kindleBookLink struct {
	Link, Title, Authors string
}

type kindleFile struct {
	ID, Label, Download string
}

type kindleLibraryPage struct {
	Search         string
	Books          []kindleBookLink
	Previous, Next string
}

type kindleBookDetail struct {
	Book        kindleBookLink
	Files       []kindleFile
	SendFiles   []kindleFile
	MailEnabled bool
	SendURL     string
	Email       string
}

const kindlePageSize = 24

const kindleAuthorSQL = `COALESCE((SELECT group_concat(a.name, ', ') FROM book_authors ba
	JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = b.id), '')`

func (s *Service) kindleLibrary(r *http.Request, userID string) (string, any, error) {
	query := r.URL.Query()
	search := strings.TrimSpace(query.Get("q"))
	if len(search) > 512 {
		return "", nil, httpapi.NewError(http.StatusBadRequest, "Search terms are too long")
	}
	pageNum := clampIntQuery(query.Get("page"), 1, 100_000, 1)
	page := kindleLibraryPage{Search: search}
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
	`, userID, search, pattern, pattern, kindlePageSize+1, (pageNum-1)*kindlePageSize)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var book kindleBookLink
		if err := rows.Scan(&id, &book.Title, &book.Authors); err != nil {
			return "", nil, err
		}
		book.Link = "/kindle/books/" + url.PathEscape(id)
		page.Books = append(page.Books, book)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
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
	return "Library", page, nil
}

func (s *Service) kindleBook(r *http.Request, userID string) (string, any, error) {
	id := r.PathValue("id")
	book := kindleBookLink{Link: "/kindle/books/" + url.PathEscape(id)}
	err := s.db.QueryRowContext(r.Context(), `
		SELECT b.title, `+kindleAuthorSQL+` FROM books b
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE b.id = ?
	`, userID, id).Scan(&book.Title, &book.Authors)
	if err != nil {
		return "", nil, err
	}
	files, err := listBookFilesDTO(r.Context(), s.db, id)
	if err != nil {
		return "", nil, err
	}
	page := kindleBookDetail{Book: book, MailEnabled: s.kindleSMTP != nil, SendURL: book.Link + "/send"}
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
		if page.Email, err = s.savedKindleEmail(r.Context(), userID); err != nil {
			return "", nil, err
		}
	}
	return book.Title, page, nil
}

func (s *Service) kindleSend(r *http.Request, userID string) (kindleNotice, error) {
	input := kindleDelivery{FileID: r.PostForm.Get("fileId"), Email: r.PostForm.Get("email")}
	return kindleSent, s.sendToKindle(r.Context(), userID, r.PathValue("id"), input)
}
