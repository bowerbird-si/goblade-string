# Database templates

Expose a model's string fields through a small Go interface. The renderer reads the selected field and uses table, ID, and timestamp metadata for trusted caching.

## Implement the model

```go
type Page struct {
	Key string
	Body string
	Updated int64
}

func (p Page) Field(name string) (string, bool) { return p.Body, name == "body" }
func (p Page) Table() string { return "pages" }
func (p Page) ID() string { return p.Key }
func (p Page) UpdatedAt() (int64, bool) { return p.Updated, p.Updated != 0 }
```

Return Unix seconds from `UpdatedAt`. Return `false` as its second value
when the model lacks a timestamp. Return a stable string from `ID` and encode
composite IDs without ambiguity in your model.

## Select a field

```go
blade, err := stringblade.New(stringblade.WithDBOptions(stringblade.DBOptions{
	DefaultField: "body",
	Cache: true,
}))
if err != nil {
	return err
}
html, err := blade.RenderDB(page, map[string]any{"title": "Welcome"})
```

From highest to lowest priority, field selection is the argument to
`RenderDBField`, `WithField`, an optional `DefaultTemplateField` method on
the model, and the engine's default field. The default is `content`.

Trusted templates see shared values, merge data and caller data. Pass
`WithModelBinding()` to also expose the supplied map as `data` and model as
`model`. Choose this only for trusted source because Go model methods can
be callable from a template. Restricted database renders see only the data
you explicitly pass.

## Errors and expiry

An unavailable field returns `ErrMissingField`, including when the model
reports a non-string value as unavailable. An empty string field is valid.
Trusted model templates can load includes and layouts through the engine's
loader. See [Caching](caching.md) for timestamp and content checks.
