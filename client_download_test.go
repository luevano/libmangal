package libmangal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

func newDownloadTest(t *testing.T) (*Client, DownloadOptions) {
	t.Helper()
	c := newTestClient(t)
	options := DefaultDownloadOptions()
	options.Directory = t.TempDir()
	options.SearchMetadata = false
	return c, options
}

func TestDownloadFailedCoverIsNotWritten(t *testing.T) {
	c, options := newDownloadTest(t)
	options.Strict = false
	options.DownloadMangaCover = true
	// no cover url anywhere, so the cover download fails
	chapter := newFakeChapter(validMeta(), 2)

	for range 2 {
		down, err := c.DownloadChapterContext(context.Background(), chapter, options)
		if err != nil {
			t.Fatal(err)
		}
		if down.CoverStatus != metadata.DownloadStatusFailed {
			t.Errorf("cover status %q, want %q", down.CoverStatus, metadata.DownloadStatusFailed)
		}
	}
	cover := filepath.Join(options.Directory, "Fake Manga", metadata.FilenameCoverJPG)
	if _, err := os.Stat(cover); !os.IsNotExist(err) {
		t.Errorf("%s exists after a failed download (err %v)", cover, err)
	}
}

func TestDownloadChapterStatus(t *testing.T) {
	c, options := newDownloadTest(t)
	options.SkipIfExists = false
	chapter := newFakeChapter(validMeta(), 2)

	for _, want := range []metadata.DownloadStatus{metadata.DownloadStatusNew, metadata.DownloadStatusOverwritten} {
		down, err := c.DownloadChapterContext(context.Background(), chapter, options)
		if err != nil {
			t.Fatal(err)
		}
		if down.ChapterStatus != want {
			t.Errorf("chapter status %q, want %q", down.ChapterStatus, want)
		}
		if down.Pages != 2 {
			t.Errorf("%d pages, want 2", down.Pages)
		}
	}

	options.SkipIfExists = true
	down, err := c.DownloadChapterContext(context.Background(), chapter, options)
	if err != nil {
		t.Fatal(err)
	}
	if down.ChapterStatus != metadata.DownloadStatusExists || down.Pages != 0 {
		t.Errorf("chapter status %q, %d pages, want %q and 0 pages", down.ChapterStatus, down.Pages, metadata.DownloadStatusExists)
	}
}

func TestDownloadProgress(t *testing.T) {
	c, options := newDownloadTest(t)
	var got []string
	options.OnProgress = func(p DownloadProgress) {
		got = append(got, fmt.Sprintf("%s %d/%d", p.Stage, p.Done, p.Total))
	}
	if _, err := c.DownloadChapterContext(context.Background(), newFakeChapter(validMeta(), 3), options); err != nil {
		t.Fatal(err)
	}
	want := []string{"pages 0/0", "images 0/3", "images 1/3", "images 2/3", "images 3/3", "saving 3/3"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDownloadPagesConcurrencyLimit(t *testing.T) {
	provider := &fakeProvider{}
	options := DefaultClientOptions()
	options.ConcurrentPages = 3
	c, err := NewClientContext(context.Background(), fakeLoader{provider}, options)
	if err != nil {
		t.Fatal(err)
	}
	chapter := newFakeChapter(nil, 50)
	pages, _ := provider.ChapterPages(context.Background(), chapter)

	downloaded, err := c.DownloadPagesInBatchContext(context.Background(), pages)
	if err != nil {
		t.Fatal(err)
	}
	if len(downloaded) != 50 {
		t.Fatalf("got %d pages, want 50", len(downloaded))
	}
	if got := provider.maxInFlight.Load(); got > 3 {
		t.Errorf("%d pages downloaded at once, want at most 3", got)
	}
}

func TestDownloadErrorsWrap(t *testing.T) {
	errImage := errors.New("fake: image of page: 403 forbidden")
	c, err := NewClientContext(context.Background(), fakeLoader{&fakeProvider{imageErr: errImage}}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	options := DefaultDownloadOptions()
	options.Directory = t.TempDir()
	options.SearchMetadata = false

	_, err = c.DownloadChapterContext(context.Background(), newFakeChapter(validMeta(), 1), options)
	if !errors.Is(err, errImage) {
		t.Fatalf("got %v, want it to wrap %v", err, errImage)
	}
	if want := "page 1: " + errImage.Error(); err.Error() != want {
		t.Errorf("got %q, want %q", err, want)
	}

	// a site's error page isn't saved as the page
	html := newFakeChapter(validMeta(), 1)
	html.image = []byte("<!DOCTYPE html><html><body>403</body></html>")
	ok, err := NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, DefaultClientOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ok.DownloadChapterContext(context.Background(), html, options); !errors.Is(err, ErrNotImage) {
		t.Errorf("got %v, want ErrNotImage", err)
	}

	chapter := newFakeChapter(validMeta(), 1)
	chapter.info.Unavailable = "external"
	if _, err := c.DownloadChapterContext(context.Background(), chapter, options); !errors.Is(err, ErrUnavailable) {
		t.Errorf("got %v, want ErrUnavailable", err)
	}
}

type fakeChapterIndex struct {
	path, provider string
}

func (f fakeChapterIndex) FindChapter(string, mangadata.Chapter, Format) (string, string, bool, error) {
	return f.path, f.provider, f.path != "", nil
}

func TestChapterIndexSkips(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "Fake Manga", "Chapter 1 from elsewhere.cbz")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	newClient := func(index ChapterIndex) *Client {
		options := DefaultClientOptions()
		options.ChapterIndex = index
		c, err := NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, options)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	options := DefaultDownloadOptions()
	options.Directory = dir
	options.SearchMetadata = false
	chapter := newFakeChapter(validMeta(), 1)

	down, err := newClient(fakeChapterIndex{path: existing, provider: "other"}).DownloadChapterContext(context.Background(), chapter, options)
	if err != nil {
		t.Fatal(err)
	}
	if down.ChapterStatus != metadata.DownloadStatusExists || down.Path() != existing || !strings.Contains(down.Skipped, `from other as "Chapter 1 from elsewhere.cbz"`) {
		t.Errorf("got %+v", down)
	}

	// a stale entry (the file is gone) doesn't stop the download
	down, err = newClient(fakeChapterIndex{path: filepath.Join(dir, "gone.cbz"), provider: "other"}).DownloadChapterContext(context.Background(), chapter, options)
	if err != nil {
		t.Fatal(err)
	}
	if down.ChapterStatus != metadata.DownloadStatusNew || down.Skipped != "" {
		t.Errorf("got %+v", down)
	}

	// again, the same file
	down, _ = newClient(nil).DownloadChapterContext(context.Background(), chapter, options)
	if down.Skipped != "already downloaded" {
		t.Errorf("skipped %q", down.Skipped)
	}
}

type accountProvider struct{ *fakeProvider }

func (accountProvider) Account(context.Context) (Account, bool, error) {
	return Account{Service: "Fake", Status: "deluxe"}, true, nil
}

func TestAccount(t *testing.T) {
	c, _ := NewClientContext(context.Background(), fakeLoader{accountProvider{&fakeProvider{}}}, DefaultClientOptions())
	if account, ok, err := c.Account(); err != nil || !ok || account.Status != "deluxe" {
		t.Errorf("got %+v %t %v", account, ok, err)
	}
	c, _ = NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, DefaultClientOptions())
	if _, ok, _ := c.Account(); ok {
		t.Error("account without an AccountProvider")
	}
	ani := &fakeMetaProvider{source: metadata.IDSourceAnilist}
	if account := metadata.AccountOf(ani); account.Status != "not logged in" {
		// the fake is authenticated but has no user
		t.Errorf("got %+v", account)
	}
}

func TestDownloadRejectsBadPageExtension(t *testing.T) {
	for _, format := range []Format{FormatImages, FormatCBZ, FormatZIP, FormatTAR, FormatTARGZ, FormatPDF} {
		t.Run(format.String(), func(t *testing.T) {
			c, options := newDownloadTest(t)
			options.Format = format
			chapter := newFakeChapter(validMeta(), 2)
			chapter.ext = "/../../../x"

			_, err := c.DownloadChapterContext(context.Background(), chapter, options)
			if err == nil || !strings.Contains(err.Error(), "invalid extension") {
				t.Fatalf("err %v, want an invalid extension error", err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(options.Directory), "x")); !os.IsNotExist(err) {
				t.Errorf("a page was written outside the directory (err %v)", err)
			}
		})
	}
}

func TestPageNameInArchives(t *testing.T) {
	chapter := newFakeChapter(validMeta(), 1)
	chapter.ext = "/../../x"
	pages := []mangadata.PageWithImage{&pageWithImage{Page: &fakePage{chapter: chapter, n: 1}, image: []byte("x")}}
	c := newTestClient(t)
	var buf strings.Builder
	if _, err := c.saveCBZ(pages, &buf, nil, metadata.DefaultComicInfoOptions()); err == nil {
		t.Error("CBZ: no error")
	}
	if err := c.saveZIP(pages, &buf); err == nil {
		t.Error("ZIP: no error")
	}
	if err := c.saveTAR(pages, &buf); err == nil {
		t.Error("TAR: no error")
	}
}

func TestPageName(t *testing.T) {
	for ext, ok := range map[string]bool{
		".jpg": true, ".WEBP": true, ".jpeg": true, ".avif2": true,
		"jpg": false, ".": false, "./x": false, "/../../x": false, ".j/g": false,
		`.j\g`: false, ".toolongext": false, ".jpg\n": false, "..": false,
	} {
		chapter := newFakeChapter(nil, 1)
		chapter.ext = ext
		name, err := pageName(0, &fakePage{chapter: chapter, n: 1})
		if ok != (err == nil) {
			t.Errorf("%q: name %q, err %v", ext, name, err)
		}
	}
}

func TestDownloadUnsafeNames(t *testing.T) {
	options := DefaultClientOptions()
	options.ProviderName = func(ProviderInfo) string { return "." }
	options.MangaName = func(ProviderInfo, mangadata.Manga) string { return "../../x" }
	options.VolumeName = func(ProviderInfo, mangadata.Volume) string { return "" }
	options.ChapterName = func(ProviderInfo, mangadata.Chapter) string { return ".." }
	c, err := NewClientContext(context.Background(), fakeLoader{&fakeProvider{}}, options)
	if err != nil {
		t.Fatal(err)
	}
	down := DefaultDownloadOptions()
	down.Directory = filepath.Join(t.TempDir(), "a", "b")
	down.SearchMetadata = false
	down.CreateProviderDir, down.CreateMangaDir, down.CreateVolumeDir = true, true, true
	down.Format = FormatImages

	got, err := c.DownloadChapterContext(context.Background(), newFakeChapter(validMeta(), 1), down)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(down.Directory, "_", ".._.._x", "_")
	if got.Directory != want || got.Filename != "_" {
		t.Errorf("downloaded to %q %q, want %q %q", got.Directory, got.Filename, want, "_")
	}
	if _, err := os.Stat(filepath.Join(want, "_", "0001.jpg")); err != nil {
		t.Error(err)
	}
}

func TestDownloadFailedMetadataSearch(t *testing.T) {
	meta := &fakeMetaProvider{source: metadata.IDSourceAnilist, searchErr: errors.New("anilist down")}
	for _, strict := range []bool{false, true} {
		c := newTestClient(t, meta)
		options := DefaultDownloadOptions()
		options.Directory = t.TempDir()
		options.Strict = strict
		chapter := newFakeChapter(nil, 1)

		down, err := c.DownloadChapterContext(context.Background(), chapter, options)
		if strict {
			if err == nil {
				t.Error("strict: no error")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if down.ChapterStatus != metadata.DownloadStatusNew || down.SeriesJSONStatus != metadata.DownloadStatusMissingMetadata {
			t.Errorf("chapter %q, series.json %q", down.ChapterStatus, down.SeriesJSONStatus)
		}
	}
}

func TestDownloadImagesOverwriteDropsOldPages(t *testing.T) {
	c, options := newDownloadTest(t)
	options.Format = FormatImages
	options.SkipIfExists = false
	chapter := newFakeChapter(validMeta(), 3)
	down, err := c.DownloadChapterContext(context.Background(), chapter, options)
	if err != nil {
		t.Fatal(err)
	}

	chapter.pages, chapter.ext = 2, ".png"
	if down, err = c.DownloadChapterContext(context.Background(), chapter, options); err != nil {
		t.Fatal(err)
	}
	if down.ChapterStatus != metadata.DownloadStatusOverwritten {
		t.Errorf("chapter status %q", down.ChapterStatus)
	}
	entries, err := os.ReadDir(filepath.Join(down.Directory, down.Filename))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if want := []string{"0001.png", "0002.png"}; !slices.Equal(got, want) {
		t.Errorf("pages %q, want %q", got, want)
	}
	others, _ := os.ReadDir(down.Directory)
	for _, e := range others {
		if strings.HasSuffix(e.Name(), partSuffix) {
			t.Errorf("left %s behind", e.Name())
		}
	}
}

type wrappedChapter struct {
	*fakeChapter
	title string
}

func (w wrappedChapter) Info() mangadata.ChapterInfo {
	info := w.fakeChapter.Info()
	info.Title = w.title
	return info
}

func (w wrappedChapter) Unwrap() mangadata.Chapter { return w.fakeChapter }

// the provider gets its own chapter, the file is named after the wrapper
func TestDownloadWrappedChapter(t *testing.T) {
	c, options := newDownloadTest(t)
	down, err := c.DownloadChapterContext(context.Background(), wrappedChapter{newFakeChapter(validMeta(), 2), "Another Title"}, options)
	if err != nil {
		t.Fatal(err)
	}
	if down.Pages != 2 || !strings.Contains(down.Filename, "Another Title") {
		t.Errorf("got %+v", down)
	}
}
