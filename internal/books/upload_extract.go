package books

import (
	"strings"

	"github.com/lancewilhelm/delb/internal/comic"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/pdf"
)

const invalidCBZ = "Invalid CBZ file. It must be a ZIP archive with one image for each page."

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
