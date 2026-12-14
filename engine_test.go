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
