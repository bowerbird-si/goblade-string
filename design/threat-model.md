# Threat model

The package takes source from strings or models and returns rendered HTML.
The trust decision happens at the caller's choice of renderer.

## Assets and trust boundaries

| Asset | Boundary |
| --- | --- |
| Application services, files, and credentials | Only trusted templates receive application loader access and extension callbacks. |
| View data | Trusted renditions can call Go methods and print raw values. Restricted renditions receive only explicit JSON-shaped data. |
| Browser origin | Ordinary echoes escape values. Literal markup and explicitly trusted HTML remain the caller's responsibility. |
| CPU and memory | Source, data, expansion and output budgets constrain each render. Process-local caches bound retained entries. |

## Threats and controls

An attacker who can edit a stored model template has the source author's
privileges. Use the restricted engine for untrusted authors. It invokes only
goblade's fixed v1 policy, which rejects raw echoes, code, function calls,
components, includes and layouts before evaluation. The restricted engine
exposes no application services or ambient request. Keep credentials and
unneeded facts out of the explicit data.

An attacker controlling a value can try to make an echo emit markup.
Restricted mode refuses custom Go types, including `TrustedHTML`. Literal
HTML authored in the template remains in the output, so the caller applies
an HTML sanitizer or another publication boundary when author markup needs
filtering. For trusted templates, raw echoes and helpers can intentionally
emit markup. Review what data reaches them.

Large inputs are checked before hashing root source and before copying view
data. The trusted loader checks the size of each fetched view before compile.
Trusted Go callbacks can allocate, run external calls or hold references.
Their resource use belongs to the application. Goblade supplies parsing
and evaluation budgets. Restricted mode adds strict input validation,
bounded work and allocation budgets, and failure output is empty. Limit
concurrent calls at the application entry point.

A caller can reuse a cache key or submit a different string with a colliding
PHP display key. Internal cache identities use SHA-256 over length-prefixed
fields. A reused logical key also requires an identical source digest.
Concurrent renders hold their own generation, and a late completion can
refresh only that generation. Cache scope separates restricted entries for
different tenants. It is not an authorization mechanism.

Cache eviction releases the package's reference. An in-progress render can
hold its entry until it returns. Engine objects and goblade's individually
bounded program caches consume additional memory beyond the root source
byte counters.

## Verification

Run the cache contention and restricted tests under the race detector. The
`FuzzStringBlade` and `FuzzRestrictedBlade` targets exercise source and input
handling and check bounded output and empty error results.
