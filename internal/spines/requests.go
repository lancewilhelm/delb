package spines

import (
	"encoding/json"
	"net/http"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

func readSpineRevision(r *http.Request) (string, error) {
	raw, err := httpapi.ReadBodyBounded(r, maxSpineDeleteBodyBytes)
	if err != nil {
		return "", err
	}

	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return "", httpapi.NewError(http.StatusBadRequest, "Missing spine revision")
	}

	var revision string
	if rawRevision, ok := fields["revision"]; !ok || json.Unmarshal(rawRevision, &revision) != nil {
		return "", httpapi.NewError(http.StatusBadRequest, "Missing spine revision")
	}
	return revision, nil
}

type spineUpload struct {
	file     *books.MultipartPart
	edits    *SpineEdits
	revision string
	settings *books.MultipartPart
}

func readSpineUpload(r *http.Request) (spineUpload, error) {
	parts, err := books.ReadBoundedMultipart(r, maxSpineUploadBodyBytes)
	if err != nil {
		return spineUpload{}, err
	}

	var file, edits, revision, settings *books.MultipartPart
	for i := range parts {
		part := &parts[i]
		switch part.Name {
		case "file":
			if part.Filename != "" && file == nil {
				file = part
			}
		case "edits":
			if edits == nil {
				edits = part
			}
		case "revision":
			if revision == nil {
				revision = part
			}
		case "settings":
			if settings == nil {
				settings = part
			}
		}
	}

	var rawEdits any
	if edits == nil || json.Unmarshal(edits.Data, &rawEdits) != nil {
		return spineUpload{}, httpapi.NewError(http.StatusBadRequest, "Invalid spine edits")
	}
	parsedEdits, ok := ParseSpineEdits(rawEdits)
	if !ok || revision == nil {
		return spineUpload{}, httpapi.NewError(http.StatusBadRequest, "Invalid spine edits or revision")
	}

	return spineUpload{file: file, edits: parsedEdits, revision: string(revision.Data), settings: settings}, nil
}
