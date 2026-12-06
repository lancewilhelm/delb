package books

import (
	"strings"

	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/pdf"
)

func ReadUploadContents(format string, data []byte, fallbackTitle string, includeCover bool) (epub.UploadContents, error) {
	fallbackTitle = strings.TrimSpace(fallbackTitle)
	if fallbackTitle == "" {
		fallbackTitle = "Untitled"
	}

	switch strings.ToLower(strings.TrimSpace(format)) {
	case "epub":
		return epub.ReadUpload(data, fallbackTitle, includeCover)
	case "mobi", "azw3":
		parsed, err := mobi.ReadUpload(data, fallbackTitle, includeCover)
		if err != nil {
			return epub.UploadContents{}, err
		}
		var cover *epub.CoverImage
		if parsed.Cover != nil {
			cover = &epub.CoverImage{
				Data:      parsed.Cover.Data,
				MediaType: parsed.Cover.MediaType,
			}
		}
		return epub.UploadContents{
			Metadata: epub.Metadata{
				Title:       parsed.Metadata.Title,
				Author:      parsed.Metadata.Author,
				Description: parsed.Metadata.Description,
				Language:    parsed.Metadata.Language,
				Identifier:  parsed.Metadata.Identifier,
				Publisher:   parsed.Metadata.Publisher,
				Published:   parsed.Metadata.Published,
				Subject:     parsed.Metadata.Subject,
				Subjects:    parsed.Metadata.Subjects,
				ISBN:        parsed.Metadata.ISBN,
			},
			Cover: cover,
		}, nil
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
