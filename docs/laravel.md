# Laravel

Install goblade-string as a Laravel for Go package to share trusted and restricted renderers across requests and use the application's Blade view loader.

## Register the package

```go
import (
	gobladeLaravel "github.com/bowerbird-si/goblade/laravel"
	"github.com/bowerbird-si/goblade-string"
	stringLaravel "github.com/bowerbird-si/goblade-string/laravel"
	"go.laravel.com"
)

func packages() []laravel.Package {
	return []laravel.Package{
		gobladeLaravel.Package(),
		stringLaravel.Package(
			stringLaravel.WithOptions(stringblade.WithStrictMissingKeys(true)),
			stringLaravel.WithRestricted(),
		),
	}
}
```

Assign this slice to `laravel.Options.Packages`. Use `FromContext(ctx)`
for the trusted singleton and `RestrictedFromContext(ctx)` for the
opt-in restricted singleton. Both report a missing registration as an error.

`Render(ctx, source, data)` returns `(string, error)`. `View(ctx, source, data)`
returns a Laravel HTML response and an error. For a database field, resolve
the engine and call `RenderDB`. These operations use the context supplied
by the application or request.

## Configure the renderer

| Setting | Default |
| --- | --- |
| `STRING_BLADE_CACHE_TIMEOUT` | 300 seconds when unset or unreadable |
| `WithOptions(stringblade.WithDefaultTTL(...))` | Overrides the environment setting |
| `WithOptions(stringblade.WithDBOptions(...))` | Field `content`, cache disabled |
| `WithRestricted(...)` | Opt-in |

When goblade's Laravel package is available, the string engine uses its loader
for includes and layouts. Otherwise it reads from `resources/blade` (`blade.DefaultRoot`). Override
that loader with `stringblade.WithLoader`. Each engine has its own extensions.
Register string-view directives and hooks using `WithBladeOptions` and pass
request facts you intend to expose through `WithRequestData`.
