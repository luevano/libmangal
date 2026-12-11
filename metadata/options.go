package metadata

import (
	"sync"

	"github.com/philippgille/gokv"
)

type ProviderWithCacheOptions struct {
	// Provider is the underlying provider to which the cache is implemented on.
	//
	// Must be non-nil.
	Provider Provider

	// CacheStore returns a gokv.Store implementation for use as a cache storage.
	//
	// It will use the given provider's ID as the dbName. Each bucket is opened once by
	// NewProviderWithCache and closed by ProviderWithCache.Close, so the store must be safe
	// for concurrent use (and, if file backed, not lock out other processes).
	CacheStore func(dbName, bucketName string) (gokv.Store, error)

	// NoTitleBindings turns the title bindings off: by default every good closest match
	// is remembered as its title's id (FindClosest) and a bound title is answered with
	// it without searching (BindTitleWithID binds one by hand). For an app with bindings
	// of its own.
	NoTitleBindings bool

	// MatchScore is the lowest Match.Score used automatically (Match.Bad), read on each
	// search so it may change; GoodMatchScore when nil or not within (0, 1].
	MatchScore func() float64
}

// DefaultProviderWithCacheOptions constructs the default ProviderWithCacheOptions.
//
// Note: the Provider must be added afterwards, this (for now) only builds a default CacheStore.
//
// The default CacheStore keeps everything in memory, for as long as the process runs.
func DefaultProviderWithCacheOptions() ProviderWithCacheOptions {
	var mu sync.Mutex
	stores := map[string]memStore{}
	return ProviderWithCacheOptions{
		CacheStore: func(dbName, bucketName string) (gokv.Store, error) {
			mu.Lock()
			defer mu.Unlock()
			key := dbName + "/" + bucketName
			if _, ok := stores[key]; !ok {
				stores[key] = newMemStore()
			}
			return stores[key], nil
		},
	}
}

// ComicInfoXMLOptions tweaks ComicInfoXML generation.
type ComicInfoXMLOptions struct {
	// AddDate whether to add series release date or not.
	AddDate bool

	// AlternativeDate use other date.
	AlternativeDate *Date

	// LanguageISO of the chapters (e.g. "en"), empty to leave it out.
	LanguageISO string

	// AddVolume writes the chapter's volume number. Off by default, providers without
	// real volumes (most scrapers) put every chapter in volume 1.
	AddVolume bool

	// NotesFooter is written on its own lines after the line libmangal ends the Notes
	// with (e.g. the app's name and version), empty to write none. ReadComicInfoXML
	// gives it back as ComicInfoXML.NotesFooter.
	NotesFooter string
}

// DefaultComicInfoOptions constructs default ComicInfoXMLOptions.
func DefaultComicInfoOptions() ComicInfoXMLOptions {
	return ComicInfoXMLOptions{
		AddDate: true,
	}
}
