package myanimelist

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/internal/session"
)

// Reference docs:
// https://myanimelist.net/apiconfig/references/api/v2

const apiURL = "https://api.myanimelist.net/v2"

var info = metadata.ProviderInfo{
	ID:      "myanimelist",
	Code:    metadata.IDCodeMyAnimeList,
	Source:  metadata.IDSourceMyAnimeList,
	Name:    "MyAnimeList",
	Version: "0.1.0",
	Website: "https://myanimelist.net/",
}

var _ metadata.Provider = (*MyAnimeList)(nil)

// MyAnimeList is a metadata.Provider implementation for MyAnimeList.
type MyAnimeList struct {
	session session.Session[metadata.User]

	options Options
	logger  *logger.Logger
	// apiURL is only changed in tests
	apiURL string
}

// NewMAL constructs new MyAnimeList client.
func NewMAL(options Options) (*MyAnimeList, error) {
	if options.ClientID == "" {
		return nil, errors.New("mal: invalid options: empty ClientID")
	}
	if options.HTTPClient == nil {
		return nil, errors.New("mal: invalid options: nil HTTPClient")
	}

	// ensure the used logger is not nil
	l := options.Logger
	if l == nil {
		l = logger.NewLogger()
	}
	mal := &MyAnimeList{
		options: options,
		logger:  l,
		apiURL:  apiURL,
	}

	return mal, nil
}

func (p *MyAnimeList) String() string {
	return info.Name
}

// Info information about Provider.
func (p *MyAnimeList) Info() metadata.ProviderInfo {
	return info
}

// SetLogger sets logger to use for this provider.
func (p *MyAnimeList) SetLogger(_logger *logger.Logger) {
	p.logger = _logger
}

// Logger returns the set logger.
//
// Always returns a non-nil logger.
func (p *MyAnimeList) Logger() *logger.Logger {
	return p.logger
}

// SearchByID for metadata with the given id.
// Implementation should only handle the request and marshaling.
func (p *MyAnimeList) SearchByID(ctx context.Context, id int) (metadata.Metadata, bool, error) {
	params := p.commonMangaReqParams()
	params.Set("manga_id", strconv.Itoa(id))

	var manga *Manga
	err := p.request(ctx, http.MethodGet, "manga/"+strconv.Itoa(id), params, p.commonMangaReqHeaders(), nil, &manga)
	if errors.Is(err, metadata.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get manga %d: %w", id, err)
	}

	if manga == nil {
		return nil, false, nil
	}

	return manga, true, nil
}

// Search for metadata with the given query.
//
// Implementation should only handle the request and marshaling.
func (p *MyAnimeList) Search(ctx context.Context, query string) ([]metadata.Metadata, error) {
	params := p.commonMangaReqParams()
	params.Set("q", capQuery(query))
	params.Set("offset", "0")
	params.Set("limit", "30")

	var res mangasResponse
	err := p.request(ctx, http.MethodGet, "manga", params, p.commonMangaReqHeaders(), nil, &res)
	if err != nil {
		return nil, fmt.Errorf("search %q: %w", query, err)
	}

	var mangas []metadata.Metadata
	for _, node := range res.Data {
		// novels share the manga search
		if node.Node == nil || node.Node.MediaType == "novel" || node.Node.MediaType == "light_novel" {
			continue
		}
		mangas = append(mangas, node.Node)
	}
	p.logger.Log("found %d manga(s) on MyAnimeList", len(mangas))
	return mangas, nil
}

// SetMangaProgress sets the reading progress for a given manga metadata id.
func (p *MyAnimeList) SetMangaProgress(ctx context.Context, id, chapterNumber int) error {
	if id == 0 {
		return errors.New("set progress: mal: invalid manga id 0")
	}
	if !p.Authenticated() {
		return fmt.Errorf("set progress of manga %d: mal: %w", id, metadata.ErrUnauthorized)
	}

	var manga struct {
		ListStatus *ReadStatus `json:"my_list_status"`
	}
	fields := url.Values{"fields": {"my_list_status"}}
	if err := p.request(ctx, http.MethodGet, "manga/"+strconv.Itoa(id), fields, p.commonMangaReqHeaders(), nil, &manga); err != nil {
		return fmt.Errorf("set progress of manga %d: get list status: %w", id, err)
	}

	params := url.Values{}
	params.Set("num_chapters_read", strconv.Itoa(chapterNumber))
	if current := manga.ListStatus; current != nil {
		// reading an older chapter (or rereading) shouldn't lower the progress
		if current.NumChaptersRead >= chapterNumber {
			p.logger.Log("progress of manga %d is already %d (%s), not setting %d", id, current.NumChaptersRead, current.Status, chapterNumber)
			return nil
		}
	} else {
		// not in the list yet, the status is kept otherwise
		params.Set("status", "reading")
	}

	path := fmt.Sprintf("manga/%d/my_list_status", id)

	headers := http.Header{}
	headers.Set("Content-Type", "application/x-www-form-urlencoded")

	body := strings.NewReader(params.Encode())

	// currently the read status is not used/needed
	var readStatus *ReadStatus
	err := p.request(ctx, http.MethodPatch, path, url.Values{}, headers, body, &readStatus)
	if err != nil {
		return fmt.Errorf("set progress of manga %d: %w", id, err)
	}

	return nil
}

// listFields are the manga's fields a list entry needs.
const listFields = "my_list_status{status,score,num_chapters_read,is_rereading,start_date,finish_date},num_chapters"

// listStatus is the user's list status of the manga (nil when not in the list) and its
// number of chapters (0 unknown).
func (p *MyAnimeList) listStatus(ctx context.Context, id int) (*ReadStatus, int, error) {
	var manga struct {
		ListStatus  *ReadStatus `json:"my_list_status"`
		NumChapters int         `json:"num_chapters"`
	}
	fields := url.Values{"fields": {listFields}}
	if err := p.request(ctx, http.MethodGet, "manga/"+strconv.Itoa(id), fields, p.commonMangaReqHeaders(), nil, &manga); err != nil {
		return nil, 0, err
	}
	return manga.ListStatus, manga.NumChapters, nil
}

// statuses are MyAnimeList's list statuses (rereading is reading with is_rereading).
var statuses = map[metadata.ListStatus]string{
	metadata.ListReading:    "reading",
	metadata.ListCompleted:  "completed",
	metadata.ListOnHold:     "on_hold",
	metadata.ListDropped:    "dropped",
	metadata.ListPlanToRead: "plan_to_read",
	metadata.ListRereading:  "reading",
}

// SetListEntry sets the manga's list status exactly (see metadata.ListEntrySetter), adding
// it as being read when it isn't in the list. The score is 0-10; MyAnimeList has no
// private entries.
func (p *MyAnimeList) SetListEntry(ctx context.Context, id int, entry metadata.ListEntry) error {
	if id == 0 {
		return errors.New("set list entry: mal: invalid manga id 0")
	}
	if !p.Authenticated() {
		return fmt.Errorf("set list entry of manga %d: mal: %w", id, metadata.ErrUnauthorized)
	}

	params := url.Values{}
	if entry.Status != "" {
		status, ok := statuses[entry.Status]
		if !ok {
			return fmt.Errorf("set list entry of manga %d: mal: unknown status %q", id, entry.Status)
		}
		params.Set("status", status)
		params.Set("is_rereading", strconv.FormatBool(entry.Status == metadata.ListRereading))
	} else {
		current, _, err := p.listStatus(ctx, id)
		if err != nil {
			return fmt.Errorf("set list entry of manga %d: get list status: %w", id, err)
		}
		if current == nil {
			params.Set("status", "reading")
		}
	}
	if entry.Progress != nil {
		params.Set("num_chapters_read", strconv.Itoa(*entry.Progress))
	}
	if entry.Score != nil {
		params.Set("score", strconv.Itoa(*entry.Score))
	}
	// an empty date clears it
	if entry.ClearStartDate {
		params.Set("start_date", "")
	} else if !entry.StartDate.IsZero() {
		params.Set("start_date", entry.StartDate.Format(time.DateOnly))
	}
	if entry.ClearFinishDate {
		params.Set("finish_date", "")
	} else if !entry.FinishDate.IsZero() {
		params.Set("finish_date", entry.FinishDate.Format(time.DateOnly))
	}

	headers := http.Header{}
	headers.Set("Content-Type", "application/x-www-form-urlencoded")
	var readStatus *ReadStatus
	err := p.request(ctx, http.MethodPatch, fmt.Sprintf("manga/%d/my_list_status", id), url.Values{}, headers, strings.NewReader(params.Encode()), &readStatus)
	if err != nil {
		return fmt.Errorf("set list entry of manga %d: %w", id, err)
	}
	return nil
}

// parseDate is MyAnimeList's date (maybe partial) as a local date, zero for "".
func parseDate(date string) (time.Time, error) {
	if date == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{time.DateOnly, "2006-01", "2006"} {
		if d, err := time.ParseInLocation(layout, date, time.Local); err == nil {
			return d, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q isn't a date", date)
}

// GetListEntry is the manga's list status (see metadata.ListEntryGetter).
func (p *MyAnimeList) GetListEntry(ctx context.Context, id int) (metadata.ListEntryState, bool, error) {
	if id == 0 {
		return metadata.ListEntryState{}, false, errors.New("get list entry: mal: invalid manga id 0")
	}
	if !p.Authenticated() {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: mal: %w", id, metadata.ErrUnauthorized)
	}
	s, chapters, err := p.listStatus(ctx, id)
	if err != nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: %w", id, err)
	}
	if s == nil {
		return metadata.ListEntryState{}, false, nil
	}
	state := metadata.ListEntryState{Progress: s.NumChaptersRead, Status: s.Status, Score: s.Score, Chapters: chapters}
	for status, own := range statuses {
		if own == s.Status && status != metadata.ListRereading {
			state.ListStatus = status
		}
	}
	if s.IsRereading {
		state.ListStatus = metadata.ListRereading
	}
	if state.StartDate, err = parseDate(s.StartDate); err != nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: mal: start date %w", id, err)
	}
	if state.FinishDate, err = parseDate(s.FinishDate); err != nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("get list entry of manga %d: mal: finish date %w", id, err)
	}
	return state, true, nil
}

// RemoveListEntry deletes the manga's list status (see metadata.ListEntryRemover).
func (p *MyAnimeList) RemoveListEntry(ctx context.Context, id int) error {
	if id == 0 {
		return errors.New("remove list entry: mal: invalid manga id 0")
	}
	if !p.Authenticated() {
		return fmt.Errorf("remove list entry of manga %d: mal: %w", id, metadata.ErrUnauthorized)
	}
	err := p.request(ctx, http.MethodDelete, fmt.Sprintf("manga/%d/my_list_status", id), url.Values{}, http.Header{}, nil, nil)
	// 404: it isn't in the list
	if err != nil && !errors.Is(err, metadata.ErrNotFound) {
		return fmt.Errorf("remove list entry of manga %d: %w", id, err)
	}
	return nil
}

// User returns the currently authenticated user.
//
// nil User means non-authenticated.
func (p *MyAnimeList) User() metadata.User {
	_, user := p.session.Get()
	return user
}

// maxQueryRunes: longer titles (e.g. light novel style ones) are cut, the API is known to
// refuse long queries (the limit isn't documented, 64 is what other clients use).
const maxQueryRunes = 64

func capQuery(query string) string {
	if r := []rune(query); len(r) > maxQueryRunes {
		return strings.TrimSpace(string(r[:maxQueryRunes]))
	}
	return query
}
