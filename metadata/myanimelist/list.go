package myanimelist

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/luevano/libmangal/metadata"
)

var _ metadata.ListProgressGetter = (*MyAnimeList)(nil)

// listPage is the largest limit of users/{user_name}/mangalist ("The maximum value is
// 1000", https://myanimelist.net/apiconfig/references/api/v2, 2026-12-23).
const listPage = 1000

// GetListProgress is the user's manga list (see metadata.ListProgressGetter), a request
// per 1000 entries.
func (p *MyAnimeList) GetListProgress(ctx context.Context) (map[int]int, error) {
	if !p.Authenticated() {
		return nil, fmt.Errorf("get manga list: mal: %w", metadata.ErrUnauthorized)
	}
	out := map[int]int{}
	// without nsfw the list leaves those mangas out
	params := url.Values{"fields": {"list_status"}, "nsfw": {"true"}, "limit": {strconv.Itoa(listPage)}}
	for offset := 0; ; offset += listPage {
		params.Set("offset", strconv.Itoa(offset))
		var res struct {
			Data []struct {
				Node struct {
					ID int `json:"id"`
				} `json:"node"`
				ListStatus ReadStatus `json:"list_status"`
			} `json:"data"`
			Paging struct {
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := p.request(ctx, http.MethodGet, "users/@me/mangalist", params, p.commonMangaReqHeaders(), nil, &res); err != nil {
			return nil, fmt.Errorf("get manga list: %w", err)
		}
		for _, e := range res.Data {
			out[e.Node.ID] = e.ListStatus.NumChaptersRead
		}
		if res.Paging.Next == "" || len(res.Data) == 0 {
			return out, nil
		}
	}
}
