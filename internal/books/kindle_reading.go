package books

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

// kindleProgress is the progress part of My reading: the latest entry, the
// Log your page form, and the history, as BookProgressHistory shows them.
type kindleProgress struct {
	URL         string
	Percent     string // the latest percent read, or "" before any entry
	Where       string // "Page 120 of 320", or the date of a percent entry
	Pages       int64  // the page count; 0 logs percents only
	Placeholder string
	Today       string
	History     []kindleProgressEntry // the latest entries, shown first
	Older       []kindleProgressEntry
	MoreLabel   string // the label that opens Older
}

type kindleProgressEntry struct {
	Date, Where, Source, Delta string
}

type kindleReview struct {
	URL, Text, Updated string
	Spoilers           bool
}

type kindleNotes struct {
	URL   string
	Page  string // the page that a new note starts with: the latest logged page
	Items []kindleNote
}

type kindleNote struct {
	ID, Page, Body, Text, Date string
	EditURL, DeleteURL         string
}

const (
	kindleHistoryShown = 6  // BookProgressHistory's short list
	kindleHistoryLimit = 50 // GET /api/books/{id}/progress's list
)

var kindleProgressSources = map[string]string{
	"reader":          "Reader",
	"status-finished": "Marked finished",
	pastFinishSource:  "Marked finished",
	restartSource:     "Started again",
	"manual":          "Manually logged",
}

// kindleDay writes an ISO time as a local date, such as "Nov 30".
func kindleDay(iso, layout string) string {
	t, err := time.Parse(time.RFC3339Nano, iso)
	if err != nil {
		return iso
	}
	return t.In(time.Local).Format(layout)
}

func kindlePercent(value float64) string {
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
}

func kindleSigned(value float64) string {
	sign := "±"
	if value > 0 {
		sign = "+"
	} else if value < 0 {
		sign = "−"
	}
	return sign + strconv.FormatFloat(math.Abs(value), 'f', -1, 64)
}

func (s *Service) loadKindleProgress(ctx context.Context, userID, bookID, bookLink string) (kindleProgress, *int64, error) {
	snapshot, err := ReadReadingProgress(ctx, s.db, userID, bookID, kindleHistoryLimit+1)
	if err != nil {
		return kindleProgress{}, nil, err
	}
	progress := kindleProgress{URL: bookLink + "/progress", Today: time.Now().Format("2006-01-02"), Placeholder: "Page"}
	if snapshot.PageCount != nil && *snapshot.PageCount > 0 {
		progress.Pages = *snapshot.PageCount
	} else {
		progress.Placeholder = "0–100"
	}
	var latestPage *int64
	if latest := snapshot.Latest; latest != nil {
		progress.Percent = kindlePercent(latest.ProgressPercent)
		progress.Where = "Logged " + kindleDay(latest.OccurredAt, "Jan 2")
		if latest.PageNumber != nil {
			latestPage = latest.PageNumber
			progress.Where = "Page " + strconv.FormatInt(*latest.PageNumber, 10)
			if progress.Pages > 0 {
				progress.Where += " of " + strconv.FormatInt(progress.Pages, 10)
				progress.Placeholder = strconv.FormatInt(*latest.PageNumber, 10)
			}
		}
	}

	history := snapshot.History
	hasMore := len(history) > kindleHistoryLimit
	if hasMore {
		history = history[:kindleHistoryLimit]
	}
	entries := make([]kindleProgressEntry, len(history))
	for i, entry := range history {
		row := kindleProgressEntry{
			Date:   kindleDay(entry.OccurredAt, "Jan 2"),
			Where:  kindlePercent(entry.ProgressPercent) + "%",
			Source: kindleProgressSources[entry.Source],
			Delta:  "started",
		}
		if entry.PageNumber != nil {
			row.Where = "Page " + strconv.FormatInt(*entry.PageNumber, 10)
		}
		// Each row shows how far it moved past the entry before it.
		if i+1 < len(history) {
			previous := history[i+1]
			if entry.PageNumber != nil && previous.PageNumber != nil {
				row.Delta = kindleSigned(float64(*entry.PageNumber - *previous.PageNumber))
			} else {
				row.Delta = kindleSigned(math.Round((entry.ProgressPercent-previous.ProgressPercent)*10)/10) + "%"
			}
		} else if hasMore {
			row.Delta = ""
		}
		entries[i] = row
	}
	if len(entries) > kindleHistoryShown {
		progress.History, progress.Older = entries[:kindleHistoryShown], entries[kindleHistoryShown:]
		progress.MoreLabel = "Show all " + strconv.Itoa(len(entries)) + " entries"
		if hasMore {
			progress.MoreLabel = "Show latest " + strconv.Itoa(len(entries)) + " entries"
		}
	} else {
		progress.History = entries
	}
	return progress, latestPage, nil
}

// notePage matches the page that BookNotes stores in front of a note.
var notePage = regexp.MustCompile(`^p\. (\d+) — ([\s\S]*)$`)

func (s *Service) loadKindleNotes(ctx context.Context, userID, bookID, bookLink string, latestPage *int64) (kindleNotes, error) {
	notes, err := listNotes(ctx, s.db, userID, bookID)
	if err != nil {
		return kindleNotes{}, err
	}
	out := kindleNotes{URL: bookLink + "/notes", Items: make([]kindleNote, len(notes))}
	if latestPage != nil {
		out.Page = strconv.FormatInt(*latestPage, 10)
	}
	for i, note := range notes {
		item := kindleNote{
			ID: note.ID, Body: note.Text, Text: note.Text,
			Date:    kindleDay(note.CreatedAt, "Jan 2, 2006"),
			EditURL: out.URL + "/" + url.PathEscape(note.ID),
		}
		item.DeleteURL = item.EditURL + "/delete"
		if match := notePage.FindStringSubmatch(note.Text); match != nil {
			item.Page, item.Body = "p. "+match[1], match[2]
		}
		out.Items[i] = item
	}
	return out, nil
}

func (s *Service) loadKindleReview(ctx context.Context, userID, bookID, bookLink string) (kindleReview, error) {
	review, err := readReview(ctx, s.db, userID, bookID)
	if err != nil {
		return kindleReview{}, err
	}
	out := kindleReview{URL: bookLink + "/review", Text: review.Text, Spoilers: review.ContainsSpoilers}
	if review.UpdatedAt != nil {
		out.Updated = kindleDay(*review.UpdatedAt, "Jan 2, 2006")
	}
	return out, nil
}

// kindleLogProgress checks the Log your page form the way BookProgressLog
// does, then logs through RecordManualProgress like the JSON API.
func (s *Service) kindleLogProgress(r *http.Request, userID string) (kindleNotice, error) {
	raw := strings.TrimSpace(r.PostForm.Get("value"))
	byPage := r.PostForm.Get("unit") == "page"
	if raw == "" {
		if byPage {
			return "", httpapi.NewError(http.StatusBadRequest, "Enter a page number.")
		}
		return "", httpapi.NewError(http.StatusBadRequest, "Enter a percent.")
	}
	value, err := strconv.ParseFloat(raw, 64)
	var percent *float64
	var page *int64
	if byPage {
		if err != nil || value < 0 || value != math.Trunc(value) || value > math.MaxInt32 {
			return "", httpapi.NewError(http.StatusBadRequest, "Use a whole page number.")
		}
		n := int64(value)
		page = &n
	} else {
		if err != nil || math.IsNaN(value) || value < 0 || value > 100 {
			return "", httpapi.NewError(http.StatusBadRequest, "Use a percent from 0 to 100.")
		}
		percent = &value
	}
	date := strings.TrimSpace(r.PostForm.Get("date"))
	occurred, invalid := parseDateString(date)
	if invalid {
		return "", httpapi.NewError(http.StatusBadRequest, "Enter a date as YYYY-MM-DD.")
	}
	var when *ManualProgressTime
	if occurred != nil {
		when = &ManualProgressTime{UnixSeconds: *occurred, DateOnly: ymdStrictRe.MatchString(date)}
	}
	_, err = RecordManualProgress(r.Context(), s.db, userID, r.PathValue("id"), percent, page, when, nil)
	return kindleProgressSaved, err
}

// kindleFormText reads a textarea. Browsers send its line breaks as CRLF;
// the app sends LF, so the stored text is the same from either.
func kindleFormText(r *http.Request) string {
	return strings.ReplaceAll(r.PostForm.Get("text"), "\r\n", "\n")
}

func (s *Service) kindleSaveReview(r *http.Request, userID string) (kindleNotice, error) {
	_, err := s.saveReview(r.Context(), userID, r.PathValue("id"), kindleFormText(r), r.PostForm.Get("spoilers") == "on")
	return kindleReviewSaved, err
}

// kindleAddNote stores a note with its page in front, as BookNotes does.
func (s *Service) kindleAddNote(r *http.Request, userID string) (kindleNotice, error) {
	text := kindleFormText(r)
	if strings.TrimSpace(text) == "" {
		return "", errInvalidNote
	}
	if page := strings.TrimSpace(r.PostForm.Get("page")); page != "" {
		n, err := strconv.Atoi(page)
		if err != nil || n < 1 {
			return "", httpapi.NewError(http.StatusBadRequest, "Use a whole page number.")
		}
		text = "p. " + strconv.Itoa(n) + " — " + text
	}
	_, err := s.createNote(r.Context(), userID, r.PathValue("id"), text)
	return kindleNoteSaved, err
}

func (s *Service) kindleEditNote(r *http.Request, userID string) (kindleNotice, error) {
	_, err := s.updateNote(r.Context(), userID, r.PathValue("id"), r.PathValue("noteId"), kindleFormText(r))
	return kindleNoteSaved, err
}

func (s *Service) kindleDeleteNote(r *http.Request, userID string) (kindleNotice, error) {
	return kindleNoteDeleted, s.deleteNote(r.Context(), userID, r.PathValue("id"), r.PathValue("noteId"))
}
