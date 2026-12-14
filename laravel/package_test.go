package laravel_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/goblade-string"
	stringsvc "github.com/bowerbird-si/goblade-string/laravel"
	blade "github.com/bowerbird-si/goblade/laravel"
	framework "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func TestLaravelPackage(t *testing.T) {
	app, err := framework.New(framework.Options{
		Env: config.NewEnv(map[string]string{
			"APP_BASE_PATH": t.TempDir(), "APP_URL": "https://example.test", "SESSION_DRIVER": "memory",
			"STRING_BLADE_CACHE_TIMEOUT": "45",
		}),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Packages: []framework.Package{
			stringsvc.Package(stringsvc.WithRestricted(), stringsvc.WithOptions(stringblade.WithDBOptions(stringblade.DBOptions{DefaultField: "body"}))),
			blade.Package(blade.WithFS(fstest.MapFS{"signature.blade.html": {Data: []byte(" signed")}})),
		},
		Routes: framework.Routes{Bare: func(rt *routing.Router, _ *config.Config) {
			rt.Get("/", func(r *web.Request) *web.Response {
				response, err := stringsvc.View(r, "Hi {{ name }} @include('signature')", map[string]any{"name": "<visitor>"})
				if err != nil {
					return web.Fail(err)
				}
				return response
			})
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := app.Context(context.Background())
	first, err := stringsvc.FromContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := stringsvc.FromContext(ctx)
	if err != nil || first != second || first.DefaultTTL() != 45*time.Second || first.DBOptions().DefaultField != "body" {
		t.Fatalf("shared trusted renderer: %p, %p, %v", first, second, err)
	}
	r1, err := stringsvc.RestrictedFromContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := stringsvc.RestrictedFromContext(ctx)
	if r1 != r2 || err != nil {
		t.Fatalf("shared restricted renderer: %p, %p, %v", r1, r2, err)
	}
	if _, err := r1.RenderStr("@include('signature')", nil); err == nil {
		t.Fatal("restricted renderer accessed app loader")
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "https://example.test/", nil))
	if got := w.Body.String(); got != "Hi &lt;visitor&gt; signed" || w.Code != 200 {
		t.Fatalf("route = %d, %q", w.Code, got)
	}
}

func TestCacheTimeout(t *testing.T) {
	for input, want := range map[string]int{"": 300, "bad": 300, " 45 ": 45, "0": 0, "-1": 300, "9223372036854775807": 300} {
		if got := stringsvc.CacheTimeout(input); got != time.Duration(want)*time.Second {
			t.Errorf("%q => %v, want %ds", input, got, want)
		}
	}
	if _, err := stringsvc.FromContext(context.Background()); err == nil {
		t.Fatal("missing service accepted")
	}
	if _, err := stringsvc.RestrictedFromContext(context.Background()); err == nil {
		t.Fatal("missing restricted service accepted")
	}
}

func ExamplePackage() {
	pkg := stringsvc.Package(stringsvc.WithOptions(
		stringblade.WithLoader(goblade.MemoryLoader(map[string]string{"signature": " signed"})),
	))
	fmt.Printf("Package is configured: %t\n", pkg != nil)
	// Output: Package is configured: true
}
