package metadata

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ScoreFormat is how a user scores mangas on a provider: the choices shown and the
// provider's own scale behind them (the raw score, what ListEntry and ListEntryState hold).
type ScoreFormat string

const (
	// AniList's formats, the user's mediaListOptions.scoreFormat; raw 0-100 (POINT_100).
	ScoreAnilist100       ScoreFormat = "anilist/POINT_100"
	ScoreAnilist10        ScoreFormat = "anilist/POINT_10"
	ScoreAnilist10Decimal ScoreFormat = "anilist/POINT_10_DECIMAL"
	ScoreAnilist5         ScoreFormat = "anilist/POINT_5"
	ScoreAnilist3         ScoreFormat = "anilist/POINT_3"
	// Kitsu's rating systems, the user's ratingSystem; raw ratingTwenty 2-20.
	ScoreKitsuSimple   ScoreFormat = "kitsu/simple"
	ScoreKitsuRegular  ScoreFormat = "kitsu/regular"
	ScoreKitsuAdvanced ScoreFormat = "kitsu/advanced"
	// ScoreMyAnimeList is MyAnimeList's only one, raw 1-10.
	ScoreMyAnimeList ScoreFormat = "myanimelist"
	// ScoreMangaUpdates is MangaUpdates' only one, 1.0 to 10.0; raw 10-100.
	ScoreMangaUpdates ScoreFormat = "mangaupdates"
)

// ScoreChoice is a choice of a ScoreFormat.
type ScoreChoice struct {
	Raw   int    `json:"raw"`
	Label string `json:"label"`
}

// NoScore is the label of the raw score 0 (no score).
const NoScore = "-"

// ScoreFormatter is a User that knows their ScoreFormat on the provider.
type ScoreFormatter interface {
	ScoreFormat() ScoreFormat
}

// Scores are the format's choices, NoScore (raw 0) first; none for an unknown format.
func (f ScoreFormat) Scores() []ScoreChoice {
	scores := []ScoreChoice{{0, NoScore}}
	add := func(from, to, step int, label func(raw int) string) {
		for raw := from; raw <= to; raw += step {
			scores = append(scores, ScoreChoice{raw, label(raw)})
		}
	}
	decimal := func(div float64) func(int) string {
		return func(raw int) string { return strconv.FormatFloat(float64(raw)/div, 'f', -1, 64) }
	}
	switch f {
	case ScoreAnilist100:
		add(1, 100, 1, strconv.Itoa)
	case ScoreAnilist10:
		add(10, 100, 10, decimal(10))
	case ScoreAnilist10Decimal:
		add(1, 100, 1, func(raw int) string { return strconv.FormatFloat(float64(raw)/10, 'f', 1, 64) })
	case ScoreAnilist5:
		add(10, 90, 20, func(raw int) string { return strconv.Itoa((raw+10)/20) + " ★" })
	case ScoreAnilist3:
		scores = append(scores, ScoreChoice{35, ":("}, ScoreChoice{60, ":|"}, ScoreChoice{85, ":)"})
	case ScoreKitsuSimple:
		scores = append(scores, ScoreChoice{2, "awful"}, ScoreChoice{8, "meh"}, ScoreChoice{14, "good"}, ScoreChoice{20, "great"})
	case ScoreKitsuRegular:
		add(2, 20, 2, func(raw int) string { return decimal(4)(raw) + " ★" })
	case ScoreKitsuAdvanced:
		add(2, 20, 1, decimal(2))
	case ScoreMyAnimeList:
		add(1, 10, 1, strconv.Itoa)
	case ScoreMangaUpdates:
		add(10, 100, 1, func(raw int) string { return strconv.FormatFloat(float64(raw)/10, 'f', 1, 64) })
	default:
		return nil
	}
	return scores
}

// Label is the raw score's choice: the nearest one (a score is never shown as NoScore),
// the number itself for an unknown format.
func (f ScoreFormat) Label(raw int) string {
	return f.Nearest(raw).Label
}

// Nearest is the choice nearest the raw score (a score is never NoScore), the raw score
// itself for an unknown format.
func (f ScoreFormat) Nearest(raw int) ScoreChoice {
	scores := f.Scores()
	if scores == nil {
		return ScoreChoice{raw, strconv.Itoa(raw)}
	}
	if raw <= 0 {
		return scores[0]
	}
	best := scores[1]
	for _, s := range scores[2:] {
		if math.Abs(float64(s.Raw-raw)) < math.Abs(float64(best.Raw-raw)) {
			best = s
		}
	}
	return best
}

// Parse is the raw score of a choice's label (its " ★" optional), "", "0" and NoScore
// being 0; a raw number for an unknown format.
func (f ScoreFormat) Parse(label string) (int, error) {
	label = strings.TrimSpace(label)
	scores := f.Scores()
	if scores == nil {
		return strconv.Atoi(label)
	}
	if label == "" || label == "0" {
		return 0, nil
	}
	labels := make([]string, 0, len(scores))
	for _, s := range scores {
		if label == s.Label || label == strings.TrimSuffix(s.Label, " ★") {
			return s.Raw, nil
		}
		labels = append(labels, s.Label)
	}
	return 0, fmt.Errorf("score %q isn't one of %s", label, strings.Join(labels, ", "))
}
