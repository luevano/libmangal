package mangaupdates

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal/metadata"
)

// The answers are written from the API's documented schemas (openapi.yaml), not recorded.
func TestTracking(t *testing.T) {
	const id = "55099564912"
	entries := map[string]string{}
	var writes []string
	throttled, dead, dropsChapter := false, false, false
	p := newTestMangaUpdates(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		reply := func(status int, s string) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, s)
		}
		if r.URL.Path == "/v1/account/login" && r.Method == http.MethodPut {
			if !strings.Contains(string(body), `"password":"secret"`) {
				reply(401, `{"status":"exception","reason":"Invalid credentials"}`)
				return
			}
			reply(200, `{"status":"success","reason":"","context":{"session_token":"tok","uid":123456789012}}`)
			return
		}
		// what the site answers a session it no longer knows
		if dead && r.Method == http.MethodGet && r.URL.Path != "/v1/account/profile" {
			reply(200, `{}`)
			return
		}
		if dead || r.Header.Get("Authorization") != "Bearer tok" {
			reply(401, `{"status":"exception","reason":"User required"}`)
			return
		}
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/v1/")+" "+string(body))
		}
		switch path := strings.TrimPrefix(r.URL.Path, "/v1/"); {
		case path == "account/profile":
			reply(200, `{"user_id":123456789012,"username":"me","url":"https://www.mangaupdates.com/member/x"}`)
		case path == "lists/series/"+id:
			if e, ok := entries[id]; ok {
				reply(200, e)
			} else {
				reply(404, `{}`)
			}
		case path == "series/"+id+"/rating" && r.Method == http.MethodGet:
			reply(200, `{"rating":7.5}`)
		case path == "series/"+id+"/rating":
			reply(200, `{}`)
		case path == "lists/series/delete":
			delete(entries, id)
			reply(200, `{}`)
		case path == "lists/series" || path == "lists/series/update":
			if throttled {
				throttled = false
				reply(412, `{"status":"exception","reason":"Five second update delay"}`)
				writes = writes[:len(writes)-1]
				return
			}
			var list []json.RawMessage
			if err := json.Unmarshal(body, &list); err != nil || len(list) != 1 {
				reply(400, `{}`)
				return
			}
			entries[id] = string(list[0])
			if dropsChapter && path == "lists/series" {
				entries[id] = `{"series":{"id":55099564912},"list_id":0,"status":{"volume":0,"chapter":0}}`
			}
			reply(200, `{}`)
		default:
			reply(404, `{}`)
		}
	})
	p.writeDelay = time.Millisecond
	ctx := context.Background()
	const series = 55099564912
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	wrote := func(want ...string) {
		t.Helper()
		if !slices.Equal(writes, want) {
			t.Errorf("writes %q, want %q", writes, want)
		}
		writes = nil
	}

	if _, err := p.LoginPassword(ctx, "me", "wrong"); !errors.Is(err, metadata.ErrUnauthorized) {
		t.Fatalf("wrong password: %v", err)
	}
	token, err := p.LoginPassword(ctx, "me", "secret")
	check(err)
	if token.SessionToken != "tok" || p.User().Name() != "me" {
		t.Fatalf("token %+v, user %v", token, p.User())
	}
	writes = nil

	if _, found, err := p.GetListEntry(ctx, series); err != nil || found {
		t.Fatalf("not listed: found %v, %v", found, err)
	}

	// added, then moved to another standard list, the chapter kept
	throttled = true
	chapter, score := 12, 80
	check(p.SetListEntry(ctx, series, metadata.ListEntry{Progress: &chapter}))
	wrote(`POST lists/series [{"series":{"id":55099564912},"list_id":0,"status":{"volume":0,"chapter":12}}]`)
	check(p.SetListEntry(ctx, series, metadata.ListEntry{Status: metadata.ListOnHold, Score: &score}))
	wrote(`POST lists/series/update [{"series":{"id":55099564912},"list_id":4,"status":{"volume":0,"chapter":12}}]`,
		`PUT series/55099564912/rating {"rating":8}`)
	state, found, err := p.GetListEntry(ctx, series)
	check(err)
	if !found || state.Progress != 12 || state.ListStatus != metadata.ListOnHold || state.Score != 75 {
		t.Errorf("entry %+v", state)
	}

	// a list of the user's own keeps the entry, only the chapter moves; lower isn't sent
	entries[id] = `{"series":{"id":55099564912},"list_id":101,"list_type":"read","status":{"volume":2,"chapter":12},"priority":3}`
	chapter = 13
	check(p.SetListEntry(ctx, series, metadata.ListEntry{Progress: &chapter, Status: metadata.ListCompleted}))
	wrote(`POST lists/series/update [{"series":{"id":55099564912},"list_id":101,"status":{"volume":2,"chapter":13},"priority":3}]`)
	check(p.SetMangaProgress(ctx, series, 5))
	wrote()

	// rereading leaves a completed series where it is
	entries[id] = `{"series":{"id":55099564912},"list_id":2,"status":{"chapter":13}}`
	check(p.SetListEntry(ctx, series, metadata.ListEntry{Status: metadata.ListRereading}))
	wrote()

	check(p.RemoveListEntry(ctx, series))
	wrote(`POST lists/series/delete [55099564912]`)
	check(p.RemoveListEntry(ctx, series))
	wrote()

	// added without its chapter: sent again
	dropsChapter, chapter = true, 7
	check(p.SetListEntry(ctx, series, metadata.ListEntry{Progress: &chapter}))
	wrote(`POST lists/series [{"series":{"id":55099564912},"list_id":0,"status":{"volume":0,"chapter":7}}]`,
		`POST lists/series/update [{"series":{"id":55099564912},"list_id":0,"status":{"volume":0,"chapter":7}}]`)

	// a dead session isn't "not listed"
	dead = true
	if _, _, err := p.GetListEntry(ctx, series); !errors.Is(err, metadata.ErrUnauthorized) {
		t.Errorf("dead session, get: %v", err)
	}
	if err := p.RemoveListEntry(ctx, series); !errors.Is(err, metadata.ErrUnauthorized) {
		t.Errorf("dead session, remove: %v", err)
	}
	dead = false

	// an expired session
	err = p.Login(ctx, "old")
	if !errors.Is(err, metadata.ErrUnauthorized) || errors.Is(err, metadata.ErrRejected) || p.Authenticated() {
		t.Errorf("expired: %v, authenticated %v", err, p.Authenticated())
	}
}
