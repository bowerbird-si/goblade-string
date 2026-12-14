// Package laravel registers string and database Blade renderers for Laravel for Go.
package laravel

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/goblade-string"
	blade "github.com/bowerbird-si/goblade/laravel"
	framework "go.laravel.com"
	"go.laravel.com/web"
)

// Option configures the app's string renderers.
type Option func(*registration)

// WithOptions passes settings to the trusted renderer.
func WithOptions(opts ...stringblade.Option) Option {
	return func(r *registration) { r.trusted = append(r.trusted, opts...) }
}

// WithRestricted registers a separate restricted renderer for the app.
func WithRestricted(opts ...stringblade.RestrictedOption) Option {
	return func(r *registration) { r.enableRestricted = true; r.restricted = append(r.restricted, opts...) }
}

// Package provides the equivalent of the PHP packages' service providers.
func Package(opts ...Option) framework.Package {
	r := registration{}
	for _, opt := range opts {
		if opt != nil {
			opt(&r)
		}
	}
	return r
}

type registration struct {
	trusted          []stringblade.Option
	restricted       []stringblade.RestrictedOption
	enableRestricted bool
}

type services struct {
	once       sync.Once
	blade      *stringblade.StringBlade
	restricted *stringblade.RestrictedBlade
	err        error
	options    []stringblade.Option
	loader     goblade.Loader
}

// CacheTimeout parses STRING_BLADE_CACHE_TIMEOUT with PHP's 300-second default.
func CacheTimeout(value string) time.Duration {
	const second = time.Second
	n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil || n > uint64((1<<63-1)/second) {
		return 300 * second
	}
	return time.Duration(n) * second
}

func (r registration) Register(app *framework.Registrar) error {
	cfg := app.Config().App
	s := &services{
		loader:  goblade.DirLoader(filepath.Join(cfg.BasePath, blade.DefaultRoot), cfg.Debug),
		options: append([]stringblade.Option{stringblade.WithDefaultTTL(CacheTimeout(app.Env().String("STRING_BLADE_CACHE_TIMEOUT", "")))}, slices.Clone(r.trusted)...),
	}
	if _, err := stringblade.New(s.options...); err != nil {
		return err
	}
	if r.enableRestricted {
		var err error
		s.restricted, err = stringblade.NewRestricted(r.restricted...)
		if err != nil {
			return err
		}
	}
	app.Services(s)
	return nil
}

func installed(ctx context.Context) (s *services, err error) {
	defer func() {
		if recover() != nil {
			s = nil
			err = fmt.Errorf("stringblade: install laravel.Package in the application")
		}
	}()
	s = framework.ServicesOf[*services](ctx)
	if s == nil {
		return nil, fmt.Errorf("stringblade: install laravel.Package in the application")
	}
	return s, nil
}

// FromContext resolves the app's shared renderer. When goblade's Laravel
// package is installed, string templates can use its application view loader.
func FromContext(ctx context.Context) (*stringblade.StringBlade, error) {
	s, err := installed(ctx)
	if err != nil {
		return nil, err
	}
	s.once.Do(func() {
		loader := s.loader
		if env, err := blade.Environment(ctx); err == nil {
			loader = env.Loader()
		}
		options := append([]stringblade.Option{stringblade.WithLoader(loader)}, s.options...)
		s.blade, s.err = stringblade.New(options...)
	})
	return s.blade, s.err
}

// RestrictedFromContext resolves the app's opt-in restricted renderer.
func RestrictedFromContext(ctx context.Context) (*stringblade.RestrictedBlade, error) {
	s, err := installed(ctx)
	if err != nil {
		return nil, err
	}
	if s.restricted == nil {
		return nil, fmt.Errorf("stringblade: enable laravel.WithRestricted")
	}
	return s.restricted, nil
}

// Render renders a trusted string with the application renderer.
func Render(ctx context.Context, source string, data map[string]any, opts ...stringblade.RenderOption) (string, error) {
	engine, err := FromContext(ctx)
	if err != nil {
		return "", err
	}
	options := append(slices.Clone(opts), stringblade.WithContext(ctx))
	return engine.RenderStr(source, data, options...)
}

// View renders trusted source and returns a Laravel HTML response.
func View(ctx context.Context, source string, data map[string]any, opts ...stringblade.RenderOption) (*web.Response, error) {
	html, err := Render(ctx, source, data, opts...)
	if err != nil {
		return nil, err
	}
	return web.HTML(html), nil
}
