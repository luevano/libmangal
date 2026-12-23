package mangaupdates

import (
	"context"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
)

func TestGetListProgress(t *testing.T) {
	p := newTestMangaUpdates(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/v1/account/login":
			_, _ = io.WriteString(w, `{"status":"success","context":{"session_token":"tok","uid":1}}`)
		case r.URL.Path == "/v1/account/profile":
			_, _ = io.WriteString(w, `{"user_id":1,"username":"me"}`)
		case r.URL.Path == "/v1/lists":
			_, _ = io.WriteString(w, `[{"list_id":0,"type":"read"},{"list_id":101,"type":"read"}]`)
		case r.URL.Path == "/v1/lists/0/search" && strings.Contains(string(body), `"page":1`):
			_, _ = io.WriteString(w, `{"total_hits":2,"per_page":1,"results":[{"record":{"series":{"id":55099564912},"list_id":0,"status":{"chapter":12}}}]}`)
		case r.URL.Path == "/v1/lists/0/search":
			_, _ = io.WriteString(w, `{"total_hits":2,"per_page":1,"results":[{"record":{"series":{"id":2},"list_id":0,"status":{"chapter":4}}}]}`)
		case r.URL.Path == "/v1/lists/101/search":
			_, _ = io.WriteString(w, `{"total_hits":0,"results":[]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	if _, err := p.LoginPassword(context.Background(), "me", "secret"); err != nil {
		t.Fatal(err)
	}
	got, err := p.GetListProgress(context.Background())
	if want := map[int]int{55099564912: 12, 2: 4}; err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
}
