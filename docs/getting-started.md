# Getting started

Install goblade-string and render a trusted string with escaped values. Use the separate restricted engine for templates supplied by untrusted authors.

## Install

Use Go 1.27 or newer.

```shellscript
go get github.com/bowerbird-si/goblade-string
```

## Render a string

```go
package main

import (
	"fmt"

	"github.com/bowerbird-si/goblade-string"
)

func main() {
	blade, err := stringblade.New()
	if err != nil {
		panic(err)
	}
	output, err := blade.RenderStr("Hello {{ name }}", map[string]any{"name": "<visitor>"})
	if err != nil {
		panic(err)
	}
	fmt.Println(output)
}
```

This prints `Hello &lt;visitor&gt;`. Use Go-style expressions such as
`{{ name }}`, `@if(count > 0)` and `@foreach(item in items)`. Enable
`WithStrictMissingKeys(true)` to turn a missing lookup into an error.

Use `WithLoader` for layouts and includes and `WithBladeOptions` to register
goblade directives, conditions, components and view hooks. The logical name of
a string view is `Template.Name()`.

## Render a model field

Implement [DBTemplate](database-views.md) and pass a model to `RenderDB`. The
default field is `content`. To render another field, call `RenderDBField`.

## Render an untrusted author template

Construct `stringblade.NewRestricted()` and call its `RenderStr` with a
`map[string]any` of JSON-shaped values. An escaped echo works as above.
The policy rejects raw echoes, code, function calls, and view loading. Apply your
own policy to literal HTML before displaying the result.

## Handle an error

Match errors with `errors.Is(err, stringblade.ErrLimit)` or recover the
structured error with `errors.As`. You can also match goblade's underlying
sentinels. See [Troubleshooting](troubleshooting.md).

## Next

For an application service, see [Laravel](laravel.md). For trust decisions and
default request limits, see [Security](security.md).
