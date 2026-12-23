package libmangal

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/netutil"
	"github.com/spf13/afero"
)

// DefaultUserAgent of DefaultClientOptions, a current Firefox (netutil.BrowserUserAgent).
const DefaultUserAgent = netutil.BrowserUserAgent

const (
	defaultModeDir  fs.FileMode = 0o755
	defaultModeFile fs.FileMode = 0o644

	defaultConcurrentPages = 8
)

// ReadOptions configures the reader options.
type ReadOptions struct {
	// SaveAnilist will set the Anilist reading progress, needs to be logged in.
	SaveAnilist bool

	// SaveMyAnimeList will set the MyAnimeList reading progress, needs to be logged in.
	SaveMyAnimeList bool

	// SaveKitsu will set the Kitsu reading progress, needs to be logged in.
	SaveKitsu bool

	// SaveMangaUpdates will set the MangaUpdates reading progress, needs to be logged in.
	SaveMangaUpdates bool
}

// DefaultReadOptions constructs default ReadOptions.
func DefaultReadOptions() ReadOptions {
	return ReadOptions{
		SaveAnilist:     false,
		SaveMyAnimeList: false,
		SaveKitsu:       false,

		SaveMangaUpdates: false,
	}
}

// DownloadOptions configures Chapter downloading.
type DownloadOptions struct {
	// Format in which a chapter must be downloaded.
	Format Format

	// Directory is the directory where manga will be downloaded to.
	Directory string

	// CreateProviderDir will create provider directory.
	CreateProviderDir bool

	// CreateMangaDir will create manga directory.
	CreateMangaDir bool

	// ReuseMangaDir will download into the directory that already has the manga (see
	// MangaDirInfo) instead of a new one when the manga directory name changes (title
	// updates, renamed providers, name template changes). Needs CreateMangaDir.
	ReuseMangaDir bool

	// CreateVolumeDir will create volume directory.
	//
	// If CreateMangaDir is also true, volume directory
	// will be created under it.
	CreateVolumeDir bool

	// Strict means that if the metadata search fails, the metadata is invalid or if an
	// error occurs during metadata files creation, the chapter will not be written to disk.
	// Without it, a failed search is logged and the chapter is downloaded without metadata.
	//
	// Some metadata is potentially written to disk.
	Strict bool

	// SkipIfExists will skip downloading chapter if its already downloaded (exists at path).
	//
	// However, metadata will still be created if needed.
	SkipIfExists bool

	// ByVolume is for a chapter whose number restarts in each volume: only a chapter with
	// its number and volume counts as downloaded (ChapterIndex must be a
	// VolumeChapterIndex to know it elsewhere), and a file name another chapter holds gets
	// the volume (VolumeFilename) instead of being skipped or overwritten. A chapter
	// without a volume is downloaded as without it.
	ByVolume bool

	// SearchMetadata will search for metadata on the available metadata providers,
	// and use the found metadata regardless of the incoming manga metadata which
	// could result in `nil` metadata when not found.
	//
	// Search priority is always by ID (if provided as part of one of the metadata fields), then by the title.
	SearchMetadata bool

	// DownloadMangaCover or not. Will not download cover again if its already downloaded.
	DownloadMangaCover bool

	// DownloadMangaBanner or not. Will not download banner again if its already downloaded.
	DownloadMangaBanner bool

	// WriteSeriesJSON write metadata series.json file in the manga directory.
	WriteSeriesJSON bool

	// SkipSeriesJSONIfOngoing will avoid writing series.json file for ongoing series,
	// due to lack of TotalIssues metadata provided by Anilist for example.
	//
	// There are issues with _some_ parsers when the TotalIssues is zero (I see you, Komga),
	// so this is a workaround. Also this avoids checks to overwrite series.json on each chapter,
	// silly, no (if only Komga would fix that)?
	SkipSeriesJSONIfOngoing bool

	// WriteComicInfoXML write metadata ComicInfo.xml file to the .cbz archive when
	// downloading with FormatCBZ.
	WriteComicInfoXML bool

	// ComicInfoXMLOptions options to use for ComicInfo.xml when WriteComicInfoXml is true.
	ComicInfoXMLOptions metadata.ComicInfoXMLOptions

	// ImageTransformer is applied for each image for the chapter.
	//
	// E.g. grayscale effect. Nil leaves the images as they are. WebP pages come as they are:
	// Go's decoders return them as limited-range YCbCr, read as full range the blacks wash
	// out when encoded again; gen2brain/vpx's webp.Decode with Options.ToRGBA converts them
	// right.
	ImageTransformer func([]byte) ([]byte, error)

	// ImageFormat the page images are saved as (after ImageTransformer), the zero value is
	// ImageFormatOriginal. Ignored for FormatPDF (the PDF would hold them decoded again).
	// A page keeps its original bytes when it already is WebP, can't be converted, or the
	// WebP wouldn't be smaller.
	ImageFormat ImageFormat

	// ImageQuality of the ImageFormat conversion, 1 to 100, 0 is DefaultImageQuality.
	ImageQuality int

	// OnProgress, if not nil, is called as the chapter download goes: at each stage, and
	// after each page image. Calls don't overlap.
	OnProgress func(DownloadProgress)
}

// DownloadStage is a step of a chapter download.
type DownloadStage string

const (
	// DownloadStageMetadata: searching the manga's metadata (DownloadOptions.SearchMetadata).
	DownloadStageMetadata DownloadStage = "metadata"
	// DownloadStagePages: getting the chapter's list of pages.
	DownloadStagePages DownloadStage = "pages"
	// DownloadStageImages: downloading the page images, Done of Total.
	DownloadStageImages DownloadStage = "images"
	// DownloadStageSaving: writing the chapter and its metadata files.
	DownloadStageSaving DownloadStage = "saving"
)

// DownloadProgress is where a chapter download is, see DownloadOptions.OnProgress.
type DownloadProgress struct {
	Chapter mangadata.Chapter
	Stage   DownloadStage
	// Done and Total count the page images (DownloadStageImages, and Total from then on).
	Done, Total int
}

func (o DownloadOptions) progress(p DownloadProgress) {
	if o.OnProgress != nil {
		o.OnProgress(p)
	}
}

func (o DownloadOptions) validate() error {
	if !o.Format.IsAFormat() {
		return fmt.Errorf("unknown format %d", o.Format)
	}
	if !o.ImageFormat.IsAImageFormat() {
		return fmt.Errorf("unknown image format %d", o.ImageFormat)
	}
	if o.ImageQuality < 0 || o.ImageQuality > 100 {
		return fmt.Errorf("image quality %d not between 0 and 100", o.ImageQuality)
	}
	return nil
}

// DefaultDownloadOptions constructs default DownloadOptions.
func DefaultDownloadOptions() DownloadOptions {
	return DownloadOptions{
		Format:                  FormatCBZ,
		Directory:               ".",
		CreateProviderDir:       false,
		CreateMangaDir:          true,
		ReuseMangaDir:           true,
		CreateVolumeDir:         false,
		Strict:                  true,
		SkipIfExists:            true,
		SearchMetadata:          true,
		DownloadMangaCover:      false,
		DownloadMangaBanner:     false,
		WriteSeriesJSON:         false,
		SkipSeriesJSONIfOngoing: true, // Sensible default to avoid external parser issues.
		WriteComicInfoXML:       false,
		ImageTransformer: func(img []byte) ([]byte, error) {
			return img, nil
		},
		ComicInfoXMLOptions: metadata.DefaultComicInfoOptions(),
	}
}

// ClientOptions is options that client would use during its runtime.
type ClientOptions struct {
	// HTTPClient is http client that client would use for requests
	// (netutil.NewClient by default, with netutil.DefaultTimeout).
	HTTPClient *http.Client

	// UserAgent to use when making HTTP requests.
	UserAgent string

	// FS is a file system abstraction that the client will use.
	FS afero.Fs

	// ModeDir is the permission bits used for all dirs created.
	ModeDir fs.FileMode

	// ModeFile is the permission bits used for all files created.
	ModeFile fs.FileMode

	// ChapterIndex is asked whether a manga directory already has the chapter (by number,
	// in the format), so it isn't downloaded again under another name, e.g. from another
	// provider. Optional, used when DownloadOptions.SkipIfExists is set.
	ChapterIndex ChapterIndex

	// MangaDirIndex is asked for the directory of a manga before scanning the MangaDirInfo
	// files (DownloadOptions.ReuseMangaDir), and told the downloaded ones. Optional; one
	// implementing MangaDirInfoIndex also adds to the MangaDirInfo a download writes.
	MangaDirIndex MangaDirIndex

	// ConcurrentPages is how many pages of a chapter are downloaded at the same time.
	// Zero or less means no limit.
	ConcurrentPages int

	// ProviderName determines the provider directory name.
	ProviderName func(
		provider ProviderInfo,
	) string

	// MangaName determines the manga directory name.
	MangaName func(
		provider ProviderInfo,
		manga mangadata.Manga,
	) string

	// VolumeName determines the volume directory name.
	// E.g. "Vol. 1" or "Volume 1"
	VolumeName func(
		provider ProviderInfo,
		volume mangadata.Volume,
	) string

	// ChapterName determines the chapter file name.
	// E.g. "[001] chapter 1" or "Chainsaw Man - Ch. 1"
	ChapterName func(
		provider ProviderInfo,
		chapter mangadata.Chapter,
	) string

	// MangaNameOf, VolumeNameOf and ChapterNameOf, when set, are used instead of
	// MangaName, VolumeName and ChapterName: they name from plain values (NameInput).
	MangaNameOf, VolumeNameOf, ChapterNameOf func(NameInput) string
}

func (o ClientOptions) validate() error {
	switch {
	case o.HTTPClient == nil:
		return errors.New("nil HTTPClient")
	case o.FS == nil:
		return errors.New("nil FS")
	case o.ProviderName == nil, o.MangaName == nil && o.MangaNameOf == nil, o.VolumeName == nil && o.VolumeNameOf == nil, o.ChapterName == nil && o.ChapterNameOf == nil:
		return errors.New("nil ProviderName, MangaName, VolumeName or ChapterName")
	}
	return nil
}

// DefaultClientOptions constructs default ClientOptions, with default Anilist options as well.
func DefaultClientOptions() ClientOptions {
	return ClientOptions{
		HTTPClient:      netutil.NewClient(),
		UserAgent:       DefaultUserAgent,
		ModeDir:         defaultModeDir,
		ModeFile:        defaultModeFile,
		FS:              afero.NewOsFs(),
		ConcurrentPages: defaultConcurrentPages,
		ProviderName: func(provider ProviderInfo) string {
			return SanitizeNameOS(provider.Name)
		},
		MangaName: func(provider ProviderInfo, manga mangadata.Manga) string {
			return DefaultMangaName(MangaNameInput(provider, manga))
		},
		VolumeName: func(provider ProviderInfo, volume mangadata.Volume) string {
			return DefaultVolumeName(VolumeNameInput(provider, volume))
		},
		ChapterName: func(provider ProviderInfo, chapter mangadata.Chapter) string {
			return DefaultChapterName(ChapterNameInput(provider, chapter))
		},
	}
}
