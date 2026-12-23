package mangaupdates

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/luevano/libmangal/metadata"
)

var (
	_ metadata.ListEntryGetter  = (*MangaUpdates)(nil)
	_ metadata.ListEntrySetter  = (*MangaUpdates)(nil)
	_ metadata.ListEntryRemover = (*MangaUpdates)(nil)
)

// The standard lists, any other list id is one the user made.
const (
	readList = iota
	wishList
	completeList
	unfinishedList
	holdList
)

// listStatuses are the list types (ListsModelV1.type) as statuses, in the standard
// lists' id order.
var listStatuses = []struct {
	kind   string
	status metadata.ListStatus
}{
	readList:       {"read", metadata.ListReading},
	wishList:       {"wish", metadata.ListPlanToRead},
	completeList:   {"complete", metadata.ListCompleted},
	unfinishedList: {"unfinished", metadata.ListDropped},
	holdList:       {"hold", metadata.ListOnHold},
}

// writeDelay is the wait after a 412, what the list writes answer within five seconds of
// the last one (openapi.yaml, "Five second update delay").
const writeDelay = 5 * time.Second

type listPosition struct {
	Volume  int `json:"volume"`
	Chapter int `json:"chapter"`
}

type listSeries struct {
	Series struct {
		ID int64 `json:"id"`
	} `json:"series"`
	ListID   int          `json:"list_id"`
	ListType string       `json:"list_type,omitempty"`
	Status   listPosition `json:"status"`
	Priority int          `json:"priority,omitempty"`
}

func (e listSeries) custom() bool { return e.ListID < readList || e.ListID > holdList }

// listItem is the series' entry in the user's lists, found false when it's in none.
func (p *MangaUpdates) listItem(ctx context.Context, id int) (listSeries, bool, error) {
	if !p.Authenticated() {
		return listSeries{}, false, fmt.Errorf("mangaupdates: %w", metadata.ErrUnauthorized)
	}
	var item listSeries
	err := p.request(ctx, http.MethodGet, "lists/series/"+strconv.Itoa(id), nil, &item)
	if errors.Is(err, metadata.ErrNotFound) {
		return listSeries{}, false, nil
	}
	if err != nil {
		return listSeries{}, false, err
	}
	if item.Series.ID != 0 {
		return item, true, nil
	}
	// an empty object is no entry, but a dead session gets it too: the profile tells
	if err := p.request(ctx, http.MethodGet, "account/profile", nil, nil); err != nil {
		return listSeries{}, false, err
	}
	return listSeries{}, false, nil
}

// GetListEntry is the series' entry in the user's lists (see metadata.ListEntryGetter).
// There are no start or finish dates, the score is the user's rating times ten. In a list
// the user made, the status is that list's type.
func (p *MangaUpdates) GetListEntry(ctx context.Context, id int) (metadata.ListEntryState, bool, error) {
	fail := func(err error) (metadata.ListEntryState, bool, error) {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: %w", id, err)
	}
	item, found, err := p.listItem(ctx, id)
	if err != nil {
		return fail(err)
	}
	if !found {
		return metadata.ListEntryState{}, false, nil
	}
	state := metadata.ListEntryState{Progress: item.Status.Chapter, Status: item.ListType}
	if !item.custom() {
		state.Status, state.ListStatus = listStatuses[item.ListID].kind, listStatuses[item.ListID].status
	} else {
		for _, s := range listStatuses {
			if s.kind == item.ListType {
				state.ListStatus = s.status
			}
		}
	}

	var rating struct {
		Rating float64 `json:"rating"`
	}
	err = p.request(ctx, http.MethodGet, "series/"+strconv.Itoa(id)+"/rating", nil, &rating)
	if err != nil && !errors.Is(err, metadata.ErrNotFound) {
		return fail(err)
	}
	state.Score = int(math.Round(rating.Rating * 10))
	return state, true, nil
}

// SetListEntry sets the series' list entry (see metadata.ListEntrySetter), adding it to
// the reading list when it's in none. Start and finish dates and private are ignored,
// there are none. An entry in a list the user made stays there, whatever the status.
// Rereading has no list: a completed series stays completed, else it's being read. The
// score (10-100, ten times the rating) is the user's rating of the series.
func (p *MangaUpdates) SetListEntry(ctx context.Context, id int, entry metadata.ListEntry) error {
	fail := func(err error) error {
		return fmt.Errorf("set list entry of manga %d: %w", id, err)
	}
	if id == 0 {
		return fail(errors.New("mangaupdates: invalid manga id 0"))
	}
	if entry.Score != nil && *entry.Score != 0 && (*entry.Score < 10 || *entry.Score > 100) {
		return fail(fmt.Errorf("mangaupdates: score %d isn't 10-100", *entry.Score))
	}
	list := -1
	if entry.Status != "" && entry.Status != metadata.ListRereading {
		for i, s := range listStatuses {
			if s.status == entry.Status {
				list = i
			}
		}
		if list < 0 {
			return fail(fmt.Errorf("mangaupdates: no status %q", entry.Status))
		}
	}

	current, found, err := p.listItem(ctx, id)
	if err != nil {
		return fail(err)
	}
	next := current
	next.Series.ID, next.ListType = int64(id), ""
	switch {
	case found && current.custom():
		if entry.Status != "" {
			p.logger.Log("manga %d is in your own list %d, it stays there (not set to %s)", id, current.ListID, entry.Status)
		}
	case list >= 0:
		next.ListID = list
	case entry.Status == metadata.ListRereading && !(found && current.ListID == completeList):
		next.ListID = readList
	}
	if entry.Progress != nil {
		next.Status.Chapter = *entry.Progress
	}
	if !found {
		if err := p.write(ctx, "lists/series", []listSeries{next}); err != nil {
			return fail(err)
		}
		// the docs don't say an added series keeps the chapter sent with it
		added, found, err := p.listItem(ctx, id)
		if err != nil {
			return fail(err)
		}
		if found && added.Status.Chapter != next.Status.Chapter {
			if err := p.write(ctx, "lists/series/update", []listSeries{next}); err != nil {
				return fail(err)
			}
		}
	} else if next.ListID != current.ListID || next.Status != current.Status {
		if err := p.write(ctx, "lists/series/update", []listSeries{next}); err != nil {
			return fail(err)
		}
	}

	if entry.Score == nil {
		return nil
	}
	path := "series/" + strconv.Itoa(id) + "/rating"
	if *entry.Score == 0 {
		err = p.request(ctx, http.MethodDelete, path, nil, nil)
		if errors.Is(err, metadata.ErrNotFound) {
			err = nil
		}
	} else {
		err = p.request(ctx, http.MethodPut, path, map[string]float64{"rating": float64(*entry.Score) / 10}, nil)
	}
	if err != nil {
		return fail(fmt.Errorf("rate it: %w", err))
	}
	return nil
}

// RemoveListEntry removes the series from the user's list (see metadata.ListEntryRemover),
// their rating of it stays.
func (p *MangaUpdates) RemoveListEntry(ctx context.Context, id int) error {
	_, found, err := p.listItem(ctx, id)
	if err == nil && found {
		err = p.write(ctx, "lists/series/delete", []int{id})
	}
	if err != nil {
		return fmt.Errorf("remove list entry of manga %d: %w", id, err)
	}
	return nil
}

// write posts a list change, waiting out the delay between them.
func (p *MangaUpdates) write(ctx context.Context, path string, body any) error {
	for attempt := 0; ; attempt++ {
		err := p.request(ctx, http.MethodPost, path, body, nil)
		var httpErr *HTTPError
		if attempt == 2 || !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusPreconditionFailed {
			return err
		}
		select {
		case <-time.After(p.writeDelay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// SetMangaProgress sets the chapters read of the series, never lower, adding it to the
// reading list when it's in none.
func (p *MangaUpdates) SetMangaProgress(ctx context.Context, id, chapterNumber int) error {
	current, found, err := p.listItem(ctx, id)
	if err != nil {
		return fmt.Errorf("set progress of manga %d: %w", id, err)
	}
	if found && current.Status.Chapter >= chapterNumber {
		p.logger.Log("progress of manga %d is already %d, not setting %d", id, current.Status.Chapter, chapterNumber)
		return nil
	}
	if err := p.SetListEntry(ctx, id, metadata.ListEntry{Progress: &chapterNumber}); err != nil {
		return fmt.Errorf("set progress of manga %d: %w", id, err)
	}
	return nil
}
