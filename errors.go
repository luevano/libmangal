package libmangal

import (
	"errors"
	"fmt"

	"github.com/luevano/libmangal/netutil"
)

// Errors to check with errors.Is.
var (
	// ErrUnavailable: The chapter can't be downloaded, see mangadata.ChapterInfo.Unavailable.
	ErrUnavailable = errors.New("unavailable")

	// ErrMangaByIDUnsupported: The provider doesn't implement MangaByIDProvider.
	ErrMangaByIDUnsupported = errors.New("manga by id unsupported")

	// ErrMangaIDByChapterURLUnsupported: The provider doesn't implement MangaIDByChapterURLProvider.
	ErrMangaIDByChapterURLUnsupported = errors.New("manga id by chapter url unsupported")

	// ErrMangaIDsByChapterURLsUnsupported: The provider doesn't implement MangaIDsByChapterURLsProvider.
	ErrMangaIDsByChapterURLsUnsupported = errors.New("manga ids by chapter urls unsupported")

	// ErrChapterURLsByMangaIDUnsupported: The provider doesn't implement ChapterURLsByMangaIDProvider.
	ErrChapterURLsByMangaIDUnsupported = errors.New("chapter urls by manga id unsupported")

	// ErrMangaIDsByTitleUnsupported: The provider doesn't implement MangaIDsByTitleProvider.
	ErrMangaIDsByTitleUnsupported = errors.New("manga ids by title unsupported")

	// ErrMangaVolumeListUnsupported: The provider doesn't implement MangaVolumeListProvider.
	ErrMangaVolumeListUnsupported = errors.New("manga volume list unsupported")

	// ErrChapterLanguagesUnsupported: The provider doesn't implement ChapterLanguagesProvider.
	ErrChapterLanguagesUnsupported = errors.New("chapter languages unsupported")

	// ErrMangaCoversUnsupported: The provider doesn't implement MangaCoversProvider.
	ErrMangaCoversUnsupported = errors.New("manga covers unsupported")

	// ErrInvalidResult: The provider returned something unusable as found (e.g. a manga
	// without an id): the site's reply wasn't what it expected. A failure to retry, not a
	// missing item.
	ErrInvalidResult = errors.New("invalid result")

	// ErrNotImage: A page's content is no image, e.g. a site's HTML error page.
	ErrNotImage = errors.New("not an image")

	// ErrNotFound: The site doesn't have it. Provider errors should match it,
	// metadata.ErrNotFound is the same value (see netutil).
	ErrNotFound = netutil.ErrNotFound

	// ErrRateLimited: The site is rate limiting. Provider errors should match it,
	// metadata.ErrRateLimited is the same value (see netutil, RetryAfter).
	ErrRateLimited = netutil.ErrRateLimited

	// ErrSiteDown: The site didn't answer (a connection error, a 5xx). Provider errors
	// should match it (see netutil).
	ErrSiteDown = netutil.ErrSiteDown

	// ErrChallenged: The site answered with a bot challenge nothing got past. Provider
	// errors should match it (see netutil).
	ErrChallenged = netutil.ErrChallenged
)

// OpenError: Client.ReadChapter couldn't open the file with the default app, so no
// reading progress was set.
type OpenError struct {
	Path string
	Err  error
}

func (e *OpenError) Error() string {
	return fmt.Sprintf("open %s: %v", e.Path, e.Err)
}

func (e *OpenError) Unwrap() error {
	return e.Err
}
