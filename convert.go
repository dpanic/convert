// Package convert turns loosely typed values into the Go type you ask for.
//
// It is meant for input that nobody keeps consistent: decoded JSON where a
// number is sometimes a string, query parameters, spreadsheet cells, rows
// scanned into any. The target can be a number, string, bool, time, duration,
// anything with UnmarshalText, or slices, maps and pointers of those, nested as
// deep as needed.
//
// [To] never fails: what cannot be converted becomes the zero value. [Try]
// refuses to lose data and says which element was wrong. [Or] takes a fallback.
//
// A converted slice or map is a new one, never the input itself. Values that
// stay any are passed on as they are.
package convert

import "reflect"

// To converts v to T. What cannot be converted becomes the zero value: the
// whole result for a single value, only the bad element inside a slice or map.
// A map entry whose key cannot be converted is left out.
//
// A fraction is cut off when T is an integer. A number that does not fit T is 0.
func To[T any](v any) T {
	if out, ok := quick[T](v, false); ok {
		return out
	}
	var out T
	_ = mode{}.set(reflect.ValueOf(&out).Elem(), v, 0)
	return out
}

// Try converts v to T, or returns the zero value and an [*Error] that names the
// first element that could not be converted without losing data.
func Try[T any](v any) (T, error) {
	if out, ok := quick[T](v, true); ok {
		return out, nil
	}
	var out, zero T
	if err := (mode{strict: true}).set(reflect.ValueOf(&out).Elem(), v, 0); err != nil {
		return zero, err
	}
	return out, nil
}

// Or converts v to T, or returns fallback when [Try] would fail.
func Or[T any](v any, fallback T) T {
	out, err := Try[T](v)
	if err != nil {
		return fallback
	}
	return out
}
