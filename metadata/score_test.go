package metadata

import "testing"

func TestScoreFormat(t *testing.T) {
	tests := []struct {
		format ScoreFormat
		n      int // choices, NoScore included
		raw    int
		label  string
	}{
		{ScoreAnilist100, 101, 73, "73"},
		{ScoreAnilist10, 11, 70, "7"},
		{ScoreAnilist10, 11, 73, "7"},
		{ScoreAnilist10Decimal, 101, 75, "7.5"},
		{ScoreAnilist5, 6, 70, "4 ★"},
		{ScoreAnilist5, 6, 3, "1 ★"},
		{ScoreAnilist3, 4, 60, ":|"},
		{ScoreKitsuSimple, 5, 14, "good"},
		{ScoreKitsuRegular, 11, 7, "1.5 ★"},
		{ScoreKitsuAdvanced, 20, 15, "7.5"},
		{ScoreMyAnimeList, 11, 8, "8"},
		{ScoreMyAnimeList, 11, 0, NoScore},
	}
	for _, tt := range tests {
		if got := len(tt.format.Scores()); got != tt.n {
			t.Errorf("%s: %d choices, want %d", tt.format, got, tt.n)
		}
		if got := tt.format.Label(tt.raw); got != tt.label {
			t.Errorf("%s: label of %d is %q, want %q", tt.format, tt.raw, got, tt.label)
		}
		for _, s := range tt.format.Scores() {
			if raw, err := tt.format.Parse(s.Label); err != nil || raw != s.Raw {
				t.Errorf("%s: parse %q: %d %v, want %d", tt.format, s.Label, raw, err, s.Raw)
			}
		}
	}
	if raw, err := ScoreAnilist5.Parse("3"); err != nil || raw != 50 {
		t.Errorf("3 stars: %d %v", raw, err)
	}
	if _, err := ScoreAnilist3.Parse("7"); err == nil {
		t.Error("parse a missing choice: no error")
	}
	if ScoreFormat("").Scores() != nil || ScoreFormat("").Label(42) != "42" {
		t.Error("unknown format")
	}
}
