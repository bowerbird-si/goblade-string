package stringblade

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/bowerbird-si/goblade"
)

const maxRestrictedSource = 64 << 10

// RestrictedOption changes the cache settings of the fixed restricted policy.
type RestrictedOption func(*restrictedSettings)

type restrictedSettings struct {
	entries, bytes int
	field          string
}

// WithRestrictedCache configures retained restricted sources. Zero disables retention.
func WithRestrictedCache(entries, bytes int) RestrictedOption {
	return func(s *restrictedSettings) { s.entries, s.bytes = entries, bytes }
}

// WithRestrictedDefaultField sets the model field used by RestrictedBlade.RenderDB.
func WithRestrictedDefaultField(field string) RestrictedOption {
	return func(s *restrictedSettings) { s.field = field }
}

// RestrictedBlade renders untrusted author templates with goblade's fixed
// policy. Only explicit JSON-shaped data goes into the policy engine.
type RestrictedBlade struct {
	field string
	cache cache[*restrictedProgram]
}

type restrictedProgram struct {
	mu     sync.Mutex
	engine *goblade.RestrictedEngine
	source string
}

// NewRestricted constructs a restricted renderer with no view loader or application registrations.
func NewRestricted(opts ...RestrictedOption) (*RestrictedBlade, error) {
	s := restrictedSettings{entries: 8, bytes: 8 * (maxRestrictedSource + 64), field: defaultField}
	for _, opt := range opts {
		if opt != nil {
			opt(&s)
		}
	}
	if s.entries < 0 || s.bytes < 0 || s.field == "" {
		return nil, &Error{Kind: ErrConfig}
	}
	b := &RestrictedBlade{field: s.field}
	b.cache.entries, b.cache.bytes = s.entries, s.bytes
	return b, nil
}

// Stats reports retained source bytes and cache activity.
func (b *RestrictedBlade) Stats() CacheStats { return b.cache.snapshot() }

// Clear drops the restricted cache.
func (b *RestrictedBlade) Clear() { b.cache.clear() }

// Forget drops a particular restricted source and scope.
func (b *RestrictedBlade) Forget(scope, source string) bool {
	if len(scope) > maxKeyBytes || len(source) > maxRestrictedSource {
		return false
	}
	return b.cache.forget(cacheID(scope, source))
}

// CheckStr validates a source without evaluating it or adding it to the cache.
func (b *RestrictedBlade) CheckStr(source string) error {
	if len(source) > maxRestrictedSource {
		return &Error{Kind: ErrLimit, Limit: LimitTemplateBytes}
	}
	return classifyRestricted(goblade.NewRestricted(goblade.RestrictedPolicyV1()).CheckString(source))
}

// RenderStr renders untrusted Blade over JSON-shaped data. Source HTML is preserved.
func (b *RestrictedBlade) RenderStr(source string, data map[string]any, opts ...RenderOption) (string, error) {
	r := renderSettings(opts)
	return b.render(source, r, func(e *goblade.RestrictedEngine, owned string) (string, error) { return e.RenderString(owned, data) })
}

// RenderJSON renders over a bounded raw JSON object.
func (b *RestrictedBlade) RenderJSON(source string, data []byte, opts ...RenderOption) (string, error) {
	r := renderSettings(opts)
	return b.render(source, r, func(e *goblade.RestrictedEngine, owned string) (string, error) { return e.RenderJSON(owned, data) })
}

// RenderScoped renders with a caller-provided cache scope, for example a tenant ID.
func (b *RestrictedBlade) RenderScoped(scope, source string, data map[string]any) (string, error) {
	return b.RenderStr(source, data, WithScope(scope))
}

// RenderTemplate renders only the source of the supplied template.
func (b *RestrictedBlade) RenderTemplate(t Template, data map[string]any, opts ...RenderOption) (string, error) {
	return b.RenderStr(t.Source, data, opts...)
}

// RenderDB renders the restricted model field selected by the configured default or WithField.
func (b *RestrictedBlade) RenderDB(model DBTemplate, data map[string]any, opts ...RenderOption) (string, error) {
	r := renderSettings(opts)
	field := selectField(model, b.field, r.field)
	return b.RenderDBField(model, field, data, opts...)
}

// RenderDBField renders only the selected model field under the restricted policy.
func (b *RestrictedBlade) RenderDBField(model DBTemplate, field string, data map[string]any, opts ...RenderOption) (string, error) {
	source, err := modelSource(model, field)
	if err != nil {
		return "", err
	}
	return b.RenderStr(source, data, opts...)
}

func (b *RestrictedBlade) render(source string, r renderOptions, run func(*goblade.RestrictedEngine, string) (string, error)) (string, error) {
	if len(source) > maxRestrictedSource {
		return "", &Error{Kind: ErrLimit, Limit: LimitTemplateBytes}
	}
	if len(r.scope) > maxKeyBytes || r.request != nil || r.merged != nil || r.markup != nil || r.bindModel || len(r.blade) > 0 {
		return "", &Error{Kind: ErrConfig}
	}
	if err := r.ctx.Err(); err != nil {
		return "", err
	}
	id := cacheID(r.scope, source)
	program := b.cache.get(id, id, len(source)+64, time.Time{}, r.bypass, func(time.Time) bool { return true },
		func() *restrictedProgram {
			return &restrictedProgram{engine: goblade.NewRestricted(goblade.RestrictedPolicyV1()), source: strings.Clone(source)}
		}).value
	program.mu.Lock()
	defer program.mu.Unlock()
	if err := r.ctx.Err(); err != nil {
		return "", err
	}
	out, err := run(program.engine, program.source)
	return out, classifyRestricted(err)
}

func classifyRestricted(err error) error {
	var diagnostic *goblade.Error
	if errors.As(err, &diagnostic) && (strings.HasPrefix(diagnostic.Message, "restricted.data-") ||
		strings.HasPrefix(diagnostic.Message, "restricted.json-") ||
		strings.HasPrefix(diagnostic.Message, "restricted.number-")) &&
		!errors.Is(err, goblade.ErrLimit) {
		return &Error{Kind: ErrInvalidData, Cause: err}
	}
	return classify(err, "", "")
}
