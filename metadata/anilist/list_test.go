package anilist

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"testing"

	"github.com/luevano/libmangal/metadata"
)

func TestGetListProgress(t *testing.T) {
	a := newTestAnilist(t, func(w http.ResponseWriter, r *http.Request) {
		var body apiRequestBody
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case body.Variables["userId"] == nil:
			_, _ = w.Write([]byte(`{"data":{"Viewer":{"id":5,"name":"me"}}}`))
		case body.Variables["chunk"] == 1.0:
			_, _ = w.Write([]byte(`{"data":{"MediaListCollection":{"hasNextChunk":true,"lists":[{"entries":[{"mediaId":1,"progress":3}]},{"entries":[{"mediaId":1,"progress":3}]}]}}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"MediaListCollection":{"hasNextChunk":false,"lists":[{"entries":[{"mediaId":2,"progress":0}]}]}}}`))
		}
	})
	if _, err := a.GetListProgress(context.Background()); !errors.Is(err, metadata.ErrUnauthorized) {
		t.Fatalf("logged out: %v", err)
	}
	if err := a.Login(context.Background(), "token"); err != nil {
		t.Fatal(err)
	}
	got, err := a.GetListProgress(context.Background())
	if want := map[int]int{1: 3, 2: 0}; err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
}
