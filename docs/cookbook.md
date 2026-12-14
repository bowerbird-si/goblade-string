# Cookbook

Render a mail template with an application partial, place a model field into a layout, or let an author write a restricted personal greeting.

## A welcome email from a string

Load a shared signature and refresh the root template every ten minutes or
when its source changes.

```go
blade, err := stringblade.New(stringblade.WithLoader(goblade.MemoryLoader(
	map[string]string{"signature": "Team {{ team }}"},
)))
if err != nil {
	return err
}
welcome := stringblade.NewTemplate(
	"Welcome, {{ name }}. @include('signature')",
).WithCacheKey("mail.welcome").WithTTL(10 * time.Minute)
html, err := blade.RenderTemplate(welcome, map[string]any{"name": "<visitor>", "team": "Support"})
```

The result is `Welcome, &lt;visitor&gt;. Team Support`. Check the render
error before passing the HTML to your mailer.

## A model field and its layout

Register the layout `<main>@yield('body')</main>` with your loader as
`layout`. Store the following trusted source in the `body` field of the
model described in [Database templates](database-views.md).

```blade
@extends('layout')@section('body')<h1>{{ title }}</h1>@endsection
```

Call `RenderDBField(page, "body", map[string]any{"title": "News"})`. The
engine inserts the section into the layout and returns
`<main><h1>News</h1></main>`.

## A personal greeting written by an author

```go
blade, err := stringblade.NewRestricted()
if err != nil {
	return err
}
html, err := blade.RenderScoped("audience-7", "Hello {{ name }}", map[string]any{"name": "<visitor>"})
```

A render returns `Hello &lt;visitor&gt;`. Pass a scope controlled by your app
when you want separate cache entries for different authors or tenants.
