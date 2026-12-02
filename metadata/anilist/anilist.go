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

// statuses are AniList's list statuses.
var statuses = map[metadata.ListStatus]string{
	metadata.ListReading:    "CURRENT",
	metadata.ListCompleted:  "COMPLETED",
	metadata.ListOnHold:     "PAUSED",
	metadata.ListDropped:    "DROPPED",
	metadata.ListPlanToRead: "PLANNING",
	metadata.ListRereading:  "REPEATING",
}

// fuzzyDateInput is the date as a FuzzyDateInput, every part null when clear.
func fuzzyDateInput(d time.Time, clear bool) map[string]any {
	if clear {
		return map[string]any{"year": nil, "month": nil, "day": nil}
	}
	return map[string]any{"year": d.Year(), "month": int(d.Month()), "day": d.Day()}
}

// SetListEntry sets the manga's list entry exactly (see metadata.ListEntrySetter), adding
// it as being read when it isn't in the list. The score is POINT_100 (scoreRaw).
func (p *Anilist) SetListEntry(ctx context.Context, id int, entry metadata.ListEntry) error {
	if id == 0 {
		return errors.New("set list entry: anilist: invalid manga id 0")
	}
	if !p.Authenticated() {
		return fmt.Errorf("set list entry of manga %d: anilist: %w", id, metadata.ErrUnauthorized)
	}
	vars := map[string]any{"id": id}
	if entry.Status != "" {
		status, ok := statuses[entry.Status]
		if !ok {
			return fmt.Errorf("set list entry of manga %d: anilist: unknown status %q", id, entry.Status)
		}
		vars["status"] = status
	} else {
		current, err := sendRequest[listEntryData](ctx, p, apiRequestBody{Query: queryListEntry, Variables: map[string]any{"id": id}})
		if err != nil {
			return fmt.Errorf("set list entry of manga %d: get list entry: %w", id, err)
		}
		if current.Media == nil || current.Media.MediaListEntry == nil {
			vars["status"] = "CURRENT"
		}
	}
	if entry.Progress != nil {
		vars["progress"] = *entry.Progress
	}
	if entry.ClearStartDate || !entry.StartDate.IsZero() {
		vars["startedAt"] = fuzzyDateInput(entry.StartDate, entry.ClearStartDate)
	}
	if entry.ClearFinishDate || !entry.FinishDate.IsZero() {
		vars["completedAt"] = fuzzyDateInput(entry.FinishDate, entry.ClearFinishDate)
	}
	if entry.Score != nil {
		vars["scoreRaw"] = *entry.Score
	}
	if entry.Private != nil {
		vars["private"] = *entry.Private
	}
	if _, err := sendRequest[setProgressData](ctx, p, apiRequestBody{Query: mutationSetListEntry, Variables: vars}); err != nil {
		return fmt.Errorf("set list entry of manga %d: %w", id, err)
	}
	return nil
}

// localDate is the fuzzy date as a local date (missing parts 1), zero without a year.
func localDate(d fuzzyDate) time.Time {
	if d.Year == nil {
		return time.Time{}
	}
	month, day := 1, 1
	if d.Month != nil {
		month = *d.Month
	}
	if d.Day != nil {
		day = *d.Day
	}
	return time.Date(*d.Year, time.Month(month), day, 0, 0, 0, 0, time.Local)
}

// GetListEntry is the manga's list entry (see metadata.ListEntryGetter), the score
// POINT_100.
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
	state := metadata.ListEntryState{
		Progress:   e.Progress,
		Status:     e.Status,
		Score:      int(e.Score),
		Private:    e.Private,
		Chapters:   data.Media.Chapters,
		StartDate:  localDate(e.StartedAt),
		FinishDate: localDate(e.CompletedAt),
	}
	for s, own := range statuses {
		if own == e.Status {
			state.ListStatus = s
		}
	}
	return state, true, nil
}

// RemoveListEntry deletes the manga's list entry (see metadata.ListEntryRemover).
func (p *Anilist) RemoveListEntry(ctx context.Context, id int) error {
	if id == 0 {
		return errors.New("remove list entry: anilist: invalid manga id 0")
	}
	if !p.Authenticated() {
		return fmt.Errorf("remove list entry of manga %d: anilist: %w", id, metadata.ErrUnauthorized)
	}
	data, err := sendRequest[listEntryData](ctx, p, apiRequestBody{Query: queryListEntry, Variables: map[string]any{"id": id}})
	if err != nil {
		return fmt.Errorf("remove list entry of manga %d: get list entry: %w", id, err)
	}
	if data.Media == nil || data.Media.MediaListEntry == nil {
		return nil
	}
	vars := map[string]any{"id": data.Media.MediaListEntry.ID}
	if _, err := sendRequest[deleteListEntryData](ctx, p, apiRequestBody{Query: mutationDeleteListEntry, Variables: vars}); err != nil {
		return fmt.Errorf("remove list entry of manga %d: %w", id, err)
	}
	return nil
}

// User returns the currently authenticated user.
//
// nil User means non-authenticated.
func (p *Anilist) User() metadata.User {
	_, user := p.session.Get()
	return user
}
