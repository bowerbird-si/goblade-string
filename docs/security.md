# Security

Choose the renderer based on who controls the template source. Both renderers escape ordinary interpolated text, and restricted mode also limits which syntax may run.

## Trusted mode

Use `StringBlade` for templates you trust. Trusted templates can call Go
functions and methods exposed as data, run registered extensions, load
application views and explicitly print raw data. PHP code is rejected.
Keep secrets out of template data and scope your loader to the intended views.

`{{ value }}` escapes ordinary text. `{!! value !!}` and
`goblade.TrustedHTML` emit markup. `WithTrustedMarkup` declares trusted fields for a single render. Only pass trusted or sanitized text to
raw output. HTML escaping is for HTML text and quoted values. Apply
context-appropriate rules to URLs, scripts, styles and other output contexts.

`WithRequestData` makes explicit request facts available under `request`.
Supply the smallest set of facts needed by a template. Request data has its
own size and depth budget.

## Restricted mode

Use `RestrictedBlade` for author-supplied source. It runs goblade's fixed
v1 policy over plain JSON-shaped Go values or raw JSON. It admits escaped
echoes, scalar expressions, boolean control flow, bounded array loops and
inline flag directives. It rejects raw echoes, function calls, code,
includes, layouts, components, and values such as Go objects and
`goblade.TrustedHTML`. Literal markup survives. Sanitize the returned HTML
or display it in a context that enforces your publishing policy.

## Limits

| Trusted resource | Default |
| --- | --- |
| Root source | 256 KiB |
| Each included view source through the configured loader | 256 KiB |
| View data and request facts | 256 KiB each, with nesting checked |
| Output | 1 MiB |
| Iterations | 20,000 |
| Expansion | 100,000 |
| Depth | 64 |
| Work | 2²⁷ goblade work units |

The data budget measures keys, scalar payloads and container entries before
rendering. Keep Go values immutable while rendering. Extension and loader
callbacks are trusted Go code and must apply their own limits to external work.

Restricted mode has a 64 KiB source cap, a 256 KiB output cap and finite parsing,
data, and evaluation budgets. Its policy sets those ceilings. Use application
rate limits and a concurrency limit when exposing rendering to many callers.

Report security problems through the [security policy](../SECURITY.md).
