package stringblade

import (
	"encoding/json"
	"math"
	"reflect"
	"unicode/utf8"

	"github.com/bowerbird-si/goblade"
)

type dataBudget struct {
	remaining, depth int
	kind             LimitKind
	request          bool
}

func (b *dataBudget) charge(n int) error {
	if n > b.remaining {
		return &Error{Kind: ErrLimit, Limit: b.kind}
	}
	b.remaining -= n
	return nil
}

func (b *dataBudget) walk(v reflect.Value, depth int) error {
	if depth > b.depth {
		kind := LimitDataDepth
		if b.request {
			kind = LimitRequestBytes
		}
		return &Error{Kind: ErrLimit, Limit: kind}
	}
	if !v.IsValid() {
		return b.charge(4)
	}
	if v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return b.charge(4)
		}
		if b.request && v.Kind() == reflect.Pointer {
			return &Error{Kind: ErrInvalidData}
		}
		return b.walk(v.Elem(), depth+1)
	}
	switch x := v.Interface().(type) {
	case goblade.HTML:
		if b.request {
			return &Error{Kind: ErrInvalidData}
		}
		return b.charge(len(x.String()))
	case json.Number:
		if err := b.charge(len(x)); err != nil {
			return err
		}
		if !json.Valid([]byte(x)) {
			return &Error{Kind: ErrInvalidData}
		}
		if n, err := x.Float64(); err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return &Error{Kind: ErrInvalidData}
		}
		return nil
	}
	if err := b.charge(1); err != nil {
		return err
	}
	switch v.Kind() {
	case reflect.Map:
		if b.request && v.Type().Key().Kind() != reflect.String {
			return &Error{Kind: ErrInvalidData}
		}
		it := v.MapRange()
		for it.Next() {
			if err := b.walk(it.Key(), depth+1); err != nil {
				return err
			}
			if err := b.walk(it.Value(), depth+1); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if err := b.walk(v.Index(i), depth+1); err != nil {
				return err
			}
		}
	case reflect.String:
		s := v.String()
		if err := b.charge(len(s)); err != nil {
			return err
		}
		if !utf8.ValidString(s) {
			return &Error{Kind: ErrInvalidData}
		}
	case reflect.Bool:
		return b.charge(4)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return b.charge(8)
	case reflect.Float32, reflect.Float64:
		if math.IsNaN(v.Float()) || math.IsInf(v.Float(), 0) {
			return &Error{Kind: ErrInvalidData}
		}
		return b.charge(8)
	case reflect.Struct:
		if b.request {
			return &Error{Kind: ErrInvalidData}
		}
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.CanInterface() {
				if err := b.walk(f, depth+1); err != nil {
					return err
				}
			}
		}
	default:
		if b.request {
			return &Error{Kind: ErrInvalidData}
		}
	}
	return nil
}

func measure(data map[string]any, bytes, depth int, kind LimitKind) error {
	b := dataBudget{remaining: bytes, depth: min(depth, 64), kind: kind, request: kind == LimitRequestBytes}
	return b.walk(reflect.ValueOf(data), 0)
}
