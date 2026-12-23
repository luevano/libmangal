package metadata

import (
	"context"
	"time"
)

// ListStatus is the status of a list entry, the same on every provider (each maps it to its
// own).
type ListStatus string

const (
	ListReading    ListStatus = "reading"
	ListCompleted  ListStatus = "completed"
	ListOnHold     ListStatus = "on_hold"
	ListDropped    ListStatus = "dropped"
	ListPlanToRead ListStatus = "plan_to_read"
	// ListRereading is reading it again after completing it.
	ListRereading ListStatus = "rereading"
)

// ListStatuses are every ListStatus, in the order lists usually show them.
var ListStatuses = []ListStatus{ListReading, ListCompleted, ListOnHold, ListDropped, ListPlanToRead, ListRereading}

// ListEntry is what ListEntrySetter sets on the user's list entry of a manga.
type ListEntry struct {
	// Progress is the number of chapters read, nil leaves it as it is.
	Progress *int
	// StartDate is when the user started reading it (only the date counts), the zero
	// time leaves it as it is.
	StartDate time.Time
	// ClearStartDate removes the start date (StartDate is ignored then).
	ClearStartDate bool
	// FinishDate is when the user finished it (only the date counts), the zero time leaves
	// it as it is.
	FinishDate time.Time
	// ClearFinishDate removes the finish date (FinishDate is ignored then).
	ClearFinishDate bool
	// Status is the entry's status, "" leaves it (a manga not in the list yet is added as
	// ListReading).
	Status ListStatus
	// Score is in the provider's own scale (see ScoreFormat), 0 removes it, nil leaves it.
	Score *int
	// Private hides the entry from others, nil leaves it. Ignored by a provider without
	// private entries (MyAnimeList).
	Private *bool
}

// ListEntrySetter is a Provider that sets the user's list entry of a manga to exact
// values, lower ones too (SetMangaProgress never lowers the progress). A manga not in the
// list yet is added as being read.
type ListEntrySetter interface {
	SetListEntry(ctx context.Context, id int, entry ListEntry) error
}

// ListEntryState is the user's list entry of a manga as ListEntryGetter reads it.
type ListEntryState struct {
	// Progress is the number of chapters read.
	Progress int
	// StartDate is when the user started reading it (a local date), the zero time for none.
	// A partial date (only the year, or year and month) has the missing parts as 1.
	StartDate time.Time
	// FinishDate is when the user finished it, as StartDate.
	FinishDate time.Time
	// Status is the provider's own status of the entry (CURRENT, reading, current, ...).
	Status string
	// ListStatus is Status as a ListStatus, "" for one it doesn't know.
	ListStatus ListStatus
	// Score is in the provider's own scale (see ScoreFormat), 0 for none.
	Score int
	// Private is true when the entry is hidden from others.
	Private bool
	// Chapters is the manga's number of chapters on the provider, 0 when unknown.
	Chapters int
}

// ListEntryGetter is a Provider that reads the user's list entry of a manga: found is
// false when the manga isn't in their list.
type ListEntryGetter interface {
	GetListEntry(ctx context.Context, id int) (entry ListEntryState, found bool, err error)
}

// ListProgressGetter is a Provider that reads the chapters read of every manga in the
// user's list at once, by the manga's id, in as few requests as its API allows.
type ListProgressGetter interface {
	GetListProgress(ctx context.Context) (map[int]int, error)
}

// ListEntryRemover is a Provider that removes the manga from the user's list (nothing to
// do when it isn't there).
type ListEntryRemover interface {
	RemoveListEntry(ctx context.Context, id int) error
}
