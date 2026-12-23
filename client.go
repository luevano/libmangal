package libmangal

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/spf13/afero"
)

// Client is a wrapper around Provider with extended functionality.
//
// It's the core of libmangal.
type Client struct {
	provider Provider
	meta     map[metadata.IDSource]*metadata.ProviderWithCache
	// metaOrder is the order metadata providers were set in, their search priority
	metaOrder []metadata.IDSource
	options   ClientOptions
	logger    *logger.Logger
	mangaDirs mangaDirIndex
}

// NewClient creates a new client from given ProviderLoader.
//
// ClientOptions must be non-zero. Use DefaultClientOptions for defaults.
// It will validate ProviderLoader.Info and load the provider.
func NewClient(loader ProviderLoader, options ClientOptions) (*Client, error) {
	return NewClientContext(context.Background(), loader, options)
}

// NewClientContext is NewClient with a context.
func NewClientContext(
	ctx context.Context,
	loader ProviderLoader,
	options ClientOptions,
) (*Client, error) {
	if err := options.validate(); err != nil {
		return nil, fmt.Errorf("invalid client options: %w", err)
	}
	providerInfo := loader.Info()

	if err := providerInfo.Validate(); err != nil {
		return nil, fmt.Errorf("provider %q: invalid info: %w", providerInfo.ID, err)
	}

	provider, err := loader.Load(ctx)
	if err != nil {
		return nil, err
	}

	logger := logger.NewLogger()
	provider.SetLogger(logger)

	return &Client{
		provider: provider,
		meta:     map[metadata.IDSource]*metadata.ProviderWithCache{},
		options:  options,
		logger:   logger,
	}, nil
}

func (c *Client) Close() error {
	return c.provider.Close()
}

func (c *Client) String() string {
	return c.provider.Info().Name
}

// Info returns info about provider.
func (c *Client) Info() ProviderInfo {
	return c.provider.Info()
}

// Logger returns the client's Logger.
func (c *Client) Logger() *logger.Logger {
	return c.logger
}

// FS returns the client's FileSystem.
func (c *Client) FS() afero.Fs {
	return c.options.FS
}

// SearchMangas searches for mangas with the given query.
func (c *Client) SearchMangas(query string) ([]mangadata.Manga, error) {
	return c.SearchMangasContext(context.Background(), query)
}

// SearchMangasContext is SearchMangas with a context.
func (c *Client) SearchMangasContext(ctx context.Context, query string) ([]mangadata.Manga, error) {
	mangas, err := c.provider.SearchMangas(ctx, query)
	if err != nil {
		return nil, err
	}
	return validItems(c, "manga", mangas, mangaProblem)
}

// MangaByID gets the manga with the given id (mangadata.MangaInfo.ID), the same manga
// a search would return.
//
// found is false, with a nil error, when there is no such manga. If the provider doesn't
// implement MangaByIDProvider the error matches ErrMangaByIDUnsupported, if it found a
// manga without an id or title it matches ErrInvalidResult.
func (c *Client) MangaByID(id string) (mangadata.Manga, bool, error) {
	return c.MangaByIDContext(context.Background(), id)
}

// MangaByIDContext is MangaByID with a context.
func (c *Client) MangaByIDContext(ctx context.Context, id string) (mangadata.Manga, bool, error) {
	p, ok := c.provider.(MangaByIDProvider)
	if !ok {
		return nil, false, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrMangaByIDUnsupported)
	}
	manga, found, err := p.MangaByID(ctx, id)
	if err != nil {
		return nil, false, fmt.Errorf("get manga %q: %w", id, err)
	}
	if !found {
		return nil, false, nil
	}
	if problem := mangaProblem(manga); problem != "" {
		return nil, false, fmt.Errorf("get manga %q: provider %q: %s: %w", id, c.provider.Info().ID, problem, ErrInvalidResult)
	}
	return manga, true, nil
}

// MangaIDByChapterURL gets the id of the manga the chapter at the URL belongs to, as the site
// has it now.
//
// found is false, with a nil error, when the site has no such chapter. If the provider
// doesn't implement MangaIDByChapterURLProvider the error matches ErrMangaIDByChapterURLUnsupported.
func (c *Client) MangaIDByChapterURL(chapterURL string) (string, bool, error) {
	return c.MangaIDByChapterURLContext(context.Background(), chapterURL)
}

// MangaIDByChapterURLContext is MangaIDByChapterURL with a context.
func (c *Client) MangaIDByChapterURLContext(ctx context.Context, chapterURL string) (string, bool, error) {
	p, ok := c.provider.(MangaIDByChapterURLProvider)
	if !ok {
		return "", false, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrMangaIDByChapterURLUnsupported)
	}
	id, found, err := p.MangaIDByChapterURL(ctx, chapterURL)
	if err != nil {
		return "", false, fmt.Errorf("get manga id of chapter %q: %w", chapterURL, err)
	}
	if found && id == "" {
		return "", false, fmt.Errorf("get manga id of chapter %q: provider %q: no id: %w", chapterURL, c.provider.Info().ID, ErrInvalidResult)
	}
	return id, found, nil
}

// MangaIDsByChapterURLs gets the id of the manga each chapter at the URLs belongs to, as the
// site has it now, by URL as given, in a few requests: the site has no chapter at the
// URLs missing from it. On error ids holds what was found before it.
//
// If the provider doesn't implement MangaIDsByChapterURLsProvider the error matches
// ErrMangaIDsByChapterURLsUnsupported.
func (c *Client) MangaIDsByChapterURLs(chapterURLs []string) (map[string]string, error) {
	return c.MangaIDsByChapterURLsContext(context.Background(), chapterURLs)
}

// MangaIDsByChapterURLsContext is MangaIDsByChapterURLs with a context.
func (c *Client) MangaIDsByChapterURLsContext(ctx context.Context, chapterURLs []string) (map[string]string, error) {
	p, ok := c.provider.(MangaIDsByChapterURLsProvider)
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrMangaIDsByChapterURLsUnsupported)
	}
	ids, err := p.MangaIDsByChapterURLs(ctx, chapterURLs)
	for chapterURL, id := range ids {
		if id == "" {
			return nil, fmt.Errorf("get manga id of chapter %q: provider %q: no id: %w", chapterURL, c.provider.Info().ID, ErrInvalidResult)
		}
	}
	if err != nil {
		return ids, fmt.Errorf("get manga ids of %d chapters: %w", len(chapterURLs), err)
	}
	return ids, nil
}

// ChapterURLsByMangaID gets the URL of every chapter the site has for the manga with the
// given id, unfiltered, in the same form as mangadata.ChapterInfo.URL. The list may be
// partial when the site doesn't show every chapter at once.
//
// If the provider doesn't implement ChapterURLsByMangaIDProvider the error matches
// ErrChapterURLsByMangaIDUnsupported.
func (c *Client) ChapterURLsByMangaID(mangaID string) ([]string, error) {
	return c.ChapterURLsByMangaIDContext(context.Background(), mangaID)
}

// ChapterURLsByMangaIDContext is ChapterURLsByMangaID with a context.
func (c *Client) ChapterURLsByMangaIDContext(ctx context.Context, mangaID string) ([]string, error) {
	p, ok := c.provider.(ChapterURLsByMangaIDProvider)
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrChapterURLsByMangaIDUnsupported)
	}
	urls, err := p.ChapterURLsByMangaID(ctx, mangaID)
	if err != nil {
		return nil, fmt.Errorf("get chapter urls of manga %q: %w", mangaID, err)
	}
	return urls, nil
}

// MangaIDsByTitle gets the ids of the site's mangas whose title matches, closest first,
// a few at most, without loading each manga.
//
// If the provider doesn't implement MangaIDsByTitleProvider the error matches
// ErrMangaIDsByTitleUnsupported.
func (c *Client) MangaIDsByTitle(title string) ([]string, error) {
	return c.MangaIDsByTitleContext(context.Background(), title)
}

// MangaIDsByTitleContext is MangaIDsByTitle with a context.
func (c *Client) MangaIDsByTitleContext(ctx context.Context, title string) ([]string, error) {
	p, ok := c.provider.(MangaIDsByTitleProvider)
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrMangaIDsByTitleUnsupported)
	}
	ids, err := p.MangaIDsByTitle(ctx, title)
	if err != nil {
		return nil, fmt.Errorf("get manga ids by title %q: %w", title, err)
	}
	return ids, nil
}

// MangaCovers gets every cover the site has for the manga with the given id, by volume.
//
// If the provider doesn't implement MangaCoversProvider the error matches
// ErrMangaCoversUnsupported.
func (c *Client) MangaCovers(mangaID string) ([]MangaCover, error) {
	return c.MangaCoversContext(context.Background(), mangaID)
}

// MangaCoversContext is MangaCovers with a context.
func (c *Client) MangaCoversContext(ctx context.Context, mangaID string) ([]MangaCover, error) {
	p, ok := c.provider.(MangaCoversProvider)
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrMangaCoversUnsupported)
	}
	covers, err := p.MangaCovers(ctx, mangaID)
	if err != nil {
		return nil, fmt.Errorf("get covers of manga %q: %w", mangaID, err)
	}
	return covers, nil
}

// MangaVolumeList gets which volume each chapter of the manga with the given id is in.
//
// If the provider doesn't implement MangaVolumeListProvider the error matches
// ErrMangaVolumeListUnsupported.
func (c *Client) MangaVolumeList(mangaID string) ([]MangaVolume, error) {
	return c.MangaVolumeListContext(context.Background(), mangaID)
}

// MangaVolumeListContext is MangaVolumeList with a context.
func (c *Client) MangaVolumeListContext(ctx context.Context, mangaID string) ([]MangaVolume, error) {
	p, ok := c.provider.(MangaVolumeListProvider)
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrMangaVolumeListUnsupported)
	}
	volumes, err := p.MangaVolumeList(ctx, mangaID)
	if err != nil {
		return nil, fmt.Errorf("get volume list of manga %q: %w", mangaID, err)
	}
	return volumes, nil
}

// ChapterLanguages gets the languages the site has the chapters with the given numbers in.
//
// If the provider doesn't implement ChapterLanguagesProvider the error matches
// ErrChapterLanguagesUnsupported.
func (c *Client) ChapterLanguages(mangaID string, numbers []float32) ([]ChapterLanguages, error) {
	return c.ChapterLanguagesContext(context.Background(), mangaID, numbers)
}

// ChapterLanguagesContext is ChapterLanguages with a context.
func (c *Client) ChapterLanguagesContext(ctx context.Context, mangaID string, numbers []float32) ([]ChapterLanguages, error) {
	p, ok := c.provider.(ChapterLanguagesProvider)
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", c.provider.Info().ID, ErrChapterLanguagesUnsupported)
	}
	languages, err := p.ChapterLanguages(ctx, mangaID, numbers)
	if err != nil {
		return nil, fmt.Errorf("get chapter languages of manga %q: %w", mangaID, err)
	}
	return languages, nil
}

// MangaVolumes gets volumes of the given manga.
func (c *Client) MangaVolumes(manga mangadata.Manga) ([]mangadata.Volume, error) {
	return c.MangaVolumesContext(context.Background(), manga)
}

// MangaVolumesContext is MangaVolumes with a context.
func (c *Client) MangaVolumesContext(ctx context.Context, manga mangadata.Manga) ([]mangadata.Volume, error) {
	volumes, err := c.provider.MangaVolumes(ctx, manga)
	if err != nil {
		return nil, err
	}
	return validItems(c, "volume", volumes, noProblem)
}

// VolumeChapters gets chapters of the given volume.
func (c *Client) VolumeChapters(volume mangadata.Volume) ([]mangadata.Chapter, error) {
	return c.VolumeChaptersContext(context.Background(), volume)
}

// VolumeChaptersContext is VolumeChapters with a context.
func (c *Client) VolumeChaptersContext(ctx context.Context, volume mangadata.Volume) ([]mangadata.Chapter, error) {
	chapters, err := c.provider.VolumeChapters(ctx, volume)
	if err != nil {
		return nil, err
	}
	return validItems(c, "chapter", chapters, noProblem)
}

// ChapterPages gets pages of the given chapter.
func (c *Client) ChapterPages(chapter mangadata.Chapter) ([]mangadata.Page, error) {
	return c.ChapterPagesContext(context.Background(), chapter)
}

// ChapterPagesContext is ChapterPages with a context. A mangadata.WrappedChapter's pages
// are its provider's chapter's.
func (c *Client) ChapterPagesContext(ctx context.Context, chapter mangadata.Chapter) ([]mangadata.Page, error) {
	for {
		w, ok := chapter.(mangadata.WrappedChapter)
		if !ok {
			break
		}
		chapter = w.Unwrap()
	}
	pages, err := c.provider.ChapterPages(ctx, chapter)
	if err != nil {
		return nil, err
	}
	// a page left out would be a hole in the chapter
	if i := slices.IndexFunc(pages, func(p mangadata.Page) bool { return isNil(p) }); i >= 0 {
		return nil, fmt.Errorf("pages of %q: provider %q: page %d is nil: %w", chapter, c.provider.Info().ID, i+1, ErrInvalidResult)
	}
	return pages, nil
}

// ProviderName determines the provider directory name.
//
// Names from ClientOptions that aren't a single path element (empty, ".", "..",
// or with a path separator) are sanitized with SanitizeName, for all the name methods.
func (c *Client) ProviderName(provider ProviderInfo) string {
	return c.safeName("provider", c.options.ProviderName(provider))
}

// MangaName determines the manga directory name.
func (c *Client) MangaName(manga mangadata.Manga) string {
	if c.options.MangaNameOf != nil {
		return c.safeName("manga", c.options.MangaNameOf(MangaNameInput(c.Info(), manga)))
	}
	return c.safeName("manga", c.options.MangaName(c.Info(), manga))
}

// VolumeName determines the volume directory name.
// E.g. "Vol. 1" or "Volume 1"
func (c *Client) VolumeName(volume mangadata.Volume) string {
	if c.options.VolumeNameOf != nil {
		return c.safeName("volume", c.options.VolumeNameOf(VolumeNameInput(c.Info(), volume)))
	}
	return c.safeName("volume", c.options.VolumeName(c.Info(), volume))
}

// ChapterName determines the chapter file name.
// E.g. "[001] chapter 1" or "Chainsaw Man - Ch. 1"
func (c *Client) ChapterName(chapter mangadata.Chapter, format Format) string {
	if c.options.ChapterNameOf != nil {
		return c.safeName("chapter", c.options.ChapterNameOf(ChapterNameInput(c.Info(), chapter))) + format.Extension()
	}
	return c.safeName("chapter", c.options.ChapterName(c.Info(), chapter)) + format.Extension()
}

// safeName keeps name from escaping the directory it's joined to.
func (c *Client) safeName(what, name string) string {
	switch {
	case name == "", name == ".", name == "..", strings.ContainsAny(name, "/"+string(filepath.Separator)):
		safe := SanitizeNameOS(name)
		c.logger.Log("%s name %q isn't a valid file name, using %q", what, name, safe)
		return safe
	}
	return name
}
