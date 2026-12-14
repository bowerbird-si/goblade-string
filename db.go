package stringblade

import (
	"crypto/md5" // PHP display key compatibility.
	"encoding/hex"
	"reflect"
)

const defaultField = "content"

// DBTemplate exposes the same model metadata used by PHP's DbView::make.
type DBTemplate interface {
	Field(name string) (string, bool)
	Table() string
	ID() string
	UpdatedAt() (unixSeconds int64, present bool)
}

// DBFieldSelector allows a model to select its default field, analogous to
// PHP's model content-field property. An empty field uses DBOptions.DefaultField.
type DBFieldSelector interface {
	DefaultTemplateField() string
}

func isNilModel(model DBTemplate) bool {
	if model == nil {
		return true
	}
	v := reflect.ValueOf(model)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func:
		return v.IsNil()
	default:
		return false
	}
}

func selectField(model DBTemplate, configured string, override *string) string {
	if override != nil {
		return *override
	}
	if !isNilModel(model) {
		if selector, ok := model.(DBFieldSelector); ok {
			if field := selector.DefaultTemplateField(); field != "" {
				return field
			}
		}
	}
	return configured
}

// DBOptions sets the default field and cache switch for database templates.
type DBOptions struct {
	DefaultField string
	Cache        bool
}

// DBCacheKey returns the PHP-facing database key. The Go cache uses the
// original tuple without PHP's lossy punctuation and case normalization.
func DBCacheKey(table, field, id string) string {
	h := md5.New()
	var buf [256]byte
	for _, part := range []string{"db_", table, "_", field, "_", id} {
		for len(part) > 0 {
			n := min(len(buf), len(part))
			for i := range n {
				c := part[i]
				switch {
				case c == '.' || c == '-':
					c = '_'
				case c >= 'A' && c <= 'Z':
					c += 'a' - 'A'
				}
				buf[i] = c
			}
			h.Write(buf[:n])
			part = part[n:]
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func modelSource(model DBTemplate, field string) (string, error) {
	if !isNilModel(model) {
		if source, ok := model.Field(field); ok {
			return source, nil
		}
	}
	return "", &Error{Kind: ErrMissingField, Field: bounded(field)}
}
