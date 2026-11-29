package anilist

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/internal/session"
)

// Reference docs:
// https://anilist.github.io/ApiV2-GraphQL-Docs/

const apiURL = "https://graphql.anilist.co"

var info = metadata.ProviderInfo{
	ID:      "anilist",
	Code:    metadata.IDCodeAnilist,
	Source:  metadata.IDSourceAnilist,
	Name:    "Anilist",
	Version: "0.1.0",
	Website: "https://anilist.co/",
}

var _ metadata.Provider = (*Anilist)(nil)

// Anilist is the Anilist client.
type Anilist struct {
	session session.Session[metadata.User]

	options Options
	logger  *logger.Logger
	// apiURL is only changed in tests
	apiURL string
}

// NewAnilist constructs new Anilist client.
func NewAnilist(options Options) (*Anilist, error) {
	if options.HTTPClient == nil {
		return nil, errors.New("anilist: invalid options: nil HTTPClient")
	}
	// ensure the used logger is not nil
	l := options.Logger
	if l == nil {
		l = logger.NewLogger()
	}
	anilist := &Anilist{
		options: options,
		logger:  l,
		apiURL:  apiURL,
	}

	return anilist, nil
}

func (p *Anilist) String() string {
	return info.Name
}

// Info information about Provider.
func (p *Anilist) Info() metadata.ProviderInfo {
	return info
}

// SetLogger sets logger to use for this provider.
func (p *Anilist) SetLogger(_logger *logger.Logger) {
	p.logger = _logger
}

// Logger returns the set logger.
//
// Always returns a non-nil logger.
func (p *Anilist) Logger() *logger.Logger {
	return p.logger
}

// SearchByID for metadata with the given id.
//
// Implementation should only handle the request and marshaling.
func (p *Anilist) SearchByID(ctx context.Context, id int) (metadata.Metadata, bool, error) {
	body := apiRequestBody{
		Query: querySearchByID,
		Variables: map[string]any{
			"id": id,
		},
	}
	data, err := sendRequest[byIDData](ctx, p, body)
	if errors.Is(err, metadata.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get manga %d: %w", id, err)
	}

	manga := data.Media
	if manga == nil {
		return nil, false, nil
	}
	manga.TagRankMin = p.options.TagRankMin

	return manga, true, nil
}

// Search for metadata with the given query.
//
// Implementation should only handle the request and marshaling.
func (p *Anilist) Search(ctx context.Context, query string) ([]metadata.Metadata, error) {
	body := apiRequestBody{
		Query: querySearchByName,
		Variables: map[string]any{
			"query": query,
		},
	}
	data, err := sendRequest[mangasData](ctx, p, body)
	if err != nil {
		return nil, fmt.Errorf("search %q: %w", query, err)
	}

	mangas := data.Page.Media.GetAsMetas(p.options.TagRankMin)
	p.logger.Log("found %d manga(s) on Anilist", len(mangas))
	return mangas, nil
}

// SetMangaProgress sets the reading progress for a given manga metadata id.
func (p *Anilist) SetMangaProgress(ctx context.Context, id, chapterNumber int) error {
	if id == 0 {
		return errors.New("set progress: anilist: invalid manga id 0")
	}
	if !p.Authenticated() {
		return fmt.Errorf("set progress of manga %d: anilist: %w", id, metadata.ErrUnauthorized)
	}

	vars := map[string]any{"id": id, "progress": chapterNumber}
	entry, err := sendRequest[listEntryData](ctx, p, apiRequestBody{Query: queryListEntry, Variables: vars})
	if err != nil {
		return fmt.Errorf("set progress of manga %d: get list entry: %w", id, err)
	}

	mutation := mutationAddProgress
	if entry.Media != nil && entry.Media.MediaListEntry != nil {
		current := entry.Media.MediaListEntry
		// reading an older chapter (or rereading) shouldn't lower the progress
		if current.Progress >= chapterNumber {
			p.logger.Log("progress of manga %d is already %d (%s), not setting %d", id, current.Progress, current.Status, chapterNumber)
			return nil
		}
		mutation = mutationSaveProgress
	}

	if _, err := sendRequest[setProgressData](ctx, p, apiRequestBody{Query: mutation, Variables: vars}); err != nil {
		return fmt.Errorf("set progress of manga %d: %w", id, err)
	}
	return nil
}

// SetListEntry sets the progress and start date of the manga's list entry exactly (see
// metadata.ListEntrySetter), adding it as being read when it isn't in the list.
func (p *Anilist) SetListEntry(ctx context.Context, id int, entry metadata.ListEntry) error {
	if id == 0 {
		return errors.New("set list entry: anilist: invalid manga id 0")
	}
	if !p.Authenticated() {
		return fmt.Errorf("set list entry of manga %d: anilist: %w", id, metadata.ErrUnauthorized)
	}

	current, err := sendRequest[listEntryData](ctx, p, apiRequestBody{Query: queryListEntry, Variables: map[string]any{"id": id}})
	if err != nil {
		return fmt.Errorf("set list entry of manga %d: get list entry: %w", id, err)
	}
	vars := map[string]any{"id": id}
	if current.Media == nil || current.Media.MediaListEntry == nil {
		vars["status"] = "CURRENT"
	}
	if entry.Progress != nil {
		vars["progress"] = *entry.Progress
	}
	if d := entry.StartDate; !d.IsZero() {
		vars["startedAt"] = map[string]int{"year": d.Year(), "month": int(d.Month()), "day": d.Day()}
	}
	if _, err := sendRequest[setProgressData](ctx, p, apiRequestBody{Query: mutationSetListEntry, Variables: vars}); err != nil {
		return fmt.Errorf("set list entry of manga %d: %w", id, err)
	}
	return nil
}

// GetListEntry is the manga's list entry (see metadata.ListEntryGetter).
func (p *Anilist) GetListEntry(ctx context.Context, id int) (metadata.ListEntryState, bool, error) {
	if id == 0 {
		return metadata.ListEntryState{}, false, errors.New("get list entry: anilist: invalid manga id 0")
	}
	if !p.Authenticated() {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: anilist: %w", id, metadata.ErrUnauthorized)
	}
	data, err := sendRequest[listEntryData](ctx, p, apiRequestBody{Query: queryListEntry, Variables: map[string]any{"id": id}})
	if err != nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: %w", id, err)
	}
	if data.Media == nil || data.Media.MediaListEntry == nil {
		return metadata.ListEntryState{}, false, nil
	}
	e := data.Media.MediaListEntry
	state := metadata.ListEntryState{Progress: e.Progress, Status: e.Status}
	if d := e.StartedAt; d.Year != nil {
		month, day := 1, 1
		if d.Month != nil {
			month = *d.Month
		}
		if d.Day != nil {
			day = *d.Day
		}
		state.StartDate = time.Date(*d.Year, time.Month(month), day, 0, 0, 0, 0, time.Local)
	}
	return state, true, nil
}

// User returns the currently authenticated user.
//
// nil User means non-authenticated.
func (p *Anilist) User() metadata.User {
	_, user := p.session.Get()
	return user
}
