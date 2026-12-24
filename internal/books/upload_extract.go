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

var invalidArchives = map[string]string{
	"cbr": "Invalid CBR file. It must be a RAR archive with one image for each page and no password.",
	"cb7": "Invalid CB7 file. It must be a 7z archive with one image for each page and no password.",
	"cbt": "Invalid CBT file. It must be a tar archive with one image for each page.",
}

// PrepareUpload returns the format and the bytes that Delb stores for an
// uploaded file. A comic in another archive than ZIP becomes a CBZ, also when
// it is named CBZ. Every other file stays as it is.
func PrepareUpload(format string, data []byte) (string, []byte, error) {
	if format != "cbz" && !comic.Converts(format) {
		return format, data, nil
	}
	converted, err := comic.ToCBZ(data)
	if err == nil {
		// Report a CB7 without pages as a CB7, not as the CBZ it became.
		_, err = comic.ReadUpload(converted, "Untitled", false)
	}
	if err != nil {
		if format == "cbz" {
			// The caller reports a bad CBZ.
			return format, data, nil
		}
		return "", nil, httpapi.NewError(http.StatusBadRequest, invalidArchives[format])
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
