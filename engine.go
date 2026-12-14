package stringblade

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bowerbird-si/goblade"
)

// Option configures a trusted StringBlade engine.
type Option func(*settings)

type viewHook struct {
	pattern string
	fn      goblade.ViewHook
}

type settings struct {
	loader         goblade.Loader
	entries, bytes int
	ttl            time.Duration
	limits         Limits
	db             DBOptions
	blade          []goblade.Option
	creators       []viewHook
	composers      []viewHook
	shared         map[string]any
	strict         bool
	clock          func() time.Time
}

// WithLoader configures application views for @include and @extends.
func WithLoader(loader goblade.Loader) Option { return func(s *settings) { s.loader = loader } }

// WithCacheEntries limits retained root entries. Zero disables retention.
func WithCacheEntries(n int) Option { return func(s *settings) { s.entries = n } }

// WithCacheBytes limits retained root source bytes and cache identities.
func WithCacheBytes(n int) Option { return func(s *settings) { s.bytes = n } }

// WithDefaultTTL sets PHP's blade.secondsTemplateCacheExpires.
func WithDefaultTTL(ttl time.Duration) Option { return func(s *settings) { s.ttl = ttl } }

// WithLimits sets trusted rendering budgets.
func WithLimits(limits Limits) Option { return func(s *settings) { s.limits = limits } }

// WithDBOptions sets PHP's model_default_field and cache settings.
func WithDBOptions(db DBOptions) Option { return func(s *settings) { s.db = db } }

// WithBladeOptions installs goblade extensions such as directives, components,
// or translators. For view creator and composer hooks that should match string
// and database root templates by their logical Name(), use WithCreator and
// WithComposer instead.
func WithBladeOptions(opts ...goblade.Option) Option {
	return func(s *settings) { s.blade = append(s.blade, opts...) }
}

// WithCreator registers a view creator hook matching logical template names
// (including string and database root templates by their Name() and included views).
func WithCreator(pattern string, hook goblade.ViewHook) Option {
	return func(s *settings) { s.creators = append(s.creators, viewHook{pattern, hook}) }
}

// WithComposer registers a view composer hook matching logical template names
// (including string and database root templates by their Name() and included views).
func WithComposer(pattern string, hook goblade.ViewHook) Option {
	return func(s *settings) { s.composers = append(s.composers, viewHook{pattern, hook}) }
}

// WithShared supplies PHP-style view factory shared data. Keep nested values immutable.
func WithShared(data map[string]any) Option {
	return func(s *settings) { s.shared = mergeData(s.shared, data) }
}

// WithStrictMissingKeys causes missing variable lookups to return an error.
func WithStrictMissingKeys(strict bool) Option { return func(s *settings) { s.strict = strict } }

// WithClock sets the clock used for cache expiration.
func WithClock(clock func() time.Time) Option { return func(s *settings) { s.clock = clock } }

// StringBlade renders trusted templates. It is safe for concurrent use with
// immutable inputs and concurrency-safe loaders and registrations.
type StringBlade struct {
	s        settings
	cache    cache[*trustedProgram]
	force    atomic.Bool
	compiles atomic.Uint64
}

type trustedProgram struct {
	engine   atomic.Pointer[goblade.Engine]
	rootView atomic.Value
	mu       sync.Mutex
	ready    bool
	pending  chan struct{}
}

// New constructs a trusted renderer, the equivalent of PHP's string view factory.
func New(opts ...Option) (*StringBlade, error) {
	s := settings{entries: 256, bytes: 8 << 20, ttl: 300 * time.Second, clock: time.Now}
	for _, opt := range opts {
		if opt != nil {
			opt(&s)
		}
	}
	if s.loader == nil {
		s.loader = goblade.MemoryLoader(nil)
	}
	if s.db.DefaultField == "" {
		s.db.DefaultField = defaultField
	}
	if s.entries < 0 || s.bytes < 0 || s.ttl < 0 || s.clock == nil || !s.limits.fill() {
		return nil, &Error{Kind: ErrConfig}
	}
	if err := measure(s.shared, s.limits.DataBytes, s.limits.Depth, LimitDataBytes); err != nil {
		return nil, err
	}
	b := &StringBlade{s: s}
	b.cache.entries, b.cache.bytes = s.entries, s.bytes
	return b, nil
}

// Limits returns the renderer's effective resource budgets.
func (b *StringBlade) Limits() Limits { return b.s.limits }

// DefaultTTL returns the effective default reuse time.
func (b *StringBlade) DefaultTTL() time.Duration { return b.s.ttl }

// DBOptions returns the configured default model field and cache switch.
func (b *StringBlade) DBOptions() DBOptions { return b.s.db }

// SetForceRecompile mirrors PHP's setForceTemplateRecompile for string templates.
func (b *StringBlade) SetForceRecompile(on bool) { b.force.Store(on) }

// ForceRecompile reports whether string cache reuse is disabled.
func (b *StringBlade) ForceRecompile() bool { return b.force.Load() }

// Stats returns a snapshot of cache activity.
func (b *StringBlade) Stats() CacheStats {
	stats := b.cache.snapshot()
	stats.Compiles = b.compiles.Load()
	return stats
}

// Clear drops all retained programs.
func (b *StringBlade) Clear() { b.cache.clear() }

// Forget drops a string program stored under an explicit cache key.
func (b *StringBlade) Forget(key string) bool {
	return b.cache.forget(cacheID("string", key))
}

// ForgetTemplate drops a string program using the template's internal identity.
func (b *StringBlade) ForgetTemplate(t Template) bool {
	if len(t.Source) > b.s.limits.TemplateBytes || len(t.CacheKey) > maxKeyBytes {
		return false
	}
	return b.cache.forget(stringIdentity(t))
}

func stringIdentity(t Template) identity {
	if t.hasExplicitKey() {
		return cacheID("string", t.CacheKey)
	}
	return cacheID("string-source", t.Source)
}

// ForgetDB drops a database program by its original model identity.
// Entries rendered with WithCacheKey use a distinct keyed identity and can be
// dropped via ForgetDBKey, Clear, eviction, or replacement.
func (b *StringBlade) ForgetDB(table, field, id string) bool {
	return b.cache.forget(cacheID("db", table, field, id))
}

// ForgetDBKey drops a database program rendered with WithCacheKey(key).
func (b *StringBlade) ForgetDBKey(key, table, field, id string) bool {
	return b.cache.forget(cacheID("db-option", key, table, field, id))
}

// RenderStr renders a trusted source with PHP's default string cache options.
func (b *StringBlade) RenderStr(source string, data map[string]any, opts ...RenderOption) (string, error) {
	return b.RenderTemplate(NewTemplate(source), data, opts...)
}

type renderPlan struct {
	name, source, key, ref string
	id                     identity
	fresh                  func(time.Time) bool
	uncached, touch        bool
	ttl                    time.Duration
}

// RenderTemplate renders a trusted string view using its cache options.
func (b *StringBlade) RenderTemplate(t Template, data map[string]any, opts ...RenderOption) (string, error) {
	r := renderSettings(opts)
	plan, err := b.stringPlan(t, r)
	if err != nil {
		return "", err
	}
	return b.render(plan, data, r)
}

func (b *StringBlade) stringPlan(t Template, r renderOptions) (renderPlan, error) {
	if r.key != nil {
		t = t.WithCacheKey(*r.key)
	}
	if len(t.Source) > b.s.limits.TemplateBytes {
		return renderPlan{}, classify(&Error{Kind: ErrLimit, Limit: LimitTemplateBytes}, t.CacheKey, t.RefKey)
	}
	if len(t.CacheKey) > maxKeyBytes {
		return renderPlan{}, &Error{Kind: ErrConfig, Cause: fmt.Errorf("cache key exceeds %d bytes", maxKeyBytes)}
	}
	key := t.EffectiveCacheKey()
	ttl := b.s.ttl
	if t.TTL != nil {
		ttl = *t.TTL
	}
	if ttl < 0 {
		return renderPlan{}, &Error{Kind: ErrConfig, CacheKey: bounded(key)}
	}
	return renderPlan{
		name: t.Name(), source: t.Source, key: key, ref: t.RefKey, id: stringIdentity(t),
		uncached: ttl < time.Second || b.force.Load(), ttl: ttl,
	}, nil
}

// RenderDB renders the configured default model field, like PHP's DbView::make.
func (b *StringBlade) RenderDB(model DBTemplate, data map[string]any, opts ...RenderOption) (string, error) {
	r := renderSettings(opts)
	field := selectField(model, b.s.db.DefaultField, r.field)
	return b.renderDB(model, field, data, r)
}

// RenderDBField renders the given model field. The explicit field wins over WithField.
func (b *StringBlade) RenderDBField(model DBTemplate, field string, data map[string]any, opts ...RenderOption) (string, error) {
	return b.renderDB(model, field, data, renderSettings(opts))
}

func (b *StringBlade) renderDB(model DBTemplate, field string, data map[string]any, r renderOptions) (string, error) {
	source, err := modelSource(model, field)
	if err != nil {
		return "", err
	}
	if len(source) > b.s.limits.TemplateBytes {
		return "", &Error{Kind: ErrLimit, Limit: LimitTemplateBytes}
	}
	table, id := model.Table(), model.ID()
	name := DBCacheKey(table, field, id)
	key, identity := name, cacheID("db", table, field, id)
	if r.key != nil {
		if len(*r.key) > maxKeyBytes {
			return "", &Error{Kind: ErrConfig}
		}
		key, identity = *r.key, cacheID("db-option", *r.key, table, field, id)
	}
	at, present := model.UpdatedAt()
	if r.bindModel {
		r.merged = mergeData(map[string]any{"data": data, "model": model}, r.merged)
	}
	return b.render(renderPlan{
		name: name, source: source, key: key, id: identity, touch: true, uncached: !b.s.db.Cache,
		fresh: func(compiled time.Time) bool { return !present || at < compiled.Unix() },
	}, data, r)
}

func (b *StringBlade) render(plan renderPlan, data map[string]any, r renderOptions) (string, error) {
	var out string
	err := b.execute(plan, data, r, func(engine *goblade.Engine, rootView string, bindings map[string]any, options []goblade.RenderOption) error {
		var err error
		out, err = engine.Render(rootView, bindings, options...)
		return err
	})
	return out, classify(err, plan.key, plan.ref)
}

// RenderSections returns the sections produced by a trusted string view.
func (b *StringBlade) RenderSections(source string, data map[string]any, opts ...RenderOption) (map[string]string, error) {
	r := renderSettings(opts)
	plan, err := b.stringPlan(NewTemplate(source), r)
	if err != nil {
		return nil, err
	}
	var sections map[string]string
	err = b.execute(plan, data, r, func(engine *goblade.Engine, rootView string, bindings map[string]any, options []goblade.RenderOption) error {
		var err error
		sections, err = engine.RenderSections(rootView, bindings, options...)
		return err
	})
	return sections, classify(err, plan.key, plan.ref)
}

func (b *StringBlade) execute(plan renderPlan, data map[string]any, r renderOptions,
	run func(*goblade.Engine, string, map[string]any, []goblade.RenderOption) error,
) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	limits := b.s.limits
	// Measure input layers before copying them, including values hidden by an override.
	budget := dataBudget{remaining: limits.DataBytes, depth: min(limits.Depth, 64), kind: LimitDataBytes}
	for _, layer := range []map[string]any{b.s.shared, r.merged, data} {
		if layer != nil {
			if err := budget.walk(reflect.ValueOf(layer), 0); err != nil {
				return err
			}
		}
	}
	if r.markup != nil {
		if err := budget.walk(reflect.ValueOf(r.markup), 0); err != nil {
			return err
		}
	}
	bindings := mergeData(b.s.shared, r.merged, data)
	for name, html := range r.markup {
		bindings[name] = goblade.TrustedHTML(html)
	}
	if r.request != nil {
		if err := measure(r.request, limits.RequestBytes, limits.Depth, LimitRequestBytes); err != nil {
			return err
		}
		if _, exists := bindings["request"]; !exists {
			bindings["request"] = r.request
		}
	}
	now := b.s.clock()
	fresh := func(at time.Time) bool {
		if plan.fresh != nil {
			return plan.fresh(at)
		}
		return time.Unix(now.Unix(), 0).Sub(time.Unix(at.Unix(), 0)) < plan.ttl.Truncate(time.Second)
	}
	item := b.cache.get(plan.id, cacheID(plan.source), len(plan.source)+64, now,
		r.bypass || plan.uncached, fresh, func() *trustedProgram { return &trustedProgram{} })
	ctx := r.ctx
	var engine *goblade.Engine
	var rootView string
	if len(b.s.blade) == 0 {
		// Serialize cold compilation and finish compiling before releasing
		// waiters or executing user callbacks, avoiding cold-render reentrancy
		// deadlocks without consuming render depth or expansion budgets.
		release, entered, err := item.value.enter(ctx)
		if err != nil {
			return err
		}
		if entered {
			defer release(false)
			engine, rootView = b.ensureProgram(item.value, plan.name, plan.source)
			if err := precompileRoot(engine, rootView); err != nil {
				return err
			}
			release(true)
		} else {
			engine, rootView = b.ensureProgram(item.value, plan.name, plan.source)
		}
	} else {
		engine, rootView = b.ensureProgram(item.value, plan.name, plan.source)
	}
	options := append(r.blade, goblade.WithContext(ctx))
	err := run(engine, rootView, bindings, options)
	if err == nil && plan.touch {
		b.cache.touch(item, now)
	}
	return err
}

func (b *StringBlade) ensureProgram(p *trustedProgram, name, source string) (*goblade.Engine, string) {
	if engine := p.engine.Load(); engine != nil {
		rootView, _ := p.rootView.Load().(string)
		return engine, rootView
	}
	built, viewName := b.program(name, source)
	p.mu.Lock()
	if p.engine.Load() == nil {
		p.rootView.Store(viewName)
		p.engine.Store(built)
	}
	engine := p.engine.Load()
	rootView, _ := p.rootView.Load().(string)
	p.mu.Unlock()
	return engine, rootView
}

func precompileRoot(engine *goblade.Engine, rootView string) error {
	key, err := engine.TrustedView(rootView)
	if err != nil {
		return err
	}
	_, err = engine.SelectRegion(key, "__stringblade_precompile")
	if err == nil {
		return nil
	}
	var bladeErr *goblade.Error
	if errors.As(err, &bladeErr) && bladeErr.Kind == goblade.ErrMissingView && bladeErr.Message == "region not found" {
		return nil
	}
	return err
}

func randomRootNamespace() string {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	return "sbroot" + hex.EncodeToString(raw[:])
}

func matchesViewPattern(pattern, name string) bool {
	if pattern == name || pattern == "*" {
		return true
	}
	ok, _ := path.Match(pattern, name)
	return ok
}

func wrapHookNonRoot(rootView string, fn goblade.ViewHook) goblade.ViewHook {
	return func(ctx goblade.ViewContext) (map[string]any, error) {
		if ctx.View == rootView || fn == nil {
			return nil, nil
		}
		return fn(ctx)
	}
}

func wrapHookRoot(logicalName string, fn goblade.ViewHook) goblade.ViewHook {
	return func(ctx goblade.ViewContext) (map[string]any, error) {
		if fn == nil {
			return nil, nil
		}
		ctx.View = logicalName
		return fn(ctx)
	}
}

func (b *StringBlade) program(name, source string) (*goblade.Engine, string) {
	rootView := randomRootNamespace() + "::" + name
	var opts []goblade.Option
	for _, h := range b.s.creators {
		opts = append(opts, goblade.WithCreator(h.pattern, wrapHookNonRoot(rootView, h.fn)))
		if matchesViewPattern(h.pattern, name) {
			opts = append(opts, goblade.WithCreator(rootView, wrapHookRoot(name, h.fn)))
		}
	}
	for _, h := range b.s.composers {
		opts = append(opts, goblade.WithComposer(h.pattern, wrapHookNonRoot(rootView, h.fn)))
		if matchesViewPattern(h.pattern, name) {
			opts = append(opts, goblade.WithComposer(rootView, wrapHookRoot(name, h.fn)))
		}
	}
	opts = append(opts, b.s.blade...)
	opts = append(opts, b.s.limits.bladeOptions()...)
	opts = append(opts,
		goblade.WithRegionView(rootView),
		goblade.WithLoader(rootLoader{
			rootView: rootView,
			source:   strings.Clone(source),
			app:      boundedLoader{limit: b.s.limits.IncludedViewBytes, loader: b.s.loader},
		}),
		goblade.WithCache(8), goblade.WithStrictMissingKeys(b.s.strict),
		goblade.WithPrecompilerContext(func(src goblade.Source, _ goblade.PrecompilerContext) (string, error) {
			if src.Name == rootView {
				b.compiles.Add(1)
			}
			return src.Text, nil
		}))
	return goblade.New(opts...), rootView
}

func (p *trustedProgram) enter(ctx context.Context) (func(bool), bool, error) {
	for {
		p.mu.Lock()
		if p.ready {
			p.mu.Unlock()
			return func(bool) {}, false, nil
		}
		if wait := p.pending; wait != nil {
			p.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}
		wait := make(chan struct{})
		p.pending = wait
		p.mu.Unlock()
		var once sync.Once
		done := func(ready bool) {
			once.Do(func() {
				p.mu.Lock()
				p.ready = ready
				p.pending = nil
				close(wait)
				p.mu.Unlock()
			})
		}
		return done, true, nil
	}
}
