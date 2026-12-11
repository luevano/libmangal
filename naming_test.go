package libmangal

import (
	"context"
	"testing"
)

func TestNameOf(t *testing.T) {
	chapter := newFakeChapter(nil, 3)
	opts := DefaultClientOptions()
	c, err := NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	// the defaults name the same from a NameInput
	in := ChapterNameInput(c.Info(), chapter)
	if got, want := DefaultChapterName(in)+".cbz", c.ChapterName(chapter, FormatCBZ); got != want {
		t.Errorf("default chapter name %q, client's %q", got, want)
	}
	if got, want := DefaultMangaName(in), c.MangaName(chapter.volume.manga); got != want {
		t.Errorf("default manga name %q, client's %q", got, want)
	}

	opts.MangaNameOf = func(in NameInput) string { return in.Provider.ID + " " + in.Manga.Title }
	opts.ChapterNameOf = func(in NameInput) string { return in.Manga.Title + " " + in.Chapter.Title }
	if c, err = NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, opts); err != nil {
		t.Fatal(err)
	}
	manga := chapter.volume.manga.info.Title
	if got, want := c.MangaName(chapter.volume.manga), c.Info().ID+" "+manga; got != want {
		t.Errorf("manga name %q, want %q", got, want)
	}
	if got, want := c.ChapterName(chapter, FormatCBZ), manga+" "+chapter.info.Title+".cbz"; got != want {
		t.Errorf("chapter name %q, want %q", got, want)
	}
}
