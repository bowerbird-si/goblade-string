package stringblade

import (
	"context"
	"maps"

	"github.com/bowerbird-si/goblade"
)

// RenderOption changes a single render.
type RenderOption func(*renderOptions)

type renderOptions struct {
	ctx             context.Context
	bypass          bool
	scope           string
	field           *string
	key             *string
	bindModel       bool
	merged, request map[string]any
	markup          map[string]string
	blade           []goblade.RenderOption
}

func renderSettings(opts []RenderOption) renderOptions {
	r := renderOptions{ctx: context.Background()}
	for _, opt := range opts {
		if opt != nil {
			opt(&r)
		}
	}
	return r
}

// WithContext propagates cancellation and context values to trusted callbacks.
func WithContext(ctx context.Context) RenderOption {
	return func(r *renderOptions) {
		if ctx != nil {
			r.ctx = ctx
		}
	}
}

// WithoutCache compiles this render without reading or updating the cache.
func WithoutCache() RenderOption { return func(r *renderOptions) { r.bypass = true } }

// WithScope isolates restricted cache entries, for example by tenant.
func WithScope(scope string) RenderOption { return func(r *renderOptions) { r.scope = scope } }

// WithField selects the field rendered by RenderDB.
func WithField(field string) RenderOption { return func(r *renderOptions) { r.field = &field } }

// WithCacheKey supplies an explicit cache key for this render.
func WithCacheKey(key string) RenderOption { return func(r *renderOptions) { r.key = &key } }

// WithModelBinding exposes data and model in trusted database renders.
// Explicit view data takes precedence over these bindings.
func WithModelBinding() RenderOption { return func(r *renderOptions) { r.bindModel = true } }

// WithMergeData provides defaults below the explicit data, like PHP's mergeData.
func WithMergeData(data map[string]any) RenderOption {
	return func(r *renderOptions) { r.merged = data }
}

// WithRequestData exposes explicit request facts under request in trusted renders.
func WithRequestData(facts map[string]any) RenderOption {
	return func(r *renderOptions) { r.request = facts }
}

// WithTrustedMarkup declares fields as already trusted HTML, like PHP's HtmlString.
// These values override plain data for the same key.
func WithTrustedMarkup(fields map[string]string) RenderOption {
	return func(r *renderOptions) { r.markup = fields }
}

// WithBladeRenderOptions forwards trusted render options such as goblade.WithFragment.
func WithBladeRenderOptions(opts ...goblade.RenderOption) RenderOption {
	return func(r *renderOptions) { r.blade = append(r.blade, opts...) }
}

func mergeData(layers ...map[string]any) map[string]any {
	out := make(map[string]any)
	for _, layer := range layers {
		maps.Copy(out, layer)
	}
	return out
}
