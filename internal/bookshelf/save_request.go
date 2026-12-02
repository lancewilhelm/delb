package bookshelf

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

type bookshelfSaveRequest struct {
	revision       int
	token          string
	arrangement    *Bookshelf
	rawArrangement json.RawMessage
}

func parseBookshelfSaveRequest(raw []byte, invalidRequest, invalidArrangement string) (bookshelfSaveRequest, error) {
	var fields map[string]json.RawMessage
	if len(strings.TrimSpace(string(raw))) == 0 || json.Unmarshal(raw, &fields) != nil || fields == nil {
		return bookshelfSaveRequest{}, httpapi.NewError(http.StatusBadRequest, invalidRequest)
	}

	revRaw, hasRev := fields["revision"]
	tokenRaw, hasToken := fields["token"]
	arrRaw, hasArr := fields["arrangement"]
	rev, revOK := parseSafeNonNegInt(revRaw)
	var token string
	tokenOK := hasToken && json.Unmarshal(tokenRaw, &token) == nil
	if !hasRev || !revOK || !tokenOK || !hasArr {
		return bookshelfSaveRequest{}, httpapi.NewError(http.StatusBadRequest, invalidRequest)
	}

	arrangement := ParseBookshelfJSON(arrRaw)
	if arrangement == nil {
		return bookshelfSaveRequest{}, httpapi.NewError(http.StatusBadRequest, invalidArrangement)
	}
	return bookshelfSaveRequest{
		revision:       rev,
		token:          token,
		arrangement:    arrangement,
		rawArrangement: arrRaw,
	}, nil
}
