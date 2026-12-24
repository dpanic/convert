package convert

import (
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"time"
)

var (
	timeType        = reflect.TypeFor[time.Time]()
	durationType    = reflect.TypeFor[time.Duration]()
	unmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// maxDepth stops a value that contains itself.
const maxDepth = 1000

// mode says how to treat a value that does not convert cleanly: refuse it, or
// keep what can be kept.
type mode struct{ strict bool }

// set converts v into dst, which must be settable and hold the zero value.
func (m mode) set(dst reflect.Value, v any, depth int) error {
	err := m.assign(dst, v, depth)
	if err == nil {
		return nil
	}
	var located *Error
	if errors.As(err, &located) {
		return err
	}
	return &Error{Value: v, Want: dst.Type(), Err: err}
}

func (m mode) assign(dst reflect.Value, v any, depth int) error {
	t := dst.Type()
	if depth >= maxDepth {
		return ErrType
	}
	if t.Kind() == reflect.Interface {
		if v == nil {
			return nil
		}
		rv := reflect.ValueOf(v)
		if !rv.Type().AssignableTo(t) {
			return ErrType
		}
		dst.Set(rv)
		return nil
	}
	if v != nil && t.Kind() != reflect.Slice && t.Kind() != reflect.Map {
		if rv := reflect.ValueOf(v); rv.Type() == t {
			dst.Set(rv)
			return nil
		}
	}

	src := read(v)
	if t.Kind() == reflect.Pointer {
		if src.kind == null {
			return nil
		}
		target := reflect.New(t.Elem())
		if err := m.set(target.Elem(), v, depth+1); err != nil {
			return err
		}
		dst.Set(target)
		return nil
	}

	switch t {
	case timeType:
		got, err := src.time()
		dst.Set(reflect.ValueOf(got))
		return err
	case durationType:
		got, err := src.duration(m.strict)
		dst.SetInt(int64(got))
		return err
	}
	if done, err := setText(dst, &src); done {
		return err
	}

	switch t.Kind() {
	case reflect.String:
		text, err := src.text()
		if err != nil && src.kind != null && !m.strict {
			text, err = fmt.Sprint(v), nil
		}
		dst.SetString(text)
		return err
	case reflect.Bool:
		got, err := src.boolean()
		dst.SetBool(got)
		return err
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		got, err := src.signed(t.Bits(), m.strict)
		dst.SetInt(got)
		return err
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		got, err := src.unsigned(t.Bits(), m.strict)
		dst.SetUint(got)
		return err
	case reflect.Float32, reflect.Float64:
		got, err := src.float(t.Bits())
		dst.SetFloat(got)
		return err
	case reflect.Slice:
		return m.setSlice(dst, v, &src, depth)
	case reflect.Map:
		return m.setMap(dst, &src, depth)
	}
	return src.mismatch()
}

// setText uses UnmarshalText when the target has one. A target that is a named
// number takes a number as it is.
func setText(dst reflect.Value, src *source) (bool, error) {
	if src.kind == null || !reflect.PointerTo(dst.Type()).Implements(unmarshalerType) {
		return false, nil
	}
	if src.kind != textual && (dst.CanInt() || dst.CanUint() || dst.CanFloat()) {
		return false, nil
	}
	text, err := src.text()
	if err != nil {
		return false, nil
	}
	if err := dst.Addr().Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(text)); err != nil {
		dst.SetZero()
		return true, fmt.Errorf("%w: %w", ErrSyntax, err)
	}
	return true, nil
}

func (m mode) setSlice(dst reflect.Value, v any, src *source, depth int) error {
	t := dst.Type()
	switch {
	case src.kind == null:
		return nil
	case src.kind == textual && t.Elem().Kind() == reflect.Uint8:
		text, err := src.text()
		if err == nil {
			dst.SetBytes([]byte(text))
		}
		return err
	case src.kind != list:
		// One value where a list was expected. It has to convert cleanly,
		// or the list stays empty.
		out := reflect.MakeSlice(t, 1, 1)
		if err := (mode{strict: true}).set(out.Index(0), v, depth+1); err != nil {
			return err
		}
		dst.Set(out)
		return nil
	case src.items.Kind() == reflect.Slice && src.items.IsNil():
		return nil
	}

	n := src.items.Len()
	out := reflect.MakeSlice(t, n, n)
	for i := range n {
		if err := m.set(out.Index(i), src.items.Index(i).Interface(), depth+1); err != nil && m.strict {
			return at(index(i), err)
		}
	}
	dst.Set(out)
	return nil
}

func (m mode) setMap(dst reflect.Value, src *source, depth int) error {
	t := dst.Type()
	switch {
	case src.kind == null:
		return nil
	case src.kind == list && src.items.Len() == 0:
		// PHP writes an empty map as [].
		dst.Set(reflect.MakeMap(t))
		return nil
	case src.kind != dict:
		return ErrType
	case src.items.IsNil():
		return nil
	}

	out := reflect.MakeMapWithSize(t, src.items.Len())
	for it := src.items.MapRange(); it.Next(); {
		from := it.Key().Interface()
		key := reflect.New(t.Key()).Elem()
		if err := (mode{strict: true}).set(key, from, depth+1); err != nil {
			if m.strict {
				return at(member(from), err)
			}
			continue
		}
		if m.strict && out.MapIndex(key).IsValid() {
			return at(member(from), &Error{Value: from, Want: t.Key(), Err: ErrDuplicate})
		}
		value := reflect.New(t.Elem()).Elem()
		if err := m.set(value, it.Value().Interface(), depth+1); err != nil && m.strict {
			return at(member(from), err)
		}
		out.SetMapIndex(key, value)
	}
	dst.Set(out)
	return nil
}
