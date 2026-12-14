package stringblade

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/bowerbird-si/goblade"
)

func TestRestrictedPolicy(t *testing.T) {
	b, err := NewRestricted(WithRestrictedCache(2, 512))
	if err != nil {
		t.Fatal(err)
	}
	const src = "Hello {{ name }}"
	data := map[string]any{"name": "<visitor>"}
	for _, scope := range []string{"a", "b", "a", "c"} {
		mustRender(t, "Hello &lt;visitor&gt;", func() (string, error) { return b.RenderScoped(scope, src, data) })
	}
	if s := b.Stats(); s.Entries != 2 || s.Hits != 1 || s.Evictions != 1 {
		t.Fatalf("stats=%+v", s)
	}
	if b.Forget("b", src) || !b.Forget("a", src) {
		t.Fatal("restricted eviction mismatch")
	}
	for _, source := range []string{"{!! name !!}", "@if(false)@include('private')@endif", "@extends('layout')", "<x-secret />", "{{ name.String() }}"} {
		out, err := b.RenderStr(source, data)
		if out != "" || !errors.Is(err, ErrPolicy) {
			t.Errorf("%q => %q, %v", source, out, err)
		}
		if err := b.CheckStr(source); !errors.Is(err, ErrPolicy) {
			t.Errorf("check %q: %v", source, err)
		}
	}
	out, err := b.RenderStr(src, map[string]any{"name": goblade.TrustedHTML("<b>")})
	if out != "" || !errors.Is(err, ErrInvalidData) {
		t.Fatalf("trusted HTML=%q, %v", out, err)
	}
	_, err = b.RenderStr(strings.Repeat("x", maxRestrictedSource+1), nil)
	if !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	_, err = b.RenderJSON(src, []byte(`{"name": {"x": 9223372036854775808}}`))
	if !errors.Is(err, ErrInvalidData) {
		t.Fatal(err)
	}
	_, err = b.RenderStr(src, data, WithRequestData(map[string]any{"user": "hidden"}))
	if !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	b.Clear()
	if b.Stats().Entries != 0 {
		t.Fatal("restricted cache was not cleared")
	}
}

func TestRestrictedModelAndConcurrency(t *testing.T) {
	b, err := NewRestricted()
	if err != nil {
		t.Fatal(err)
	}
	m := fixtureModel{table: "pages", id: "1", fields: map[string]any{"content": "{{ name }}", "raw": "{!! name !!}"}}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			out, err := b.RenderDB(m, map[string]any{"name": "<&"})
			if out != "&lt;&amp;" || err != nil {
				t.Errorf("restricted render=%q, %v", out, err)
			}
		})
	}
	wg.Wait()
	if _, err := b.RenderDBField(m, "raw", nil); !errors.Is(err, ErrPolicy) {
		t.Fatal(err)
	}
	if _, err := b.RenderDBField(m, "unknown", nil); !errors.Is(err, ErrMissingField) {
		t.Fatal(err)
	}
}

func FuzzStringBlade(f *testing.F) {
	b := newBlade(f, WithCacheEntries(4), WithLimits(Limits{TemplateBytes: 4096, OutputBytes: 8192, Work: 1 << 18}))
	f.Add("Hello {{ name }}", "<visitor>")
	f.Add("@include('missing')", "ok")
	f.Add("@if(true)", "bad")
	f.Fuzz(func(t *testing.T, source, name string) {
		out, err := b.RenderStr(source, map[string]any{"name": name})
		if len(out) > 8192 || err != nil && out != "" {
			t.Fatalf("invalid result of render: %q, %v", out, err)
		}
	})
}

func FuzzRestrictedBlade(f *testing.F) {
	b, err := NewRestricted(WithRestrictedCache(4, 64<<10))
	if err != nil {
		f.Fatal(err)
	}
	f.Add("{{ name }}", `{"name":"<&>"}`)
	f.Add("{{ value }}", `{"value":[1,2,null]}`)
	f.Add("{!! name !!}", `{"name":"x"}`)
	f.Fuzz(func(t *testing.T, source, data string) {
		out, err := b.RenderJSON(source, []byte(data))
		if len(out) > 256<<10 || err != nil && out != "" {
			t.Fatalf("invalid result of restricted render: %q, %v", out, err)
		}
	})
}

func TestRestrictedTypedNilModels(t *testing.T) {
	b, err := NewRestricted()
	if err != nil {
		t.Fatal(err)
	}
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
}
