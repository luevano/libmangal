// Package fresh holds libmangal.Fresh's context key, for the packages libmangal imports.
package fresh

import "context"

type key struct{}

func With(ctx context.Context) context.Context {
	return context.WithValue(ctx, key{}, true)
}

func Is(ctx context.Context) bool {
	fresh, _ := ctx.Value(key{}).(bool)
	return fresh
}
