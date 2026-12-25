package adapter

import "context"

// lx: SPEC 207 — a box is built either to run or only to check the config. A
// check reports every error; a start may keep the box alive around a broken
// node that did not stop it before.

type configCheckKey struct{}

// ContextWithConfigCheck marks the context of a box built only to check the
// config.
func ContextWithConfigCheck(ctx context.Context) context.Context {
	return context.WithValue(ctx, configCheckKey{}, true)
}

// IsConfigCheck reports whether the box is built only to check the config.
func IsConfigCheck(ctx context.Context) bool {
	return ctx.Value(configCheckKey{}) != nil
}
