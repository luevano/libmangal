package metadata

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SiteCodes are the metadata sites' id codes. A folder name's tag is "[<code>id-<id>]" for a
// site's id ("[alid-30013]") and "[<code>-<id>]" for a provider's, its code the provider's id
// without its bundle's prefix ("[mangaplus-100310]"). A new site gets a code here that no
// provider has (TestSiteCodesUnique).
var SiteCodes = []IDCode{IDCodeAnilist, IDCodeMyAnimeList, IDCodeKitsu, IDCodeMangaUpdates, IDCodeAnimePlanet}

var siteSources = map[IDCode]IDSource{
	IDCodeAnilist:      IDSourceAnilist,
	IDCodeMyAnimeList:  IDSourceMyAnimeList,
	IDCodeKitsu:        IDSourceKitsu,
	IDCodeMangaUpdates: IDSourceMangaUpdates,
	IDCodeAnimePlanet:  IDSourceAnimePlanet,
}

var (
	// a provider's code: lowercase letters and digits, no dash (the tag's separator)
	tagCode = regexp.MustCompile(`^[a-z0-9]+$`)
	// an id in a name: no path or bracket characters
	tagRaw = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)
	tagRe  = regexp.MustCompile(`\[([a-z0-9]+)-([A-Za-z0-9._~-]+)\]`)
)

// Name is a manga's short representation, every Metadata's String: "Title (Year)", then
// its id's tag when it has one ("One Piece (1997) [alid-30013]").
func Name(title string, year int, id ID) string {
	name := title + " (" + strconv.Itoa(year) + ")"
	if tag := id.Tag(); tag != "" {
		return name + " " + tag
	}
	return name
}

// NameOf is the metadata's Name, what every Metadata's String returns. Folder names use it
// rather than String, which is also the display and log string.
func NameOf(m Metadata) string {
	return Name(m.Title(), m.StartDate().Year, m.ID())
}

// IsSiteCode is true for a metadata site's code (SiteCodes).
func IsSiteCode(code IDCode) bool {
	return slices.Contains(SiteCodes, code)
}

// Tag is the id's tag in a folder name: "[alid-30013]" for a site's, "[mangaplus-100310]"
// for a provider's; a site's code makes a site's tag whatever the source. Empty when it can't
// be one: no id, an id with characters a name can't hold (a path's "/"), a source without a
// code, or a provider code that would read as a site's.
func (id ID) Tag() string {
	if id.Raw == "" || id.Raw == "0" || !tagRaw.MatchString(id.Raw) {
		return ""
	}
	// the code tells: a provider's metadata may be a site's (a Lua script's AniList data)
	if IsSiteCode(id.Code) {
		return "[" + string(id.Code) + "id-" + id.Raw + "]"
	}
	code := string(id.Code)
	if id.Source != IDSourceProvider || !tagCode.MatchString(code) {
		return ""
	}
	// "[alid-1]" would read as AniList's
	if site, ok := strings.CutSuffix(code, "id"); ok && IsSiteCode(IDCode(site)) {
		return ""
	}
	return "[" + code + "-" + id.Raw + "]"
}

// ParseTags are the ids of a name's tags (see ID.Tag), in order. A provider's tag is any
// "[<code>-<id>]", so a caller keeps only the codes of providers it knows: a title can have
// brackets of its own.
func ParseTags(name string) []ID {
	var ids []ID
	for _, m := range tagRe.FindAllStringSubmatch(name, -1) {
		code, raw := IDCode(m[1]), m[2]
		if site, ok := strings.CutSuffix(string(code), "id"); ok && IsSiteCode(IDCode(site)) {
			ids = append(ids, ID{Raw: raw, Source: siteSources[IDCode(site)], Code: IDCode(site)})
			continue
		}
		if IsSiteCode(code) {
			continue
		}
		ids = append(ids, ID{Raw: raw, Source: IDSourceProvider, Code: code})
	}
	return ids
}
