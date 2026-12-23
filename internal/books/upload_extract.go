package books

import (
	"net/http"
	"strings"

	"github.com/lancewilhelm/delb/internal/comic"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/pdf"
)

const invalidCBZ = "Invalid CBZ file. It must be a ZIP archive with one image for each page."

const invalidCBR = "Invalid CBR file. It must be a RAR archive with one image for each page and no password."

// PrepareUpload returns the format and the bytes that Delb stores for an
// uploaded file. A CBR becomes a CBZ. Every other file stays as it is.
func PrepareUpload(format string, data []byte) (string, []byte, error) {
	if format != "cbr" {
		return format, data, nil
	}
	converted, err := comic.FromCBR(data)
	if err == nil {
		// Report a CBR without pages as a CBR, not as the CBZ it became.
		_, err = comic.ReadUpload(converted, "Untitled", false)
	}
	if err != nil {
		return "", nil, httpapi.NewError(http.StatusBadRequest, invalidCBR)
	}
	return "cbz", converted, nil
}

func ReadUploadContents(format string, data []byte, fallbackTitle string, includeCover bool) (epub.UploadContents, error) {
	fallbackTitle = strings.TrimSpace(fallbackTitle)
	if fallbackTitle == "" {
		fallbackTitle = "Untitled"
	}

	switch strings.ToLower(strings.TrimSpace(format)) {
	case "epub":
		return epub.ReadUpload(data, fallbackTitle, includeCover)
	case "cbz":
		return comic.ReadUpload(data, fallbackTitle, includeCover)
	case "mobi", "azw3":
		return mobi.ReadUpload(data, fallbackTitle, includeCover)
	case "pdf":
		parsed, err := pdf.InspectMetadata(data)
		if err != nil {
			break
		}
		title, author := fallbackTitle, "Unknown Author"
		if parsed.Title != "" {
			title = parsed.Title
		}
		for _, name := range parsed.Authors {
			if name = strings.TrimSpace(name); name != "" {
				author = name
				break
			}
		}
		return epub.UploadContents{Metadata: epub.Metadata{
			Title: title, Author: author, Description: parsed.Description,
			Publisher: parsed.Publisher, Published: parsed.Published,
			Language: parsed.Language, Subjects: parsed.Subjects, ISBN: parsed.ISBN,
		}}, nil
	}
	return epub.UploadContents{Metadata: epub.Metadata{
		Title: fallbackTitle, Author: "Unknown Author",
	}}, nil
}
