package libmangal

import "github.com/philippgille/gokv"

// CacheKind is the kind of answer a provider caches. A provider opens one store per kind it
// keeps, with the kind as the bucket name (see CacheStoreFunc), so the app can keep each kind
// apart (its own table, its own expiry) without knowing the provider.
type CacheKind string

const (
	// CacheSearches is search results, by query.
	CacheSearches CacheKind = "searches"
	// CacheMangas is mangas, by manga id.
	CacheMangas CacheKind = "mangas"
	// CacheMetadata is the metadata of mangas, by manga id.
	CacheMetadata CacheKind = "metadata"
	// CacheVolumes is the volumes of mangas.
	CacheVolumes CacheKind = "volumes"
	// CacheChapters is the chapters of volumes.
	CacheChapters CacheKind = "chapters"
	// CacheChapterManga is the manga id of chapters, by chapter url.
	CacheChapterManga CacheKind = "chapter-manga"
	// CacheMirrors is the mirror that last worked, short-lived.
	CacheMirrors CacheKind = "mirrors"
	// CacheHTTP is http responses.
	CacheHTTP CacheKind = "http"
	// CacheOther is anything else a provider keeps.
	CacheOther CacheKind = "other"
)

// CacheStoreFunc opens the cache store of an owner (a provider id) and bucket (a CacheKind).
type CacheStoreFunc func(owner, bucket string) (gokv.Store, error)
