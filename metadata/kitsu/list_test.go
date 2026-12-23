package kitsu

import (
	"context"
	"maps"
	"net/http"
	"testing"
)

func TestGetListProgress(t *testing.T) {
	k := newTestKitsu(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/edge/users" {
			_, _ = w.Write([]byte(selfUser))
			return
		}
		q := r.URL.Query()
		if q.Get("filter[kind]") != "manga" || q.Get("filter[user_id]") == "" {
			t.Errorf("query %q", r.URL.RawQuery)
		}
		if q.Get("page[offset]") == "0" {
			_, _ = w.Write([]byte(`{"data":[{"id":"9","type":"libraryEntries","attributes":{"progress":12},"relationships":{"manga":{"data":{"type":"manga","id":"7"}}}}],"links":{"next":"x"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"10","type":"libraryEntries","attributes":{"progress":1},"relationships":{"manga":{"data":{"type":"manga","id":"8"}}}}],"links":{}}`))
	})
	if err := k.Login(context.Background(), "token"); err != nil {
		t.Fatal(err)
	}
	got, err := k.GetListProgress(context.Background())
	if want := map[int]int{7: 12, 8: 1}; err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
}
