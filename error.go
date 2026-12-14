package stringblade

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/bowerbird-si/goblade"
)

var (
	errIncludedViewBytes = errors.New("included view source exceeds its byte limit")
	errLoaderFailed      = errors.New("view load failed")
	// ErrCompile matches invalid Blade syntax.
	ErrCompile = errors.New("stringblade: compile")
	// ErrLoad matches a failed view load.
	ErrLoad = errors.New("stringblade: load")
	// ErrRender matches an evaluation failure.
	ErrRender = errors.New("stringblade: render")
	// ErrLimit matches any resource limit.
	ErrLimit = errors.New("stringblade: limit exceeded")
	// ErrMissingField matches an absent string field on a database template.
	ErrMissingField = errors.New("stringblade: missing model field")
	// ErrInvalidData matches data outside the engine's accepted types.
	ErrInvalidData = errors.New("stringblade: invalid view data")
	// ErrConfig matches an invalid setting.
	ErrConfig = errors.New("stringblade: invalid configuration")
	// ErrPolicy matches a template rejected by the restricted policy.
	ErrPolicy = errors.New("stringblade: restricted policy")
)

// LimitKind identifies the resource exhausted in an Error.
type LimitKind string

const (
	LimitTemplateBytes     LimitKind = "template bytes"
	LimitDataBytes         LimitKind = "data bytes"
	LimitDataDepth         LimitKind = "data depth"
	LimitRequestBytes      LimitKind = "request bytes"
	LimitIncludedViewBytes LimitKind = "included view bytes"
	LimitRender            LimitKind = "render budget"
)

// Error adds a template label and limit category to a render failure.
type Error struct {
	Kind     error
	Limit    LimitKind
	CacheKey string
	RefKey   string
	Field    string
	Cause    error
}

func (e *Error) Error() string {
	parts := []string{e.Kind.Error()}
	for _, detail := range []string{string(e.Limit), e.CacheKey, e.RefKey, e.Field} {
		if detail != "" {
			parts = append(parts, detail)
		}
	}
	if e.Cause != nil {
		parts = append(parts, e.Cause.Error())
	}
	return strings.Join(parts, ": ")
}

func (e *Error) Is(target error) bool { return e.Kind == target }
func (e *Error) Unwrap() error        { return e.Cause }

func bounded(s string) string {
	if len(s) > 64 {
		n := 64
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n]
	}
	return strings.Clone(strings.ToValidUTF8(s, "�"))
}

func classify(err error, key, ref string) error {
	if err == nil {
		return nil
	}
	var own *Error
	if errors.As(err, &own) {
		labeled := *own
		labeled.CacheKey, labeled.RefKey = bounded(key), bounded(ref)
		return &labeled
	}
	out := &Error{Kind: ErrRender, Cause: err, CacheKey: bounded(key), RefKey: bounded(ref)}
	switch {
	case errors.Is(err, errIncludedViewBytes):
		out.Kind, out.Limit = ErrLimit, LimitIncludedViewBytes
	case errors.Is(err, goblade.ErrLimit):
		out.Kind, out.Limit = ErrLimit, LimitRender
	case errors.Is(err, goblade.ErrPolicy):
		out.Kind = ErrPolicy
	case errors.Is(err, goblade.ErrSyntax), errors.Is(err, goblade.ErrType):
		out.Kind = ErrCompile
	case errors.Is(err, errLoaderFailed), errors.Is(err, goblade.ErrMissingView):
		out.Kind = ErrLoad
	}
	return out
}
