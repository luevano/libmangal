package libmangal

import "context"

type freshKey struct{}

// Fresh returns a context under which providers skip their cached answers and ask the
// site again, still caching what it answers (so the cached copy is replaced).
func Fresh(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshKey{}, true)
}

// IsFresh reports whether the context was made by Fresh.
func IsFresh(ctx context.Context) bool {
	fresh, _ := ctx.Value(freshKey{}).(bool)
	return fresh
}
