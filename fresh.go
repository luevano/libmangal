package libmangal

import (
	"context"

	"github.com/luevano/libmangal/internal/fresh"
)

// Fresh returns a context under which providers skip their cached answers and ask the
// site again, still caching what it answers (so the cached copy is replaced).
func Fresh(ctx context.Context) context.Context {
	return fresh.With(ctx)
}

// IsFresh reports whether the context was made by Fresh.
func IsFresh(ctx context.Context) bool {
	return fresh.Is(ctx)
}
