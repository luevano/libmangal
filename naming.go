package libmangal

import (
	"fmt"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

// NameInput is what a manga folder, volume folder or chapter file name is made from
// (ClientOptions.MangaNameOf, VolumeNameOf and ChapterNameOf): plain values, so a name can
// be made without a provider's objects, e.g. when renaming downloaded folders offline.
// Volume and Chapter are zero for a manga's name, Chapter for a volume's.
type NameInput struct {
	Provider ProviderInfo
	Manga    mangadata.MangaInfo
	// Metadata is the manga's, nil when it has none.
	Metadata metadata.Metadata
	Volume   mangadata.VolumeInfo
	Chapter  mangadata.ChapterInfo
}

// MangaNameInput is the NameInput of the provider's manga.
func MangaNameInput(provider ProviderInfo, manga mangadata.Manga) NameInput {
	return NameInput{Provider: provider, Manga: manga.Info(), Metadata: manga.Metadata()}
}

// VolumeNameInput is the NameInput of the provider's volume.
func VolumeNameInput(provider ProviderInfo, volume mangadata.Volume) NameInput {
	in := MangaNameInput(provider, volume.Manga())
	in.Volume = volume.Info()
	return in
}

// ChapterNameInput is the NameInput of the provider's chapter.
func ChapterNameInput(provider ProviderInfo, chapter mangadata.Chapter) NameInput {
	in := VolumeNameInput(provider, chapter.Volume())
	in.Chapter = chapter.Info()
	return in
}

// DefaultMangaName is DefaultClientOptions' manga folder name: the manga's title.
func DefaultMangaName(in NameInput) string {
	return SanitizeNameOS(in.Manga.Title)
}

// DefaultVolumeName is DefaultClientOptions' volume folder name, e.g. "Vol. 1.0".
func DefaultVolumeName(in NameInput) string {
	return SanitizeNameOS(fmt.Sprintf("Vol. %.1f", in.Volume.Number))
}

// DefaultChapterName is DefaultClientOptions' chapter file name, e.g. "[0001.0] Title".
func DefaultChapterName(in NameInput) string {
	return SanitizeNameOS(fmt.Sprintf("[%06.1f] %s", in.Chapter.Number, in.Chapter.Title))
}
