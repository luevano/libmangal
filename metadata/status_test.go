package metadata

import "testing"

func TestStatusFromWord(t *testing.T) {
	for word, want := range map[string]Status{
		"Ongoing": StatusReleasing, "RELEASING": StatusReleasing, "completed": StatusFinished,
		"On-Hiatus": StatusHiatus, "on hold": StatusHiatus, "Dropped": StatusCancelled, "canceled": StatusCancelled,
		"NOT_YET_RELEASED": StatusNotYetReleased, "coming  soon": StatusNotYetReleased,
		"": StatusUnknown, "weekly": StatusUnknown,
	} {
		if got := StatusFromWord(word); got != want || !got.Valid() {
			t.Errorf("%q: %q, want %q", word, got, want)
		}
	}
	if Status("ongoing").Valid() || StatusNotYetReleased.Label() != "not yet released" {
		t.Error("Valid or Label")
	}
}
