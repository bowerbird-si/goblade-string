# goblade-string

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/goblade-string/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/goblade-string/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/goblade-string) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/goblade-string/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20165%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`wpb/string-blade-compiler`](https://github.com/TerrePorter/StringBladeCompiler) and [`flynsarmy/db-blade-compiler`](https://github.com/Flynsarmy/laravel-db-blade-compiler) for rendering Blade templates held in strings and model fields.

Use `StringBlade` for application templates you trust and `RestrictedBlade` for templates written by untrusted authors.

## Quick start

```shellscript
go get github.com/bowerbird-si/goblade-string
```

```go
package stringblade_test

import (
	"fmt"

	"github.com/bowerbird-si/goblade-string"
)

func Example() {
	blade, err := stringblade.New()
	if err != nil {
		panic(err)
	}
	html, err := blade.RenderStr("Hello {{ name }}", map[string]any{"name": "<visitor>"})
	if err != nil {
		panic(err)
	}
	fmt.Println(html)
	// Output: Hello &lt;visitor&gt;
}
```

## PHP parity

<!-- kit:parity -->
Follows [wpb/string-blade-compiler](https://github.com/TerrePorter/StringBladeCompiler) 6.0.3 (commit `89fa88cd782c`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 100 | 39 | 61 | 0 | 165 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/goblade-string/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- Use Go-style expressions and explicitly registered functions. PHP blocks and unbalanced echoes return compile errors. Debug directives require an extension.
- Prepare Go data before rendering. View object APIs such as fluent setters, array access, nested renderables and callbacks become ordinary Go code. Pass request facts explicitly. A missing model field is an error.
- Register the Laravel package and configure extensions on the string engine. The file compiler, facade, engine resolver and deferred provider metadata belong to the PHP integration.
- Programs live in memory. An edit takes effect immediately under any key. PHP compiler paths, source export, reference comments, file deletion flags and storage directories have no counterpart. Use typed TTLs, explicit field selection and `Stats` for cache activity.
- Use Go delimiters, or register a trusted source transform when migrating custom syntax. See the [migration guide](docs/migrating-from-php.md) and [parity matrix](parity.toml) for case-level differences.

## Installation and configuration

See [Getting started](docs/getting-started.md), [Laravel](docs/laravel.md) and [Security](docs/security.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/goblade-string` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
19 tests · 165 PHP fixtures · 2 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`oxblade-string`](https://github.com/bowerbird-si/oxblade-string): the Rust version of this package.
- [`goblade`](https://github.com/bowerbird-si/goblade) ([docs](https://oss.bowerbird.si/goblade/)): blade parser and rendering engine.
- [`goblade-directives`](https://github.com/bowerbird-si/goblade-directives): additional directives for trusted templates.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [wpb/string-blade-compiler](https://github.com/TerrePorter/StringBladeCompiler) and [flynsarmy/db-blade-compiler](https://github.com/Flynsarmy/laravel-db-blade-compiler). See [NOTICE](NOTICE) for attribution.

## Status and licence

Maintenance status: active.

Community package, not affiliated with Laravel.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->
