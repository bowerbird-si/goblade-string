package stringblade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bowerbird-si/goblade"
)

func newBlade(t testing.TB, opts ...Option) *StringBlade {
	t.Helper()
	b, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustRender(t testing.TB, want string, run func() (string, error)) {
	t.Helper()
	out, err := run()
	if out != want || err != nil {
		t.Fatalf("render=%q, %v; want %q", out, err, want)
	}
}

func TestCacheBounds(t *testing.T) {
	b := newBlade(t, WithCacheEntries(2), WithCacheBytes(140))
	for _, key := range []string{"a", "b", "a", "c"} {
		mustRender(t, "x", func() (string, error) { return b.RenderStr("x", nil, WithCacheKey(key)) })
	}
	s := b.Stats()
	if s.Entries != 2 || s.Bytes != 130 || s.Evictions != 1 || s.Hits != 1 || s.Compiles != 3 {
		t.Fatalf("stats = %+v", s)
	}
	if b.Forget("b") || !b.Forget("a") {
		t.Fatal("wrong LRU entry evicted")
	}
	long := strings.Repeat("x", 141)
	mustRender(t, long, func() (string, error) { return b.RenderStr(long, nil) })
	if b.Stats().Entries != 1 {
		t.Fatal("oversized entry was retained")
	}
	b.Clear()
	if s := b.Stats(); s.Entries != 0 || s.Bytes != 0 {
		t.Fatalf("clear: %+v", s)
	}
}

func TestCacheIdentityAndExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	b := newBlade(t, WithClock(func() time.Time { return now }), WithDBOptions(DBOptions{Cache: true}))
	a := NewTemplate("before").WithCacheKey("same").WithTTL(time.Second)
	render := func(tpl Template, opts ...RenderOption) {
		mustRender(t, tpl.Source, func() (string, error) { return b.RenderTemplate(tpl, nil, opts...) })
	}
	render(a)
	render(a)
	now = now.Add(time.Second)
	render(a)
	render(a, WithoutCache())
	render(a)
	a.Source = "after"
	render(a)
	b.SetForceRecompile(true)
	render(a)
	b.SetForceRecompile(false)
	if s := b.Stats(); s.Hits != 2 || s.Compiles != 5 {
		t.Fatalf("stats = %+v", s)
	}
	if !b.ForgetTemplate(a) {
		t.Fatal("explicit entry absent")
	}
	auto := NewTemplate("auto")
	render(auto)
	if !b.ForgetTemplate(auto) {
		t.Fatal("derived entry absent")
	}

	if DBCacheKey("a_b", "c", "d") != DBCacheKey("a", "b_c", "d") {
		t.Fatal("expected PHP display collision")
	}
	if cacheID("a_b", "c", "d") == cacheID("a", "b_c", "d") || cacheID("ab", "c") == cacheID("a", "bc") {
		t.Fatal("structured cache identity collision")
	}
	for i, model := range []fixtureModel{
		{table: "a_b", id: "d", fields: map[string]any{"c": "same"}},
		{table: "a", id: "d", fields: map[string]any{"b_c": "same"}},
	} {
		field := []string{"c", "b_c"}[i]
		mustRender(t, "same", func() (string, error) { return b.RenderDBField(model, field, nil, WithCacheKey("same")) })
	}
	if s := b.Stats(); s.Entries != 2 {
		t.Fatalf("DB identities crossed: %+v", s)
	}
}

func TestCompileContention(t *testing.T) {
	b := newBlade(t)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 64 {
		wg.Go(func() {
			<-start
			data := map[string]any{"value": i}
			got, err := b.RenderStr("item {{ value }}", data)
			if want := fmt.Sprintf("item %d", i); got != want || err != nil {
				t.Errorf("got %q, %v; want %q", got, err, want)
			}
		})
	}
	close(start)
	wg.Wait()
	if s := b.Stats(); s.Compiles != 1 || s.Hits != 63 {
		t.Fatalf("stats = %+v", s)
	}
	for range 12 {
		wg.Go(func() {
			b.Clear()
			out, err := b.RenderStr("{{ invalid", nil)
			if out != "" || !errors.Is(err, ErrCompile) {
				t.Errorf("invalid render=%q, %v", out, err)
			}
		})
	}
	wg.Wait()
}

func TestNestedPrecompiler(t *testing.T) {
	var b *StringBlade
	b = newBlade(t, WithBladeOptions(goblade.WithPrecompiler(func(source goblade.Source) (string, error) {
		if source.Text == "outer" {
			return b.RenderStr("inner", nil)
		}
		return source.Text, nil
	})))
	mustRender(t, "inner", func() (string, error) { return b.RenderStr("outer", nil) })
}

type selectableModel struct{ fixtureModel }

func (selectableModel) DefaultTemplateField() string { return "alternate" }

func TestDatabaseRendering(t *testing.T) {
	now := time.Unix(200, 0)
	b := newBlade(t, WithClock(func() time.Time { return now }), WithDBOptions(DBOptions{DefaultField: "body", Cache: true}),
		WithShared(map[string]any{"name": "shared", "site": "kept"}))
	m := fixtureModel{table: "pages", id: "7", dated: true, at: 199, fields: map[string]any{
		"body": "{{ name }}/{{ site }}", "alternate": "alternate", "binding": "{{ data.name }}/{{ model.ID() }}",
	}}
	d := map[string]any{"name": "caller"}
	for range 2 {
		mustRender(t, "caller/kept", func() (string, error) {
			return b.RenderDB(m, d, WithMergeData(map[string]any{"name": "merged"}))
		})
		now = now.Add(time.Second)
	}
	if s := b.Stats(); s.Compiles != 1 || s.Hits != 1 {
		t.Fatalf("stats=%+v", s)
	}
	m.at = now.Unix() - 1 // The successful reuse advanced the entry to this timestamp.
	mustRender(t, "caller/kept", func() (string, error) { return b.RenderDB(m, d) })
	if s := b.Stats(); s.Compiles != 2 {
		t.Fatalf("timestamp equality: %+v", s)
	}
	mustRender(t, "alternate", func() (string, error) { return b.RenderDB(selectableModel{m}, nil) })
	mustRender(t, "caller/7", func() (string, error) { return b.RenderDB(m, d, WithField("binding"), WithModelBinding()) })
	_, err := b.RenderDBField(m, "missing", nil)
	if !errors.Is(err, ErrMissingField) {
		t.Fatal(err)
	}
	if !b.ForgetDB(m.table, "body", m.id) {
		t.Fatal("DB cache entry missing")
	}
}

func TestTrustedLimits(t *testing.T) {
	b := newBlade(t, WithLoader(goblade.MemoryLoader(map[string]string{"too_big": strings.Repeat("x", 33)})),
		WithLimits(Limits{TemplateBytes: 64, IncludedViewBytes: 32, DataBytes: 24, RequestBytes: 16, OutputBytes: 24}))
	for _, tc := range []struct {
		label  string
		source string
		data   map[string]any
		opt    RenderOption
		limit  LimitKind
	}{
		{"source", strings.Repeat("x", 65), nil, nil, LimitTemplateBytes},
		{"view", "@include('too_big')", nil, nil, LimitIncludedViewBytes},
		{"data", "x", map[string]any{"x": strings.Repeat("x", 25)}, nil, LimitDataBytes},
		{"request", "x", nil, WithRequestData(map[string]any{"x": strings.Repeat("x", 17)}), LimitRequestBytes},
		{"output", strings.Repeat("x", 25), nil, nil, LimitRender},
	} {
		t.Run(tc.label, func(t *testing.T) {
			tpl := NewTemplate(tc.source).WithCacheKey("key").WithRefKey(strings.Repeat("é", 45))
			got, err := b.RenderTemplate(tpl, tc.data, tc.opt)
			var structured *Error
			if got != "" || !errors.Is(err, ErrLimit) || !errors.As(err, &structured) || structured.Limit != tc.limit ||
				structured.CacheKey != "key" || len(structured.RefKey) != 64 {
				t.Fatalf("expected labeled limit %s, got %q, %#v", tc.limit, got, err)
			}
		})
	}
	cyclic := map[string]any{}
	cyclic["loop"] = cyclic
	_, err := newBlade(t).RenderStr("x", cyclic)
	var structured *Error
	if !errors.As(err, &structured) || structured.Limit != LimitDataDepth {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = b.RenderStr("x", nil, WithContext(ctx))
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNativeExpressions(t *testing.T) {
	b := newBlade(t, WithStrictMissingKeys(true))
	mustRender(t, "18446744073709551615", func() (string, error) {
		return b.RenderStr("{{ value }}", map[string]any{"value": ^uint64(0)})
	})
	mustRender(t, "ok ", func() (string, error) {
		return b.RenderStr("@if(len(rows) > 0)ok @endif", map[string]any{"rows": []string{"hi"}})
	})
}

func TestTemplateMarkupAndOptions(t *testing.T) {
	b := newBlade(t)
	src := "{{ label }}"
	html := WithTrustedMarkup(map[string]string{"label": "<b>trusted</b>"})
	mustRender(t, "<b>trusted</b>", func() (string, error) {
		return b.RenderStr(src, map[string]any{"label": "overridden"}, html)
	})
	template := NewTemplate(src).WithCacheKey("")
	if template.EffectiveCacheKey() != "" {
		t.Fatal("explicit empty key should be preserved")
	}
	mustRender(t, "plain", func() (string, error) {
		return b.RenderTemplate(template, map[string]any{"label": "plain"})
	})
	if !b.Forget("") || !b.ForgetTemplate(NewTemplate(src)) {
		t.Fatal("the empty explicit key should be independent of the derived key")
	}
	sections, err := b.RenderSections("@section('body')content @endsection", nil, WithCacheKey("sections"))
	if err != nil || sections["body"] != "content " || !b.Forget("sections") {
		t.Fatalf("sections = %v, %v", sections, err)
	}
}

func TestRootTakesPrecedence(t *testing.T) {
	source := "root"
	name := NewTemplate(source).Name()
	b := newBlade(t, WithBladeOptions(goblade.WithPrependedLoader(goblade.MemoryLoader(map[string]string{name: "shadow"}))))
	mustRender(t, source, func() (string, error) { return b.RenderStr(source, nil) })
}

type failingLoader struct{ err error }

func (l failingLoader) Load(string) (goblade.Source, error) { return goblade.Source{}, l.err }
func (failingLoader) Exists(string) bool                    { return true }

func TestGateRegressions(t *testing.T) {
	// 1. Typed-nil DBTemplate and DBFieldSelector models must not panic.
	b := newBlade(t)
	var nilModel *fixtureModel
	var nilSelector *selectableModel
	for _, m := range []DBTemplate{nil, nilModel, nilSelector} {
		if _, err := b.RenderDB(m, nil); !errors.Is(err, ErrMissingField) {
			t.Fatalf("RenderDB(%T) = %v, want ErrMissingField", m, err)
		}
		if _, err := b.RenderDBField(m, "content", nil); !errors.Is(err, ErrMissingField) {
			t.Fatalf("RenderDBField(%T) = %v, want ErrMissingField", m, err)
		}
	}

	// 2. Synthetic root names must not shadow application views or recurse via @includeIf.
	const incSrc = "@include(target)"
	name := NewTemplate(incSrc).Name()
	bWithPartial := newBlade(t, WithLoader(goblade.MemoryLoader(map[string]string{name: "partial"})))
	mustRender(t, "partial", func() (string, error) {
		return bWithPartial.RenderStr(incSrc, map[string]any{"target": name})
	})
	const incIfSrc = "@includeIf(target)"
	nameIf := NewTemplate(incIfSrc).Name()
	mustRender(t, "", func() (string, error) {
		return b.RenderStr(incIfSrc, map[string]any{"target": nameIf})
	})
	m := fixtureModel{table: "pages", id: "1", fields: map[string]any{"content": incIfSrc}}
	dbName := DBCacheKey("pages", "content", "1")
	mustRender(t, "", func() (string, error) {
		return b.RenderDB(m, map[string]any{"target": dbName})
	})

	// 3. Minimal depth and expansion budgets must not fail due to internal hooks.
	for _, lim := range []Limits{{Depth: 1}, {Expansion: 1}} {
		bl := newBlade(t, WithLimits(lim))
		mustRender(t, "x", func() (string, error) { return bl.RenderStr("x", nil) })
	}

	// 4. Loader read errors must classify as ErrLoad and preserve the underlying cause.
	sentinel := errors.New("disk read failed")
	bFail := newBlade(t, WithLoader(failingLoader{err: sentinel}))
	_, err := bFail.RenderStr("@include('broken')", nil)
	if !errors.Is(err, ErrLoad) || !errors.Is(err, sentinel) {
		t.Fatalf("loader error = %v, want ErrLoad wrapping %v", err, sentinel)
	}

	// 5. ForgetDBKey drops a DB entry cached with WithCacheKey.
	bCache := newBlade(t, WithDBOptions(DBOptions{Cache: true}))
	mKeyed := fixtureModel{table: "pages", id: "9", fields: map[string]any{"content": "ok"}}
	mustRender(t, "ok", func() (string, error) { return bCache.RenderDB(mKeyed, nil, WithCacheKey("custom")) })
	if !bCache.ForgetDBKey("custom", "pages", "content", "9") {
		t.Fatal("ForgetDBKey did not remove keyed DB entry")
	}

	// 6. Wildcard hooks fire once per root with the logical Name(), not the synthetic view name.
	const hookSrc = "hello {{ seen }}"
	logical := NewTemplate(hookSrc).Name()
	var calls int
	var gotView string
	bHook := newBlade(t,
		WithCreator("*"+logical[len(logical)-4:]+"*", func(ctx goblade.ViewContext) (map[string]any, error) {
			calls++
			gotView = ctx.View
			return map[string]any{"seen": ctx.View}, nil
		}),
	)
	mustRender(t, "hello "+logical, func() (string, error) { return bHook.RenderStr(hookSrc, nil) })
	if calls != 1 || gotView != logical {
		t.Fatalf("wildcard hook called %d times with view %q, want 1 and %q", calls, gotView, logical)
	}

	// 7. Cold-render reentrancy into the same template does not deadlock.
	bReent := newBlade(t)
	const reentSrc = "@if(depth > 0)[{{ recurse(depth - 1) }}]@else leaf @endif"
	var recurse func(int) (string, error)
	recurse = func(d int) (string, error) {
		return bReent.RenderStr(reentSrc, map[string]any{"depth": d, "recurse": recurse})
	}
	mustRender(t, "[[leaf ]]", func() (string, error) { return recurse(2) })
}
