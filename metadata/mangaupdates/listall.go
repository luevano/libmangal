package mangaupdates

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/luevano/libmangal/metadata"
)

var _ metadata.ListProgressGetter = (*MangaUpdates)(nil)

// listPage is the perpage asked for, the API documents no maximum (openapi.yaml,
// ListsSearchRequestV1): what it answers with is followed until total_hits.
const listPage = 100

// GetListProgress is the chapters read in the user's lists (see
// metadata.ListProgressGetter). The API has no request for all of them at once: one for
// the lists (GET lists), then one per list per page (POST lists/{id}/search).
func (p *MangaUpdates) GetListProgress(ctx context.Context) (map[int]int, error) {
	if !p.Authenticated() {
		return nil, fmt.Errorf("get manga list: mangaupdates: %w", metadata.ErrUnauthorized)
	}
	var lists []struct {
		ID int `json:"list_id"`
	}
	if err := p.request(ctx, http.MethodGet, "lists", nil, &lists); err != nil {
		return nil, fmt.Errorf("get manga list: %w", err)
	}
	out := map[int]int{}
	for _, list := range lists {
		seen := 0
		for page := 1; ; page++ {
			var res struct {
				TotalHits int `json:"total_hits"`
				Results   []struct {
					Record listSeries `json:"record"`
				} `json:"results"`
			}
			body := map[string]int{"page": page, "perpage": listPage}
			if err := p.request(ctx, http.MethodPost, "lists/"+strconv.Itoa(list.ID)+"/search", body, &res); err != nil {
				return nil, fmt.Errorf("get manga list %d: %w", list.ID, err)
			}
			for _, r := range res.Results {
				out[int(r.Record.Series.ID)] = r.Record.Status.Chapter
			}
			if seen += len(res.Results); seen >= res.TotalHits || len(res.Results) == 0 {
				break
			}
		}
	}
	return out, nil
}
