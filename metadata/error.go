package metadata

import (
	"errors"

	"github.com/luevano/libmangal/netutil"
)

// Errors to check with errors.Is, the metadata providers' errors match them when it applies.
//
// ErrNotFound and ErrRateLimited are netutil's (and libmangal's) sentinels.
var (
	ErrNotFound     = netutil.ErrNotFound
	ErrRateLimited  = netutil.ErrRateLimited
	ErrUnauthorized = errors.New("unauthorized")
	// ErrRejected: The site refused the request itself (a 4xx other than unauthorized, a
	// timeout or a rate limit: e.g. no such manga, an invalid value): sending it again
	// won't help.
	ErrRejected = errors.New("rejected")
	// ErrTitleBindingsOff: BindTitleWithID on a provider with NoTitleBindings.
	ErrTitleBindingsOff = errors.New("title bindings are off")
)

// Rejected is true for a status that is ErrRejected (unauthorized aside, which the
// caller checks).
func Rejected(status int) bool {
	return status >= 400 && status < 500 && status != 401 && status != 408 && status != 429
}
