package kitsu

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/luevano/libmangal/metadata"
)

// libraryEntry is the user's list entry of a manga.
type libraryEntry struct {
	ID string
	libraryEntryAttributes
	// Chapters is the manga's chapterCount, 0 unknown.
	Chapters int
}

type libraryEntryAttributes struct {
	// Status is one of current, planned, completed, on_hold, dropped.
	Status   string `json:"status,omitempty"`
	Progress int    `json:"progress"`
	// StartedAt and FinishedAt are empty for none
	StartedAt    string `json:"startedAt,omitempty"`
	FinishedAt   string `json:"finishedAt,omitempty"`
	RatingTwenty *int   `json:"ratingTwenty,omitempty"`
	Private      bool   `json:"private,omitempty"`
	// Reconsuming is rereading (status current)
	Reconsuming bool `json:"reconsuming,omitempty"`
}

// statuses are Kitsu's library statuses: rereading is current and reconsuming.
var statuses = map[metadata.ListStatus]string{
	metadata.ListReading:    "current",
	metadata.ListRereading:  "current",
	metadata.ListCompleted:  "completed",
	metadata.ListOnHold:     "on_hold",
	metadata.ListDropped:    "dropped",
	metadata.ListPlanToRead: "planned",
}

// kitsuDate is the date at noon UTC: the same day in nearly every time zone Kitsu shows it in.
func kitsuDate(d time.Time) string {
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
}

// localDate is Kitsu's time as a local date, zero for "".
func localDate(at string) (time.Time, error) {
	if at == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}, err
	}
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local), nil
}

type libraryEntryResource struct {
	ID            string                    `json:"id,omitempty"`
	Type          string                    `json:"type"`
	Attributes    any                       `json:"attributes"`
	Relationships map[string]map[string]ref `json:"relationships,omitempty"`
}

type libraryEntryBody struct {
	Data libraryEntryResource `json:"data"`
}

// SetMangaProgress sets the reading progress for a given manga metadata id.
func (p *Kitsu) SetMangaProgress(ctx context.Context, id, chapterNumber int) error {
	if id == 0 {
		return errors.New("set progress: kitsu: invalid manga id 0")
	}
	token, user := p.session.Get()
	if token == "" || user == nil {
		return fmt.Errorf("set progress of manga %d: kitsu: %w", id, metadata.ErrUnauthorized)
	}

	entry, err := p.libraryEntry(ctx, user, id)
	if err != nil {
		return fmt.Errorf("set progress of manga %d: get library entry: %w", id, err)
	}

	var body libraryEntryBody
	method, path := http.MethodPost, "library-entries"
	if entry != nil {
		// reading an older chapter (or rereading) shouldn't lower the progress
		if entry.Progress >= chapterNumber {
			p.logger.Log("progress of manga %d is already %d (%s), not setting %d", id, entry.Progress, entry.Status, chapterNumber)
			return nil
		}
		// Kitsu makes any progress change current: a completed manga stays completed (restore)
		method, path = http.MethodPatch, "library-entries/"+entry.ID
		body.Data = libraryEntryResource{ID: entry.ID, Type: "libraryEntries", Attributes: libraryEntryAttributes{Progress: chapterNumber}}
		if entry.Status == "completed" {
			if err := p.request(ctx, method, path, url.Values{}, body, nil); err != nil {
				return fmt.Errorf("set progress of manga %d: %w", id, err)
			}
			if err := p.patchEntry(ctx, entry.ID, map[string]any{"status": "completed"}); err != nil {
				return fmt.Errorf("set progress of manga %d: keep it completed: %w", id, err)
			}
			return nil
		}
	} else {
		body.Data = libraryEntryResource{
			Type:       "libraryEntries",
			Attributes: libraryEntryAttributes{Status: "current", Progress: chapterNumber},
			Relationships: map[string]map[string]ref{
				"user":  {"data": {ID: strconv.Itoa(user.IDProvider), Type: "users"}},
				"media": {"data": {ID: strconv.Itoa(id), Type: "manga"}},
			},
		}
	}

	if err := p.request(ctx, method, path, url.Values{}, body, nil); err != nil {
		return fmt.Errorf("set progress of manga %d: %w", id, err)
	}
	return nil
}

// SetListEntry sets the manga's library entry exactly (see metadata.ListEntrySetter),
// adding it as being read when it isn't in the library. The score is ratingTwenty (2-20);
// rereading is current and reconsuming. Kitsu changes an entry on its own when it's saved
// (a progress change makes it current, a status change to current or completed fills empty
// dates): what was asked for is set again in follow-up requests.
func (p *Kitsu) SetListEntry(ctx context.Context, id int, entry metadata.ListEntry) error {
	if id == 0 {
		return errors.New("set list entry: kitsu: invalid manga id 0")
	}
	attrs := map[string]any{}
	if entry.Status != "" {
		status, ok := statuses[entry.Status]
		if !ok {
			return fmt.Errorf("set list entry of manga %d: kitsu: no status %q", id, entry.Status)
		}
		attrs["status"] = status
		attrs["reconsuming"] = entry.Status == metadata.ListRereading
	}
	if entry.Score != nil && *entry.Score != 0 && (*entry.Score < 2 || *entry.Score > 20) {
		return fmt.Errorf("set list entry of manga %d: kitsu: score %d isn't 2-20", id, *entry.Score)
	}
	token, user := p.session.Get()
	if token == "" || user == nil {
		return fmt.Errorf("set list entry of manga %d: kitsu: %w", id, metadata.ErrUnauthorized)
	}

	current, err := p.libraryEntry(ctx, user, id)
	if err != nil {
		return fmt.Errorf("set list entry of manga %d: get library entry: %w", id, err)
	}
	if entry.Progress != nil {
		attrs["progress"] = *entry.Progress
	}
	// null clears a date or the rating
	if entry.ClearStartDate {
		attrs["startedAt"] = nil
	} else if !entry.StartDate.IsZero() {
		attrs["startedAt"] = kitsuDate(entry.StartDate)
	}
	if entry.ClearFinishDate {
		attrs["finishedAt"] = nil
	} else if !entry.FinishDate.IsZero() {
		attrs["finishedAt"] = kitsuDate(entry.FinishDate)
	}
	if entry.Score != nil {
		attrs["ratingTwenty"] = nil
		if *entry.Score != 0 {
			attrs["ratingTwenty"] = *entry.Score
		}
	}
	if entry.Private != nil {
		attrs["private"] = *entry.Private
	}

	var body libraryEntryBody
	method, path := http.MethodPost, "library-entries"
	if current != nil {
		method, path = http.MethodPatch, "library-entries/"+current.ID
		body.Data = libraryEntryResource{ID: current.ID, Type: "libraryEntries", Attributes: attrs}
	} else {
		if attrs["status"] == nil {
			attrs["status"] = "current"
		}
		body.Data = libraryEntryResource{
			Type:       "libraryEntries",
			Attributes: attrs,
			Relationships: map[string]map[string]ref{
				"user":  {"data": {ID: strconv.Itoa(user.IDProvider), Type: "users"}},
				"media": {"data": {ID: strconv.Itoa(id), Type: "manga"}},
			},
		}
	}
	if err := p.request(ctx, method, path, url.Values{}, body, nil); err != nil {
		return fmt.Errorf("set list entry of manga %d: %w", id, err)
	}
	if current == nil {
		return nil
	}
	sent, _ := attrs["status"].(string)
	want := cmp.Or(sent, current.Status)
	progressed := entry.Progress != nil && *entry.Progress != current.Progress
	// a progress change made it current, a resent unchanged status didn't stop that
	restore := progressed && want != "current" && (sent == "" || sent == current.Status)
	if restore {
		if err := p.patchEntry(ctx, current.ID, map[string]any{"status": want}); err != nil {
			return fmt.Errorf("set list entry of manga %d: keep its status: %w", id, err)
		}
	}
	// becoming current or completed filled the empty dates: cleared again
	if (sent != "" && sent != current.Status) || restore || progressed {
		clear := map[string]any{}
		if entry.ClearStartDate {
			clear["startedAt"] = nil
		}
		if entry.ClearFinishDate {
			clear["finishedAt"] = nil
		}
		if len(clear) != 0 {
			if err := p.patchEntry(ctx, current.ID, clear); err != nil {
				return fmt.Errorf("set list entry of manga %d: clear its dates: %w", id, err)
			}
		}
	}
	return nil
}

// patchEntry sets the library entry's attributes.
func (p *Kitsu) patchEntry(ctx context.Context, entryID string, attrs map[string]any) error {
	body := libraryEntryBody{Data: libraryEntryResource{ID: entryID, Type: "libraryEntries", Attributes: attrs}}
	return p.request(ctx, http.MethodPatch, "library-entries/"+entryID, url.Values{}, body, nil)
}

// GetListEntry is the manga's library entry (see metadata.ListEntryGetter).
func (p *Kitsu) GetListEntry(ctx context.Context, id int) (metadata.ListEntryState, bool, error) {
	if id == 0 {
		return metadata.ListEntryState{}, false, errors.New("get list entry: kitsu: invalid manga id 0")
	}
	token, user := p.session.Get()
	if token == "" || user == nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: kitsu: %w", id, metadata.ErrUnauthorized)
	}
	entry, err := p.libraryEntry(ctx, user, id)
	if err != nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: %w", id, err)
	}
	if entry == nil {
		return metadata.ListEntryState{}, false, nil
	}
	state := metadata.ListEntryState{Progress: entry.Progress, Status: entry.Status, Private: entry.Private, Chapters: entry.Chapters}
	if entry.RatingTwenty != nil {
		state.Score = *entry.RatingTwenty
	}
	for s, own := range statuses {
		if own == entry.Status && s != metadata.ListRereading {
			state.ListStatus = s
		}
	}
	if entry.Status == "current" && entry.Reconsuming {
		state.ListStatus = metadata.ListRereading
	}
	if state.StartDate, err = localDate(entry.StartedAt); err != nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: kitsu: start date %q: %w", id, entry.StartedAt, err)
	}
	if state.FinishDate, err = localDate(entry.FinishedAt); err != nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: kitsu: finish date %q: %w", id, entry.FinishedAt, err)
	}
	return state, true, nil
}

// RemoveListEntry deletes the manga's library entry (see metadata.ListEntryRemover).
func (p *Kitsu) RemoveListEntry(ctx context.Context, id int) error {
	if id == 0 {
		return errors.New("remove list entry: kitsu: invalid manga id 0")
	}
	token, user := p.session.Get()
	if token == "" || user == nil {
		return fmt.Errorf("remove list entry of manga %d: kitsu: %w", id, metadata.ErrUnauthorized)
	}
	entry, err := p.libraryEntry(ctx, user, id)
	if err != nil {
		return fmt.Errorf("remove list entry of manga %d: get library entry: %w", id, err)
	}
	if entry == nil {
		return nil
	}
	if err := p.request(ctx, http.MethodDelete, "library-entries/"+entry.ID, url.Values{}, nil, nil); err != nil {
		return fmt.Errorf("remove list entry of manga %d: %w", id, err)
	}
	return nil
}

// libraryEntry is the authenticated user's entry of the manga, nil if not in the library.
func (p *Kitsu) libraryEntry(ctx context.Context, user *User, mangaID int) (*libraryEntry, error) {
	params := url.Values{}
	params.Set("filter[user_id]", strconv.Itoa(user.IDProvider))
	params.Set("filter[manga_id]", strconv.Itoa(mangaID))
	params.Set("fields[libraryEntries]", "status,progress,startedAt,finishedAt,ratingTwenty,private,reconsuming,manga")
	params.Set("include", "manga")
	params.Set("fields[manga]", "chapterCount")
	params.Set("page[limit]", "1")

	var doc document
	if err := p.request(ctx, http.MethodGet, "library-entries", params, nil, &doc); err != nil {
		return nil, err
	}
	entries, err := doc.resources()
	if err != nil {
		return nil, fmt.Errorf("kitsu: decode response: %w", err)
	}
	if len(entries) == 0 {
		return nil, nil
	}
	var attrs libraryEntryAttributes
	if err := json.Unmarshal(entries[0].Attributes, &attrs); err != nil {
		return nil, fmt.Errorf("kitsu: decode response: %w", err)
	}
	entry := &libraryEntry{ID: entries[0].ID, libraryEntryAttributes: attrs}
	for _, m := range doc.index().related(entries[0], "manga") {
		var manga struct {
			ChapterCount *int `json:"chapterCount"`
		}
		if json.Unmarshal(m.Attributes, &manga) == nil && manga.ChapterCount != nil {
			entry.Chapters = *manga.ChapterCount
		}
	}
	return entry, nil
}
