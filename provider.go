package libmangal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"

	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
	"golang.org/x/mod/semver"
)

// ProviderInfo is the passport of the provider.
type ProviderInfo struct {
	// ID is the unique identifier of the provider.
	ID string `json:"id"`

	// Name is the non-empty name of the provider.
	Name string `json:"name"`

	// Version is a semantic version of the provider.
	//
	// "v" prefix is not permitted.
	// E.g. "0.1.0" is valid, but "v0.1.0" is not.
	//
	// See https://semver.org/
	Version string `json:"version"`

	// Description of the provider. May be empty.
	Description string `json:"description"`

	// Website of the provider. May be empty.
	Website string `json:"website"`

	// Icon is the url of the site's icon. May be empty, then the website's
	// /favicon.ico is used.
	Icon string `json:"icon,omitempty"`

	// Mirrors are other websites serving the same content, tried when Website is down.
	// Absolute http(s) urls. May be empty.
	Mirrors []string `json:"mirrors,omitempty"`

	// History of previous ids, names and websites, newest first. May be empty.
	//
	// Sites move or get renamed; the current ID, Name and Website are the ones to use,
	// every entry here is deprecated. An entry may keep the current ID when only the
	// name or website changed.
	History []ProviderAlias `json:"history,omitempty"`

	// Settings the user may change for this provider, shown and stored by the app, which
	// hands the values back through the loader's SettingsFunc. May be empty.
	Settings []ProviderSetting `json:"settings,omitempty"`

	// Traits tell the app how to treat the provider.
	Traits ProviderTraits `json:"traits,omitzero"`
}

// ProviderAlias is a previous identity of a provider.
type ProviderAlias struct {
	// ID the provider had. Non-empty.
	ID string `json:"id"`

	// Name the provider had. May be empty if only the ID changed.
	Name string `json:"name,omitempty"`

	// Website the provider had. May be empty.
	Website string `json:"website,omitempty"`
}

// Matches reports whether id is the provider's current ID or one in its History.
func (p ProviderInfo) Matches(id string) bool {
	if id == p.ID {
		return true
	}
	_, ok := p.Alias(id)
	return ok
}

// Alias returns the newest History entry with the given old id, false if the id
// is the current one or unknown.
func (p ProviderInfo) Alias(id string) (ProviderAlias, bool) {
	if id == p.ID {
		return ProviderAlias{}, false
	}
	for _, alias := range p.History {
		if alias.ID == id {
			return alias, true
		}
	}
	return ProviderAlias{}, false
}

// FindLoader finds the loader of the provider with the given id, current or old.
//
// Current ids win over old ones (a new provider may reuse an old id). If the id is an
// old one, the matching History entry is returned too, so callers can warn about it.
func FindLoader(loaders []ProviderLoader, id string) (ProviderLoader, *ProviderAlias, bool) {
	for _, loader := range loaders {
		if loader.Info().ID == id {
			return loader, nil, true
		}
	}
	for _, loader := range loaders {
		if alias, ok := loader.Info().Alias(id); ok {
			return loader, &alias, true
		}
	}
	return nil, nil, false
}

// Validate checks if the ProviderInfo is valid.
// This means that ID and Name are non-empty, Version is a valid semver,
// Icon and every Mirror are absolute http(s) urls, every History entry has an ID and every
// Setting is valid (see ProviderSetting.Validate) with a unique Key.
func (p ProviderInfo) Validate() error {
	if p.ID == "" {
		return errors.New("empty id")
	}

	if p.Name == "" {
		return errors.New("empty name")
	}

	// according to the semver specification,
	// versions should not have "v" prefix. E.g. v0.1.0 isn't a valid semver,
	// however, for some bizarre reason, Go semver package requires this prefix.
	if !semver.IsValid("v" + p.Version) {
		return fmt.Errorf("invalid semver %q", p.Version)
	}

	if p.Icon != "" && !isHTTPURL(p.Icon) {
		return fmt.Errorf("invalid icon %q", p.Icon)
	}

	for _, mirror := range p.Mirrors {
		if !isHTTPURL(mirror) {
			return fmt.Errorf("invalid mirror %q", mirror)
		}
	}

	for i, alias := range p.History {
		if alias.ID == "" {
			return fmt.Errorf("history entry %d: empty id", i)
		}
	}

	keys := make(map[string]bool, len(p.Settings))
	for _, setting := range p.Settings {
		if err := setting.Validate(); err != nil {
			return err
		}
		if keys[setting.Key] {
			return fmt.Errorf("duplicate setting %q", setting.Key)
		}
		keys[setting.Key] = true
	}

	return nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// ProviderLoader gives information about provider without loading it first.
type ProviderLoader interface {
	fmt.Stringer

	// Info information about Provider.
	Info() ProviderInfo

	// Load loads the Provider.
	Load(ctx context.Context) (Provider, error)
}

// Provider exposes methods for searching mangas, getting chapters, pages and images.
type Provider interface {
	fmt.Stringer
	io.Closer

	// Info information about Provider.
	Info() ProviderInfo

	// SetLogger sets logger to use for this provider.
	SetLogger(*logger.Logger)

	// SearchMangas searches for mangas with the given query.
	//
	// Implementation should utilize given logger.
	SearchMangas(
		ctx context.Context,
		query string,
	) ([]mangadata.Manga, error)

	// MangaVolumes gets volumes of the manga.
	//
	// Implementation should utilize given logger.
	MangaVolumes(
		ctx context.Context,
		manga mangadata.Manga,
	) ([]mangadata.Volume, error)

	// VolumeChapters gets chapters of the given volume.
	//
	// Implementation should utilize given logger.
	VolumeChapters(
		ctx context.Context,
		volume mangadata.Volume,
	) ([]mangadata.Chapter, error)

	// ChapterPages gets pages of the given chapter.
	//
	// Implementation should utilize given logger
	ChapterPages(
		ctx context.Context,
		chapter mangadata.Chapter,
	) ([]mangadata.Page, error)

	// GetPageImage gets raw image contents of the given page.
	//
	// Implementation should utilize given logger.
	GetPageImage(
		ctx context.Context,
		page mangadata.Page,
	) ([]byte, error)
}

// MangaByIDProvider is an optional interface for providers that can get a manga by its id
// (mangadata.MangaInfo.ID) without a search.
type MangaByIDProvider interface {
	// MangaByID gets the manga with the given id, the same manga a search would return.
	//
	// found is false, with a nil error, when there is no such manga.
	MangaByID(ctx context.Context, id string) (manga mangadata.Manga, found bool, err error)
}

// MangaIDByChapterURLProvider is an optional interface for providers that can tell which manga
// a chapter belongs to from the chapter's URL (mangadata.ChapterInfo.URL) alone.
type MangaIDByChapterURLProvider interface {
	// MangaIDByChapterURL gets the id (mangadata.MangaInfo.ID) of the manga the chapter at the
	// URL belongs to, as the site has it now.
	//
	// found is false, with a nil error, when the site has no such chapter.
	MangaIDByChapterURL(ctx context.Context, chapterURL string) (mangaID string, found bool, err error)
}

// MangaIDsByChapterURLsProvider is an optional interface for providers that can tell which manga
// many chapters belong to from their URLs (mangadata.ChapterInfo.URL) in a few requests,
// instead of one per chapter (MangaIDByChapterURLProvider).
type MangaIDsByChapterURLsProvider interface {
	// MangaIDsByChapterURLs gets the id (mangadata.MangaInfo.ID) of the manga each chapter at the
	// URLs belongs to, as the site has it now, by URL as given: the site has no chapter at
	// the URLs missing from it.
	//
	// On error ids holds what was found before it.
	MangaIDsByChapterURLs(ctx context.Context, chapterURLs []string) (ids map[string]string, err error)
}

// ChapterURLsByMangaIDProvider is an optional interface for providers that can list every
// chapter URL a manga has on the site in one go, for matching chapters to their manga
// without asking the site about each chapter.
type ChapterURLsByMangaIDProvider interface {
	// ChapterURLsByMangaID gets the URL of every chapter the site has for the manga with the
	// given id (mangadata.MangaInfo.ID), regardless of the user's language, group or
	// availability filters, in the same form as the provider's mangadata.ChapterInfo.URL.
	//
	// The list may be partial when the site doesn't show every chapter at once.
	ChapterURLsByMangaID(ctx context.Context, mangaID string) ([]string, error)
}

// MangaIDsByTitleProvider is an optional interface for providers that can name the site's
// mangas a title could be from a listing of the site's titles, without loading each
// manga, e.g. to find a library manga's chapters on the site by its title.
type MangaIDsByTitleProvider interface {
	// MangaIDsByTitle gets the ids (mangadata.MangaInfo.ID) of the site's mangas whose
	// title matches, closest first, a few at most; empty when none does.
	MangaIDsByTitle(ctx context.Context, title string) ([]string, error)
}

// MangaCover is one of the covers a site has for a manga.
type MangaCover struct {
	// URL is the image's.
	URL string `json:"url"`

	// Thumbnail is the url of a smaller version, empty when the site has none.
	Thumbnail string `json:"thumbnail,omitempty"`

	// Volume it's the cover of, as the site writes it ("3", "3.5"). May be empty.
	Volume string `json:"volume,omitempty"`

	// Locale is the edition's language (ISO 639-1, maybe with a region: "ja", "pt-br"). May
	// be empty.
	Locale string `json:"locale,omitempty"`
}

// MangaCoversProvider is an optional interface for providers whose site has more covers for a
// manga than mangadata.MangaInfo.Cover, e.g. one per volume. ProviderTraits.Covers says so
// without loading the provider.
type MangaCoversProvider interface {
	// MangaCovers gets every cover the site has for the manga with the given id
	// (mangadata.MangaInfo.ID), by volume.
	MangaCovers(ctx context.Context, mangaID string) ([]MangaCover, error)
}

// MangaVolume is a volume of a manga and the numbers of its chapters, as a site lists them.
type MangaVolume struct {
	// Number is 0 for the chapters the site has in no volume.
	Number float32 `json:"number"`

	// Chapters are its chapters' numbers, in order, those the site has no pages of too.
	Chapters []float32 `json:"chapters"`

	// OtherLanguages are those of Chapters the site only has in languages other than the
	// provider's, none when it can't tell.
	OtherLanguages []float32 `json:"other_languages,omitempty"`
}

// MangaVolumeListProvider is an optional interface for providers that can tell which
// volume each chapter of a manga is in without listing the chapters themselves.
type MangaVolumeListProvider interface {
	// MangaVolumeList gets the volumes of the manga with the given id
	// (mangadata.MangaInfo.ID) with their chapters' numbers, in order. A number may be in
	// several volumes: uploaders disagree, or the numbers restart each volume.
	MangaVolumeList(ctx context.Context, mangaID string) ([]MangaVolume, error)
}

// ChapterLanguages are the languages a site has a chapter number in.
type ChapterLanguages struct {
	Number float32 `json:"number"`
	// Languages are codes as the site has them ("en", "pt-br"), sorted.
	Languages []string `json:"languages"`
}

// ChapterLanguagesProvider is an optional interface for providers that can tell which
// languages chapters are in, whatever language they're set to.
type ChapterLanguagesProvider interface {
	// ChapterLanguages gets the languages of the chapters with the given numbers of the
	// manga with the given id (mangadata.MangaInfo.ID), without those the site doesn't have.
	ChapterLanguages(ctx context.Context, mangaID string, numbers []float32) ([]ChapterLanguages, error)
}
