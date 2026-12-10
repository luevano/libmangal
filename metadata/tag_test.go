package metadata

import (
	"slices"
	"testing"
)

func TestTag(t *testing.T) {
	for _, c := range []struct {
		id   ID
		want string
	}{
		{ID{Raw: "30013", Source: IDSourceAnilist, Code: IDCodeAnilist}, "[alid-30013]"},
		{ID{Raw: "2", Source: IDSourceMyAnimeList, Code: IDCodeMyAnimeList}, "[malid-2]"},
		{ID{Raw: "one-piece", Source: IDSourceAnimePlanet, Code: IDCodeAnimePlanet}, "[apid-one-piece]"},
		{ID{Raw: "100310", Source: IDSourceProvider, Code: "mangaplus"}, "[mangaplus-100310]"},
		{ID{Raw: "a96676e5-8ae2-425e-b549-7f15dd34a6d8", Source: IDSourceProvider, Code: "mangadex"}, "[mangadex-a96676e5-8ae2-425e-b549-7f15dd34a6d8]"},
		// a path's id, a code with a dash, a code that reads as a site's: none
		{ID{Raw: "2085/one-piece", Source: IDSourceProvider, Code: "mangapill"}, ""},
		{ID{Raw: "1", Source: IDSourceProvider, Code: "manga-plus"}, ""},
		{ID{Raw: "1", Source: IDSourceProvider, Code: "alid"}, ""},
		{ID{Raw: "1", Source: IDSourceProvider, Code: "al"}, "[alid-1]"},
		{ID{Raw: "1", Source: IDSourceKitsu, Code: "x"}, ""},
		{ID{Source: IDSourceAnilist, Code: IDCodeAnilist}, ""},
	} {
		if got := c.id.Tag(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.id, got, c.want)
		}
	}
}

func TestParseTags(t *testing.T) {
	got := ParseTags("One Piece (1997) [alid-30013] [mangaplus-100310] [mangadex-a9-b8] [apid-one-piece]")
	want := []ID{
		{Raw: "30013", Source: IDSourceAnilist, Code: IDCodeAnilist},
		{Raw: "100310", Source: IDSourceProvider, Code: "mangaplus"},
		{Raw: "a9-b8", Source: IDSourceProvider, Code: "mangadex"},
		{Raw: "one-piece", Source: IDSourceAnimePlanet, Code: IDCodeAnimePlanet},
	}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
	// every id's tag reads back as itself
	for _, id := range want {
		if back := ParseTags(id.Tag()); len(back) != 1 || back[0] != id {
			t.Errorf("%+v: %+v", id, back)
		}
	}
}

// a site code is never a provider's, nor its tag's ("alid") another's
func TestSiteCodesUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range SiteCodes {
		for _, s := range []string{string(c), string(c) + "id"} {
			if seen[s] {
				t.Errorf("%q twice", s)
			}
			seen[s] = true
		}
		if siteSources[c] == 0 {
			t.Errorf("%q: no source", c)
		}
	}
}
