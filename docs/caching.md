# Caching

The renderers keep bounded, process-local caches and reuse a program only for the same source. An edit takes effect immediately, even under the same explicit key.

## Keys

`NewTemplate(source).EffectiveCacheKey()` reports PHP's key, including its
special default key for empty source and `"0"`. The view name always hashes the
actual source. Set `WithCacheKey` on a template or a render to group revisions
under a logical key. `DBCacheKey` reports PHP's normalized database key.

Internal cache identities use SHA-256 over length-prefixed fields. String and
database keys occupy separate domains. Database keys include the original
table, field and ID, even with an explicit override.

## Reuse

String templates default to a 300-second TTL. Set an engine default with
`WithDefaultTTL` or a template TTL with `WithTTL`. TTL is counted in whole
seconds. A zero TTL, `WithoutCache()`, or `SetForceRecompile(true)` bypasses
reuse. `WithClock` accepts a caller-provided clock for deterministic tests.

Enable database reuse with `DBOptions.Cache`. A different source or an
`UpdatedAt` at or after the last reuse time causes a new program. A successful
reuse advances that time. A render completing after eviction cannot update a
new entry for the same key.

## Capacity

The trusted cache retains up to 256 root entries and 8 MiB of root source plus
identities by default. Change these with `WithCacheEntries` and
`WithCacheBytes`. Each retained root uses goblade's independently bounded
program cache for both the root and its loaded views. Cache stats measure root
source and key bytes. Go objects, nested programs and running renders use
additional memory.

Use `Stats()` to inspect activity, `Clear()` to drop all entries,
`Forget(key)` for explicit string keys, `ForgetTemplate(template)` for a
specific template, `ForgetDB(table, field, id)` for ordinary model keys, and
`ForgetDBKey(key, table, field, id)` for database entries rendered with
`WithCacheKey`. Eviction is least recently used.

Concurrent first renders on the standard trusted pipeline share root
compilation. Custom goblade options permit concurrent cold parses so application
callbacks can call the renderer again. Nested-view compilation is managed by
goblade.

Restricted rendering caches up to eight entries by exact source and optional
scope, for example a tenant ID. Use `WithScope` or `RenderScoped` to select
that scope. Restricted reuse ignores template TTL and model timestamps.
`RestrictedBlade.Stats().Compiles` remains zero because goblade manages
restricted compilation internally.
