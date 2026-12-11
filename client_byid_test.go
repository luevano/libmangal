package libmangal

import (
	"context"
	"errors"
	"testing"

	"github.com/luevano/libmangal/mangadata"
)

type byIDProvider struct {
	*fakeProvider
	mangas map[string]*fakeManga
	err    error
}

func (p byIDProvider) MangaByID(_ context.Context, id string) (mangadata.Manga, bool, error) {
	if p.err != nil {
		return nil, false, p.err
	}
	m, ok := p.mangas[id]
	if !ok {
		return nil, false, nil
	}
	return m, true, nil
}

func TestMangaByID(t *testing.T) {
	want := &fakeManga{info: mangadata.MangaInfo{ID: "42", Title: "Answer"}}
	provider := byIDProvider{fakeProvider: &fakeProvider{}, mangas: map[string]*fakeManga{"42": want}}
	c, err := NewClientContext(context.Background(), fakeLoader{provider}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}

	got, found, err := c.MangaByID("42")
	if err != nil || !found || got != want {
		t.Fatalf("MangaByID(42) = %v, %v, %v; want %v, true, nil", got, found, err, want)
	}

	got, found, err = c.MangaByID("missing")
	if err != nil || found || got != nil {
		t.Fatalf("MangaByID(missing) = %v, %v, %v; want nil, false, nil", got, found, err)
	}
}

func TestMangaByIDError(t *testing.T) {
	errSite := errors.New("site down")
	provider := byIDProvider{fakeProvider: &fakeProvider{}, err: errSite}
	c, err := NewClientContext(context.Background(), fakeLoader{provider}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := c.MangaByID("42"); !errors.Is(err, errSite) || found {
		t.Fatalf("MangaByID = %v, %v; want %v", found, err, errSite)
	}
}

func TestMangaByIDUnsupported(t *testing.T) {
	c, err := NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := c.MangaByID("42"); !errors.Is(err, ErrMangaByIDUnsupported) || found {
		t.Fatalf("MangaByID = %v, %v; want ErrMangaByIDUnsupported", found, err)
	}
}

type chapterMangaProvider struct {
	*fakeProvider
	ids map[string]string
}

func (p chapterMangaProvider) MangaIDByChapterURL(_ context.Context, url string) (string, bool, error) {
	id, ok := p.ids[url]
	return id, ok, nil
}

func TestChapterMangaID(t *testing.T) {
	provider := chapterMangaProvider{&fakeProvider{}, map[string]string{"https://x/c/1": "42", "https://x/c/bad": ""}}
	c, err := NewClientContext(context.Background(), fakeLoader{provider}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if id, found, err := c.MangaIDByChapterURL("https://x/c/1"); id != "42" || !found || err != nil {
		t.Errorf("MangaIDByChapterURL = %q, %v, %v; want 42", id, found, err)
	}
	if _, found, err := c.MangaIDByChapterURL("https://x/c/2"); found || err != nil {
		t.Errorf("missing: found %v, %v", found, err)
	}
	if _, _, err := c.MangaIDByChapterURL("https://x/c/bad"); !errors.Is(err, ErrInvalidResult) {
		t.Errorf("empty id: %v, want ErrInvalidResult", err)
	}

	c, err = NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.MangaIDByChapterURL("https://x/c/1"); !errors.Is(err, ErrMangaIDByChapterURLUnsupported) {
		t.Errorf("unsupported: %v", err)
	}
}

type chapterURLsProvider struct {
	*fakeProvider
	urls map[string][]string
}

func (p chapterURLsProvider) ChapterURLsByMangaID(_ context.Context, id string) ([]string, error) {
	urls, ok := p.urls[id]
	if !ok {
		return nil, errors.New("no such manga")
	}
	return urls, nil
}

func TestMangaChapterURLs(t *testing.T) {
	provider := chapterURLsProvider{&fakeProvider{}, map[string][]string{"42": {"https://x/c/1", "https://x/c/2"}}}
	c, err := NewClientContext(context.Background(), fakeLoader{provider}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if urls, err := c.ChapterURLsByMangaID("42"); len(urls) != 2 || err != nil {
		t.Errorf("ChapterURLsByMangaID = %v, %v; want 2 urls", urls, err)
	}
	if _, err := c.ChapterURLsByMangaID("7"); err == nil {
		t.Error("missing manga: no error")
	}

	c, err = NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ChapterURLsByMangaID("42"); !errors.Is(err, ErrChapterURLsByMangaIDUnsupported) {
		t.Errorf("unsupported: %v", err)
	}
}

type titleIDsProvider struct{ *fakeProvider }

func (titleIDsProvider) MangaIDsByTitle(_ context.Context, title string) ([]string, error) {
	return []string{title + "-1"}, nil
}

func TestMangaIDsByTitle(t *testing.T) {
	c, err := NewClientContext(context.Background(), fakeLoader{titleIDsProvider{&fakeProvider{}}}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if ids, err := c.MangaIDsByTitle("a"); len(ids) != 1 || ids[0] != "a-1" || err != nil {
		t.Errorf("MangaIDsByTitle = %v, %v", ids, err)
	}
	c, err = NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.MangaIDsByTitle("a"); !errors.Is(err, ErrMangaIDsByTitleUnsupported) {
		t.Errorf("unsupported: %v", err)
	}
}

type chapterMangasProvider struct {
	*fakeProvider
	ids map[string]string
	err error
}

func (p chapterMangasProvider) MangaIDsByChapterURLs(_ context.Context, urls []string) (map[string]string, error) {
	ids := map[string]string{}
	for _, u := range urls {
		if id, ok := p.ids[u]; ok {
			ids[u] = id
		}
	}
	return ids, p.err
}

func TestChapterMangaIDs(t *testing.T) {
	provider := chapterMangasProvider{fakeProvider: &fakeProvider{}, ids: map[string]string{"https://x/c/1": "42", "https://x/c/bad": ""}}
	c, err := NewClientContext(context.Background(), fakeLoader{provider}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if ids, err := c.MangaIDsByChapterURLs([]string{"https://x/c/1", "https://x/c/2"}); len(ids) != 1 || ids["https://x/c/1"] != "42" || err != nil {
		t.Errorf("MangaIDsByChapterURLs = %v, %v; want 1: 42", ids, err)
	}
	if _, err := c.MangaIDsByChapterURLs([]string{"https://x/c/bad"}); !errors.Is(err, ErrInvalidResult) {
		t.Errorf("empty id: %v, want ErrInvalidResult", err)
	}
	// what was found before an error is kept
	provider.err = ErrRateLimited
	c, _ = NewClientContext(context.Background(), fakeLoader{provider}, DefaultClientOptions())
	if ids, err := c.MangaIDsByChapterURLs([]string{"https://x/c/1"}); len(ids) != 1 || !errors.Is(err, ErrRateLimited) {
		t.Errorf("error: %v, %v", ids, err)
	}

	c, _ = NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, DefaultClientOptions())
	if _, err := c.MangaIDsByChapterURLs([]string{"https://x/c/1"}); !errors.Is(err, ErrMangaIDsByChapterURLsUnsupported) {
		t.Errorf("unsupported: %v", err)
	}
}
