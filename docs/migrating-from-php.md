# Migrating from PHP

Port templates from wpb/string-blade-compiler or flynsarmy/db-blade-compiler by rewriting PHP expressions and passing data and settings explicitly from Go.

## Template syntax

```blade
@if(count($items) > 0){{ $title }}@endif
```

```blade
@if(len(items) > 0){{ title }}@endif
```

Use Go-style functions, field access, loops and comparisons. PHP code blocks
are compile errors. Goblade returns a diagnostic for an unclosed echo and
requires an extension for active `@dump` or `@dd`. Error text and categories
follow Go and goblade, with source locations.

## Map the APIs

| PHP | Go |
| --- | --- |
| `view(['template' => $source], $data)->render()` | `blade.RenderStr(source, data)` |
| `cache_key` and `templateRefKey` | `Template.WithCacheKey` and `Template.WithRefKey` |
| `secondsTemplateCacheExpires` | `Template.WithTTL` and `WithDefaultTTL` using `time.Duration` |
| `with()`, fluent setters, or array access | Populate the Go map before rendering |
| `withErrors()` | Pass explicit validation facts with `WithRequestData` |
| `renderSections()` | `blade.RenderSections(source, data)` |
| `DbView::make($model, $data)` | `blade.RenderDB(model, data)` |
| `DbView::field()` or `model_default_field` | `RenderDBField`, `WithField`, or `DBOptions.DefaultField` |
| `$mergeData` and view shares | `WithMergeData` and `WithShared` |
| `setForceTemplateRecompile()` | `blade.SetForceRecompile(true)` |

## Data and rendering

The Go API works with strings and maps. Supply the empty string for a PHP
null template. View data getters, magic calls and timestamp utilities are PHP
view APIs. Use the source and map you passed and Go's time parsing. Render
nested views before passing their output as data. Wrap the final output in Go
when migrating a PHP render callback. Register view creators and composers
by the string template's `Name()`. Pass request data explicitly and use
goblade's translation options.

Model field selectors leave the model's state alone. Missing or non-string
fields return `ErrMissingField`. Models supply their own string ID and
Unix timestamp. Includes and layouts use the configured loader in both
render paths. The cache always checks source content before reuse.

## Compiler and framework APIs

Register directives, conditions, components and source transforms with
`WithBladeOptions`. Register the Laravel package explicitly. It supplies
the renderer as an app service. PHP's facade, view factory replacement,
engine resolver, deferred provider metadata, autoloaded directives, and
publishable storage directories are framework-specific APIs.

Programs live in memory. PHP compile files and exported PHP source,
compiler paths, `setViewData`, compiled reference comments and file deletion
flags have no Go equivalent. The reference key labels errors. The renderer
applies expiry internally and reports cache activity with `Stats`. PHP's
echo format and delimiters use Go template expressions or a trusted source
transform. Invalid environment TTL values fall back to 300 seconds.

See [parity.toml](../parity.toml) for case-level differences.
