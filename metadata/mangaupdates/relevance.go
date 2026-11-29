package mangaupdates

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agnivade/levenshtein"
	"golang.org/x/text/unicode/norm"
)

// relevanceGap: search results scoring this much less than the best one are left out.
// MangaUpdates' search is fuzzy: "Frieren" also gets "Liezen no Sakura" and series with
// "quieren" or "fliehen" in a translated title.
const relevanceGap = 0.2

// byRelevance sorts the results by how well their title or hit title matches the query,
// best first (then the closest whole title, then the API's order), and drops the ones far
// below the best.
func byRelevance(query string, metas []*Manga) []*Manga {
	queryWords := words(query)
	if len(queryWords) == 0 || len(metas) == 0 {
		return metas
	}
	scores := make(map[*Manga]score, len(metas))
	for _, m := range metas {
		title, hit := relevance(queryWords, m.SeriesTitle), relevance(queryWords, m.HitTitle)
		scores[m] = score{max(title.words, hit.words), max(title.whole, hit.whole)}
	}
	metas = slices.Clone(metas)
	slices.SortStableFunc(metas, func(a, b *Manga) int {
		return cmp.Or(cmp.Compare(scores[b].words, scores[a].words), cmp.Compare(scores[b].whole, scores[a].whole))
	})
	best := scores[metas[0]].words
	return slices.DeleteFunc(metas, func(m *Manga) bool { return scores[m].words < best-relevanceGap })
}

// score of a title, from 0 to 1: words is how close each query word is to a word of the
// title, on average, or whole when that's more ("kaguyasama" for "Kaguya-sama"); whole is
// how close the whole title is.
type score struct{ words, whole float64 }

func relevance(queryWords []string, title string) (r score) {
	titleWords := words(title)
	if len(titleWords) == 0 {
		return r
	}
	for _, q := range queryWords {
		best := 0.0
		for _, w := range titleWords {
			best = max(best, similarity(q, w))
		}
		r.words += best
	}
	r.whole = similarity(strings.Join(queryWords, ""), strings.Join(titleWords, ""))
	r.words = max(r.words/float64(len(queryWords)), r.whole)
	return r
}

// words of s, lowercased letters and digits in their compatibility form.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(norm.NFKC.String(s)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// similarity is 1 minus the edit distance relative to the longer string.
func similarity(a, b string) float64 {
	longest := max(utf8.RuneCountInString(a), utf8.RuneCountInString(b))
	if longest == 0 {
		return 0
	}
	return 1 - float64(levenshtein.ComputeDistance(a, b))/float64(longest)
}
