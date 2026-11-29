package kitsu

import (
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
	// Status is one of current, planned, completed, on_hold, dropped.
	Status   string
	Progress int
	// StartedAt is empty for none
	StartedAt string
}

type libraryEntryAttributes struct {
	Status    string `json:"status,omitempty"`
	Progress  int    `json:"progress"`
	StartedAt string `json:"startedAt,omitempty"`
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
		// the status is kept
		method, path = http.MethodPatch, "library-entries/"+entry.ID
		body.Data = libraryEntryResource{ID: entry.ID, Type: "libraryEntries", Attributes: libraryEntryAttributes{Progress: chapterNumber}}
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

// SetListEntry sets the progress and start date of the manga's library entry exactly (see
// metadata.ListEntrySetter), adding it as being read when it isn't in the library.
func (p *Kitsu) SetListEntry(ctx context.Context, id int, entry metadata.ListEntry) error {
	if id == 0 {
		return errors.New("set list entry: kitsu: invalid manga id 0")
	}
	token, user := p.session.Get()
	if token == "" || user == nil {
		return fmt.Errorf("set list entry of manga %d: kitsu: %w", id, metadata.ErrUnauthorized)
	}

	current, err := p.libraryEntry(ctx, user, id)
	if err != nil {
		return fmt.Errorf("set list entry of manga %d: get library entry: %w", id, err)
	}
	attrs := map[string]any{}
	if entry.Progress != nil {
		attrs["progress"] = *entry.Progress
	}
	if d := entry.StartDate; !d.IsZero() {
		// noon UTC is the same day in nearly every time zone Kitsu shows it in
		attrs["startedAt"] = time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	}

	var body libraryEntryBody
	method, path := http.MethodPost, "library-entries"
	if current != nil {
		method, path = http.MethodPatch, "library-entries/"+current.ID
		body.Data = libraryEntryResource{ID: current.ID, Type: "libraryEntries", Attributes: attrs}
	} else {
		attrs["status"] = "current"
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
	return nil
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
	state := metadata.ListEntryState{Progress: entry.Progress, Status: entry.Status}
	if entry.StartedAt != "" {
		at, err := time.Parse(time.RFC3339, entry.StartedAt)
		if err != nil {
			return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: kitsu: start date %q: %w", id, entry.StartedAt, err)
		}
		at = at.In(time.Local)
		state.StartDate = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.Local)
	}
	return state, true, nil
}

// libraryEntry is the authenticated user's entry of the manga, nil if not in the library.
func (p *Kitsu) libraryEntry(ctx context.Context, user *User, mangaID int) (*libraryEntry, error) {
	params := url.Values{}
	params.Set("filter[user_id]", strconv.Itoa(user.IDProvider))
	params.Set("filter[manga_id]", strconv.Itoa(mangaID))
	params.Set("fields[libraryEntries]", "status,progress,startedAt")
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
	return &libraryEntry{ID: entries[0].ID, Status: attrs.Status, Progress: attrs.Progress, StartedAt: attrs.StartedAt}, nil
}
