package myanimelist

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"testing"

	"github.com/luevano/libmangal/metadata"
)

func TestGetListProgress(t *testing.T) {
	m := newTestMAL(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/users/@me/mangalist" || r.URL.Query().Get("nsfw") != "true" {
			t.Errorf("request %s", r.URL)
		}
		if r.URL.Query().Get("offset") == "0" {
			_, _ = w.Write([]byte(`{"data":[{"node":{"id":2,"title":"Berserk"},"list_status":{"status":"reading","num_chapters_read":30}}],"paging":{"next":"https://api.myanimelist.net/v2/users/@me/mangalist?offset=1000"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"node":{"id":3},"list_status":{"num_chapters_read":0}}],"paging":{}}`))
	})
	if _, err := m.GetListProgress(context.Background()); !errors.Is(err, metadata.ErrUnauthorized) {
		t.Fatalf("logged out: %v", err)
	}
	_ = m.session.Login("token", func() (metadata.User, error) { return nil, nil })
	got, err := m.GetListProgress(context.Background())
	if want := map[int]int{2: 30, 3: 0}; err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
}
