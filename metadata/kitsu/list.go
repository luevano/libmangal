package kitsu

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/luevano/libmangal/metadata"
)

var _ metadata.ListProgressGetter = (*Kitsu)(nil)

// listPage is library-entries' largest page[limit]: LibraryPaginator refuses more than
// 500 (https://github.com/hummingbird-me/kitsu-server, lib/library_paginator.rb,
// 2026-12-23).
const listPage = 500

// GetListProgress is the user's manga library (see metadata.ListProgressGetter), a
// request per 500 entries.
func (p *Kitsu) GetListProgress(ctx context.Context) (map[int]int, error) {
	token, user := p.session.Get()
	if token == "" || user == nil {
		return nil, fmt.Errorf("get manga list: kitsu: %w", metadata.ErrUnauthorized)
	}
	params := url.Values{}
	params.Set("filter[user_id]", strconv.Itoa(user.IDProvider))
	params.Set("filter[kind]", "manga")
	params.Set("fields[libraryEntries]", "progress,manga")
	// the entry's manga id is only there when the manga is included
	params.Set("include", "manga")
	params.Set("fields[manga]", "slug")
	params.Set("page[limit]", strconv.Itoa(listPage))

	out := map[int]int{}
	for offset := 0; ; offset += listPage {
		params.Set("page[offset]", strconv.Itoa(offset))
		var doc struct {
			document
			Links struct {
				Next string `json:"next"`
			} `json:"links"`
		}
		if err := p.request(ctx, http.MethodGet, "library-entries", params, nil, &doc); err != nil {
			return nil, fmt.Errorf("get manga list: %w", err)
		}
		entries, err := doc.resources()
		if err != nil {
			return nil, fmt.Errorf("get manga list: kitsu: decode response: %w", err)
		}
		for _, e := range entries {
			var attrs libraryEntryAttributes
			if err := json.Unmarshal(e.Attributes, &attrs); err != nil {
				return nil, fmt.Errorf("get manga list: kitsu: decode response: %w", err)
			}
			for _, m := range e.Relationships["manga"].refs() {
				if id, err := strconv.Atoi(m.ID); err == nil {
					out[id] = attrs.Progress
				}
			}
		}
		if doc.Links.Next == "" || len(entries) == 0 {
			return out, nil
		}
	}
}
