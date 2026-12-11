// Package progress carries a status reporter in a context, so long work (requests,
// rate-limit waits, pagination) can say what it's doing without printing anything.
package progress

import (
	"context"
	"fmt"
)

// Status is what some work is doing now.
type Status struct {
	// Source is who reports it, e.g. a provider id, may be empty.
	Source string
	// Message says what's being done, e.g. "AniList rate limited, retrying in 58s".
	Message string
	// Done and Total count the steps (e.g. request 3 of 7), Total is 0 when there's no count.
	Done, Total int
	// Item is what the step is on (e.g. a manga title), may be empty.
	Item string
	// Minor is a routine step (e.g. the next page of results): worth showing while it
	// happens, not worth a log line. Counted steps (Total > 0) are minor too, see IsMinor.
	Minor bool
	// Challenge is a step past a Cloudflare challenge (FlareSolverr or a headless browser
	// solving it): the site answers, but only through it.
	Challenge bool
}

// IsMinor is true for a routine step: Minor, or counted.
func (s Status) IsMinor() bool {
	return s.Minor || s.Total > 0
}

// String is the message, followed by the count and the item when there are.
func (s Status) String() string {
	msg := s.Message
	if s.Total > 0 {
		msg = fmt.Sprintf("%s %d/%d", msg, s.Done, s.Total)
	}
	if s.Item != "" {
		msg += " (" + s.Item + ")"
	}
	return msg
}

type reporterKey struct{}

// WithReporter returns a context whose Report calls go to report. It may be called from
// several goroutines at once.
func WithReporter(ctx context.Context, report func(Status)) context.Context {
	return context.WithValue(ctx, reporterKey{}, report)
}

// Report sends the status to the reporter of ctx, if any.
func Report(ctx context.Context, status Status) {
	if report, ok := ctx.Value(reporterKey{}).(func(Status)); ok && report != nil {
		report(status)
	}
}
