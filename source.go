package convert

import (
	"database/sql/driver"
	"encoding"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const intBits = bits.UintSize

// kind is what a source value is, once pointers and wrappers are taken off.
type kind uint8

const (
	null kind = iota
	boolean
	signed
	unsigned
	float
	textual
	list
	dict
	other
)

// source is an input value in one of a few shapes, so that every target type
// has to understand those shapes only.
type source struct {
	kind kind
	b    bool
	i    int64
	u    uint64
	f    float64
	bits int    // size of the float it came from, for its shortest text
	s    string // the text, when kind is textual

	named any           // a value with a text form of its own, such as an enum with String
	items reflect.Value // the slice, array or map
}

// basic reads the built-in types without reflection. s must be empty.
func (s *source) basic(v any) bool {
	switch v := v.(type) {
	case string:
		s.kind, s.s = textual, v
	case int:
		s.kind, s.i = signed, int64(v)
	case int8:
		s.kind, s.i = signed, int64(v)
	case int16:
		s.kind, s.i = signed, int64(v)
	case int32:
		s.kind, s.i = signed, int64(v)
	case int64:
		s.kind, s.i = signed, v
	case uint:
		s.kind, s.u = unsigned, uint64(v)
	case uint8:
		s.kind, s.u = unsigned, uint64(v)
	case uint16:
		s.kind, s.u = unsigned, uint64(v)
	case uint32:
		s.kind, s.u = unsigned, uint64(v)
	case uint64:
		s.kind, s.u = unsigned, v
	case float32:
		s.kind, s.f, s.bits = float, float64(v), 32
	case float64:
		s.kind, s.f, s.bits = float, v, 64
	case bool:
		s.kind, s.b = boolean, v
	default:
		return false
	}
	return true
}

// read takes pointers, database wrappers and named types off v.
func read(v any) source {
	var src source
	if src.basic(v) {
		return src
	}
	var named any
	for range maxDepth {
		if v == nil {
			return source{kind: null}
		}
		rv := reflect.ValueOf(v)
		pointer := rv.Kind() == reflect.Pointer
		if pointer && rv.IsNil() {
			return source{kind: null}
		}
		if named == nil && hasText(v) {
			named = v
		}
		if w, ok := v.(driver.Valuer); ok {
			inner, err := w.Value()
			if err != nil {
				return source{kind: other}
			}
			v = inner
			continue
		}
		if !pointer {
			return shape(rv, named)
		}
		v = rv.Elem().Interface()
	}
	return source{kind: other}
}

func hasText(v any) bool {
	switch v.(type) {
	case encoding.TextMarshaler, fmt.Stringer, error:
		return true
	}
	return false
}

func shape(rv reflect.Value, named any) source {
	src := source{named: named}
	switch rv.Kind() {
	case reflect.Bool:
		src.kind, src.b = boolean, rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		src.kind, src.i = signed, rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		src.kind, src.u = unsigned, rv.Uint()
	case reflect.Float32, reflect.Float64:
		src.kind, src.f, src.bits = float, rv.Float(), rv.Type().Bits()
	case reflect.String:
		src.kind, src.s = textual, rv.String()
	case reflect.Map:
		src.kind, src.items = dict, rv
	case reflect.Slice, reflect.Array:
		src.kind, src.items = list, rv
		if rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 && named == nil {
			src.kind, src.s = textual, string(rv.Bytes())
		}
	default:
		src.kind = other
		if named != nil {
			if text, err := textOf(named); err == nil {
				src.kind, src.s = textual, text
			}
		}
	}
	return src
}

func textOf(v any) (string, error) {
	switch v := v.(type) {
	case encoding.TextMarshaler:
		text, err := v.MarshalText()
		return string(text), err
	case fmt.Stringer:
		return v.String(), nil
	case error:
		return v.Error(), nil
	}
	return "", ErrType
}

// text writes the value as text. Lists and maps have none, unless their type
// brings its own, as net.IP does.
func (s *source) text() (string, error) {
	if s.named != nil {
		if text, err := textOf(s.named); err == nil {
			return text, nil
		}
	}
	switch s.kind {
	case textual:
		return s.s, nil
	case boolean:
		return strconv.FormatBool(s.b), nil
	case signed:
		return strconv.FormatInt(s.i, 10), nil
	case unsigned:
		return strconv.FormatUint(s.u, 10), nil
	case float:
		return strconv.FormatFloat(s.f, 'f', -1, s.bits), nil
	}
	return "", s.mismatch()
}

// signed converts to an integer of the given size. When strict, a fraction is
// an error; otherwise it is cut off.
func (s *source) signed(size int, strict bool) (int64, error) {
	var n int64
	switch s.kind {
	case signed:
		n = s.i
	case unsigned:
		if s.u > math.MaxInt64 {
			return 0, ErrRange
		}
		n = int64(s.u)
	case boolean:
		if s.b {
			n = 1
		}
	case float:
		whole := math.Trunc(s.f)
		// -2^63 is a float64, 2^63-1 is not: hence the uneven comparison.
		if !(whole >= math.MinInt64 && whole < math.MaxInt64) || strict && whole != s.f {
			return 0, ErrRange
		}
		n = int64(whole)
	case textual:
		size, negative, err := s.integer(strict)
		switch {
		case err != nil:
			return 0, err
		case negative && size <= 1<<63:
			n = -int64(size)
		case size <= math.MaxInt64:
			n = int64(size)
		default:
			return 0, ErrRange
		}
	default:
		return 0, s.mismatch()
	}
	if shift := 64 - size; n<<shift>>shift != n {
		return 0, ErrRange
	}
	return n, nil
}

func (s *source) unsigned(size int, strict bool) (uint64, error) {
	var n uint64
	switch s.kind {
	case unsigned:
		n = s.u
	case signed:
		if s.i < 0 {
			return 0, ErrRange
		}
		n = uint64(s.i)
	case boolean:
		if s.b {
			n = 1
		}
	case float:
		whole := math.Trunc(s.f)
		if !(whole >= 0 && whole < math.MaxUint64) || strict && whole != s.f {
			return 0, ErrRange
		}
		n = uint64(whole)
	case textual:
		size, negative, err := s.integer(strict)
		if err != nil {
			return 0, err
		}
		if negative && size != 0 {
			return 0, ErrRange
		}
		n = size
	default:
		return 0, s.mismatch()
	}
	if shift := 64 - size; n<<shift>>shift != n {
		return 0, ErrRange
	}
	return n, nil
}

func (s *source) float(size int) (float64, error) {
	switch s.kind {
	case signed:
		return float64(s.i), nil
	case unsigned:
		return float64(s.u), nil
	case boolean:
		if s.b {
			return 1, nil
		}
		return 0, nil
	case float:
		if size == 32 && !math.IsInf(s.f, 0) && math.IsInf(float64(float32(s.f)), 0) {
			return 0, ErrRange
		}
		return s.f, nil
	case textual:
		f, err := strconv.ParseFloat(strings.TrimSpace(s.s), size)
		if err != nil {
			return 0, reason(err)
		}
		return f, nil
	}
	return 0, s.mismatch()
}

func (s *source) boolean() (bool, error) {
	var n float64
	switch s.kind {
	case boolean:
		return s.b, nil
	case signed:
		n = float64(s.i)
	case unsigned:
		n = float64(s.u)
	case float:
		n = s.f
	case textual:
		switch strings.ToLower(strings.TrimSpace(s.s)) {
		case "1", "t", "true", "y", "yes", "on":
			return true, nil
		case "0", "f", "false", "n", "no", "off":
			return false, nil
		}
		return false, ErrSyntax
	default:
		return false, s.mismatch()
	}
	switch n {
	case 0:
		return false, nil
	case 1:
		return true, nil
	}
	return false, ErrRange
}

func (s *source) duration(strict bool) (time.Duration, error) {
	switch s.kind {
	case signed, unsigned, float:
		n, err := s.signed(64, strict)
		return time.Duration(n), err
	case textual:
		d, err := time.ParseDuration(strings.TrimSpace(s.s))
		if err != nil {
			return 0, ErrSyntax
		}
		return d, nil
	}
	return 0, s.mismatch()
}

// layouts are the date formats that read only one way. 03/04/2025 is not here:
// it is a different day in different countries.
var layouts = []string{
	time.RFC3339,
	time.DateTime,
	time.DateOnly,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02 15:04:05 -0700 MST",
	time.RFC1123Z,
	time.RFC1123,
	time.RFC850,
	time.ANSIC,
	time.UnixDate,
}

// The first and last second that a date with a four-digit year can hold.
// A count of milliseconds since 1970 lands outside, and is refused.
const (
	firstSecond = -62167219200
	lastSecond  = 253402300799
)

// jsonNumber is what json.Number offers: text that stands for a number.
type jsonNumber interface {
	Int64() (int64, error)
	Float64() (float64, error)
}

// time reads a date, or a number of seconds since 1970.
func (s *source) time() (time.Time, error) {
	if n, ok := s.named.(jsonNumber); ok {
		if i, err := n.Int64(); err == nil {
			s = &source{kind: signed, i: i}
		} else if f, err := n.Float64(); err == nil {
			s = &source{kind: float, f: f}
		}
	}
	switch s.kind {
	case signed, unsigned, float:
		seconds, err := s.signed(64, false)
		if err != nil || seconds < firstSecond || seconds > lastSecond {
			return time.Time{}, ErrRange
		}
		// A float64 holds today's date to about a microsecond.
		part := math.Round((s.f - math.Trunc(s.f)) * 1e6)
		return time.Unix(seconds, int64(part)*1e3).UTC(), nil
	case textual:
		text := strings.TrimSpace(s.s)
		for _, layout := range layouts {
			if t, err := time.Parse(layout, text); err == nil {
				return t, nil
			}
		}
		return time.Time{}, ErrSyntax
	}
	return time.Time{}, s.mismatch()
}

func (s *source) mismatch() error {
	if s.kind == null {
		return ErrNil
	}
	return ErrType
}

func reason(err error) error {
	if errors.Is(err, strconv.ErrRange) {
		return ErrRange
	}
	return ErrSyntax
}

// integer reads the whole part of a number such as "12", "-12.50" or "1.25e3".
// It works on the text, so no digit is rounded.
func (s *source) integer(strict bool) (size uint64, negative bool, err error) {
	rest := strings.TrimSpace(s.s)
	if rest != "" && (rest[0] == '-' || rest[0] == '+') {
		negative, rest = rest[0] == '-', rest[1:]
	}
	if !allDigits(rest) {
		if rest, err = wholePart(rest, strict); err != nil {
			return 0, false, err
		}
	}
	if size, err = strconv.ParseUint(rest, 10, 64); err != nil {
		return 0, false, ErrRange
	}
	return size, negative, nil
}

// wholePart moves the decimal point of an unsigned number by its exponent and
// returns the digits before it.
func wholePart(number string, strict bool) (string, error) {
	mantissa, exponent := number, 0
	if i := strings.IndexAny(number, "eE"); i >= 0 {
		n, err := strconv.Atoi(number[i+1:])
		if err != nil && reason(err) == ErrSyntax {
			return "", ErrSyntax
		}
		mantissa, exponent = number[:i], n
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	if !allDigits(whole + fraction) {
		return "", ErrSyntax
	}

	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return "0", nil
	}
	exponent = max(-1<<30, min(1<<30, exponent))
	point := len(digits) - len(fraction) + exponent
	if point > 20 {
		return "", ErrRange // more digits than any 64-bit integer
	}
	if point > len(digits) {
		digits += strings.Repeat("0", point-len(digits))
	}
	point = max(point, 0)
	if strict && strings.Trim(digits[point:], "0") != "" {
		return "", ErrRange
	}
	if point == 0 {
		return "0", nil
	}
	return digits[:point], nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
