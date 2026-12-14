# Troubleshooting

Find the cause of a rejected source, missing value, oversized render, or unexpected cache miss using the structured error and cache statistics.

| Symptom | What to check |
| --- | --- |
| `ErrCompile` | Use Go-style expressions and close directives and echoes. A PHP block is rejected. |
| `ErrLoad` | Look at the loader and logical include key, including its namespace. |
| `ErrRender` or `goblade.ErrMissingKey` | Confirm the expected data and shared bindings are supplied. |
| `ErrMissingField` | Check the selected field, its spelling, and the model's `Field` response. |
| `ErrInvalidData` | Pass JSON-shaped data to restricted mode. Check number range and string encoding. |
| `ErrPolicy` | Inspect the directive or expression at the location of the diagnostic. |
| `ErrLimit` | Inspect `(*stringblade.Error).Limit` and reduce the source, data, or output. |
| `ErrConfig` | Check cache bounds, option values, and the 1024-byte explicit key or scope cap. |

A successful render can still compile again if the cache expired, the source
changed, a request bypassed the cache, or goblade evicted the program while
loading related views. Compare `Stats().Hits` and `Stats().Compiles` to
distinguish outer cache reuse from a cold root parse.

Use `CheckStr` to validate restricted source before saving it. A template
that passes still needs data of the expected shape when you render it.
