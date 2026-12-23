package anilist

import (
	"context"
	"fmt"

	"github.com/luevano/libmangal/metadata"
)

var _ metadata.ListProgressGetter = (*Anilist)(nil)

// listChunk is MediaListCollection's largest perChunk ("max 500", the schema's own
// description of the argument, https://docs.anilist.co/reference/query, 2026-12-23).
const listChunk = 500

const queryListProgress = `
query ($userId: Int, $chunk: Int, $perChunk: Int) {
	MediaListCollection (userId: $userId, type: MANGA, chunk: $chunk, perChunk: $perChunk) {
		hasNextChunk
		lists {
			entries {
				mediaId
				progress
			}
		}
	}
}
`

type listProgressData struct {
	MediaListCollection struct {
		HasNextChunk bool `json:"hasNextChunk"`
		Lists        []struct {
			Entries []struct {
				MediaID  int `json:"mediaId"`
				Progress int `json:"progress"`
			} `json:"entries"`
		} `json:"lists"`
	} `json:"mediaListCollection"`
}

// GetListProgress is the user's manga list (see metadata.ListProgressGetter), a request
// per 500 entries.
func (p *Anilist) GetListProgress(ctx context.Context) (map[int]int, error) {
	user := p.User()
	if !p.Authenticated() || user == nil {
		return nil, fmt.Errorf("get manga list: anilist: %w", metadata.ErrUnauthorized)
	}
	out := map[int]int{}
	for chunk := 1; ; chunk++ {
		vars := map[string]any{"userId": user.ID(), "chunk": chunk, "perChunk": listChunk}
		data, err := sendRequest[listProgressData](ctx, p, apiRequestBody{Query: queryListProgress, Variables: vars})
		if err != nil {
			return nil, fmt.Errorf("get manga list: %w", err)
		}
		n := 0
		// a manga is in its status list and in the user's own ones
		for _, list := range data.MediaListCollection.Lists {
			for _, e := range list.Entries {
				out[e.MediaID], n = e.Progress, n+1
			}
		}
		if !data.MediaListCollection.HasNextChunk || n == 0 {
			return out, nil
		}
	}
}
