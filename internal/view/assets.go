// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import "context"

// AssetResolver maps a root-relative static asset path (e.g. "/styles.css")
// to its cache-busted URL (e.g. "/styles.css?v=a1b2c3d4e5f6").
type AssetResolver func(path string) string

type assetResolverKey struct{}

// WithAssetResolver attaches an AssetResolver to ctx so Layout and child
// components emit versioned static asset URLs without threading the manifest
// through every component signature.
func WithAssetResolver(ctx context.Context, fn AssetResolver) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, assetResolverKey{}, fn)
}

// assetURL resolves path through the context's AssetResolver when present,
// falling back to path verbatim for standalone component rendering and tests.
func assetURL(ctx context.Context, path string) string {
	if fn, ok := ctx.Value(assetResolverKey{}).(AssetResolver); ok && fn != nil {
		return fn(path)
	}
	return path
}
