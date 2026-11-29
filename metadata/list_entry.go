package metadata

import (
	"context"
	"time"
)

// ListEntry is what ListEntrySetter sets on the user's list entry of a manga.
type ListEntry struct {
	// Progress is the number of chapters read, nil leaves it as it is.
	Progress *int
	// StartDate is when the user started reading it (only the date counts), the zero
	// time leaves it as it is.
	StartDate time.Time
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
	// Status is the provider's own status of the entry (CURRENT, reading, current, ...).
	Status string
}

// ListEntryGetter is a Provider that reads the user's list entry of a manga: found is
// false when the manga isn't in their list.
type ListEntryGetter interface {
	GetListEntry(ctx context.Context, id int) (entry ListEntryState, found bool, err error)
}
