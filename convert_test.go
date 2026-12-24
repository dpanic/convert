package convert

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"net"
	"net/netip"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

type (
	level  int    // a number with a name
	label  string // a string
	status int    // a number with a text of its own
	tree   []tree // a type without a bottom
	broken struct{}
)

func (s status) String() string { return [...]string{"off", "active"}[s] }

func (broken) Value() (any, error)          { return nil, errors.New("no value") }
func (broken) MarshalText() ([]byte, error) { return nil, errors.New("no text") }

// check runs To and Try, which must agree whenever Try succeeds.
func check[T any](t *testing.T, name string, in any, want T, wantErr error) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		if got := To[T](in); !reflect.DeepEqual(got, want) {
			t.Errorf("To[%T](%#v) = %#v, want %#v", want, in, got, want)
		}
		got, err := Try[T](in)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Try[%T](%#v) error = %v, want %v", want, in, err, wantErr)
		}
		if err == nil && !reflect.DeepEqual(got, want) {
			t.Errorf("Try[%T](%#v) = %#v, want %#v", want, in, got, want)
		}
		var zero T
		if err != nil && !reflect.DeepEqual(got, zero) {
			t.Errorf("Try[%T](%#v) = %#v beside an error, want the zero value", want, in, got)
		}
	})
}

func TestInteger(t *testing.T) {
	five := 5
	deep := &five
	check(t, "int", 5, 5, nil)
	check(t, "int8", int8(-5), -5, nil)
	check(t, "int16", int16(5), 5, nil)
	check(t, "int32", int32(5), 5, nil)
	check(t, "int64", int64(5), 5, nil)
	check(t, "uint", uint(5), 5, nil)
	check(t, "uint8", uint8(5), 5, nil)
	check(t, "uint16", uint16(5), 5, nil)
	check(t, "uint32", uint32(5), 5, nil)
	check(t, "uint64", uint64(5), 5, nil)
	check(t, "bool", true, 1, nil)
	check(t, "named", level(5), 5, nil)
	check(t, "enum with String", status(1), 1, nil)
	check(t, "pointer", &five, 5, nil)
	check(t, "pointer to a pointer", &deep, 5, nil)
	check(t, "whole float", 5.0, 5, nil)
	check(t, "float32", float32(5), 5, nil)
	check(t, "json.Number", json.Number("5"), 5, nil)
	check(t, "bytes", []byte("5"), 5, nil)
	check(t, "sql.NullInt64", sql.NullInt64{Int64: 5, Valid: true}, 5, nil)
	check(t, "big.Int", big.NewInt(5), 5, nil)
	check(t, "duration in nanoseconds", time.Second, 1_000_000_000, nil)

	check(t, "text", "5", 5, nil)
	check(t, "text with spaces", " +5\n", 5, nil)
	check(t, "text with a zero fraction", "5.00", 5, nil)
	check(t, "text with an exponent", "1.25e3", 1250, nil)
	check(t, "text with a negative exponent", "1200e-2", 12, nil)
	check(t, "zero with a huge exponent", "0e999999999999", 0, nil)
	check(t, "negative zero", "-0", 0, nil)
	check(t, "every digit counts", "9007199254740993.0", int64(9007199254740993), nil)
	check(t, "largest", "9223372036854775807", int64(math.MaxInt64), nil)
	check(t, "smallest", "-9223372036854775808", int64(math.MinInt64), nil)

	check(t, "fraction", 5.9, 5, ErrRange)
	check(t, "text with a fraction", "-5.9", -5, ErrRange)
	check(t, "small fraction", "0.05", 0, ErrRange)
	check(t, "too large float", 1e30, 0, ErrRange)
	check(t, "float just above", float64(math.MaxInt64), int64(0), ErrRange)
	check(t, "not a number", math.NaN(), 0, ErrRange)
	check(t, "infinity", math.Inf(1), 0, ErrRange)
	check(t, "too large text", "9223372036854775808", int64(0), ErrRange)
	check(t, "huge exponent", "1e999999999999", 0, ErrRange)
	check(t, "too large uint64", uint64(math.MaxUint64), int64(0), ErrRange)
	check(t, "300 in int8", 300, int8(0), ErrRange)
	check(t, "300 as text in int8", "300", int8(0), ErrRange)
	check(t, "-128 in int8", -128, int8(-128), nil)

	for _, text := range []string{"", " ", "abc", "5 apples", "1,000", "0x10", "1_000", ".", "-", "1e", "e5", "1.2.3", "--5", "٥"} {
		check(t, "text "+text, text, 0, ErrSyntax)
	}
	check(t, "nil", nil, 0, ErrNil)
	check(t, "nil pointer", (*int)(nil), 0, ErrNil)
	check(t, "sql null", sql.NullInt64{}, 0, ErrNil)
	check(t, "struct", struct{ A int }{5}, 0, ErrType)
	check(t, "list", []int{5}, 0, ErrType)
	check(t, "failing Valuer and text", broken{}, 0, ErrType)
}

func TestUnsigned(t *testing.T) {
	check(t, "int", 5, uint(5), nil)
	check(t, "largest", "18446744073709551615", uint64(math.MaxUint64), nil)
	check(t, "same type", uint64(math.MaxUint64), uint64(math.MaxUint64), nil)
	check(t, "bool", true, uint8(1), nil)
	check(t, "float", 255.0, uint8(255), nil)
	check(t, "negative zero text", "-0.0", uint(0), nil)
	check(t, "negative", -5, uint(0), ErrRange)
	check(t, "negative text", "-5", uint(0), ErrRange)
	check(t, "negative float", -5.0, uint(0), ErrRange)
	check(t, "too large float", 1e20, uint64(0), ErrRange)
	check(t, "too large", 256, uint8(0), ErrRange)
	check(t, "text", "abc", uint(0), ErrSyntax)
	check(t, "nil", nil, uint(0), ErrNil)
}

func TestFloat(t *testing.T) {
	check(t, "int", 5, 5.0, nil)
	check(t, "uint8", uint8(5), 5.0, nil)
	check(t, "bool", true, 1.0, nil)
	check(t, "false", false, 0.0, nil)
	check(t, "text", " 1.5 ", 1.5, nil)
	check(t, "json.Number", json.Number("1.5"), 1.5, nil)
	check(t, "float32 target", 1.5, float32(1.5), nil)
	check(t, "infinity stays", math.Inf(1), float32(math.Inf(1)), nil)
	check(t, "too large for float32", 1e300, float32(0), ErrRange)
	check(t, "too large text", "1e999", 0.0, ErrRange)
	check(t, "decimal comma", "1,5", 0.0, ErrSyntax)
	check(t, "nil", nil, 0.0, ErrNil)
}

func TestBool(t *testing.T) {
	for _, in := range []any{true, 1, uint8(1), 1.0, "1", "t", "TRUE", "yes", " On ", "Y", []byte("true"), json.Number("1")} {
		check(t, "true", in, true, nil)
	}
	for _, in := range []any{false, 0, uint8(0), 0.0, "0", "f", "False", "no", "OFF", "n"} {
		check(t, "false", in, false, nil)
	}
	check(t, "2", 2, false, ErrRange)
	check(t, "word", "maybe", false, ErrSyntax)
	check(t, "empty", "", false, ErrSyntax)
	check(t, "nil", nil, false, ErrNil)
	check(t, "list", []bool{true}, false, ErrType)
}

func TestString(t *testing.T) {
	check(t, "string", "a", "a", nil)
	check(t, "spaces stay", " a ", " a ", nil)
	check(t, "int", -5, "-5", nil)
	check(t, "uint64", uint64(math.MaxUint64), "18446744073709551615", nil)
	check(t, "bool", true, "true", nil)
	check(t, "float", 1e21, "1000000000000000000000", nil)
	check(t, "float32 stays short", float32(0.1), "0.1", nil)
	check(t, "bytes", []byte("abc"), "abc", nil)
	check(t, "json.RawMessage", json.RawMessage(`{"a":1}`), `{"a":1}`, nil)
	check(t, "enum", status(1), "active", nil)
	check(t, "pointer to an enum", pointer(status(1)), "active", nil)
	check(t, "error", errors.New("boom"), "boom", nil)
	check(t, "time", time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC), "2026-12-24T16:00:00Z", nil)
	check(t, "duration", 90*time.Second, "1m30s", nil)
	check(t, "ip", net.IPv4(10, 0, 0, 1), "10.0.0.1", nil)
	check(t, "url", &url.URL{Scheme: "https", Host: "go.dev"}, "https://go.dev", nil)
	check(t, "sql.NullString", sql.NullString{String: "a", Valid: true}, "a", nil)
	check(t, "named target", "a", label("a"), nil)
	check(t, "nil", nil, "", ErrNil)
	check(t, "struct is only printed", struct{ A int }{5}, "{5}", ErrType)
	check(t, "list is only printed", []int{1, 2}, "[1 2]", ErrType)
	check(t, "failing text is only printed", broken{}, "{}", ErrType)
}

func TestTime(t *testing.T) {
	want := time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC)
	for _, in := range []any{
		want, &want,
		"2026-12-24T16:30:00Z", "2026-12-24 16:30:00", "2026-12-24T16:30:00", " 2026-12-24 16:30:00Z ",
		want.Unix(), float64(want.Unix()), json.Number("1798129800"),
		sql.NullTime{Time: want, Valid: true},
	} {
		check(t, "same moment", in, want, nil)
	}
	check(t, "date", "2026-12-24", time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), nil)
	check(t, "part of a second", 1.5, time.Unix(1, 5e8).UTC(), nil)
	check(t, "before 1970", -1.5, time.Unix(-2, 5e8).UTC(), nil)
	check(t, "json.Number with a fraction", json.Number("1.5"), time.Unix(1, 5e8).UTC(), nil)
	check(t, "milliseconds", want.UnixMilli(), time.Time{}, ErrRange)
	check(t, "not a number", math.NaN(), time.Time{}, ErrRange)
	check(t, "day or month first", "03/04/2026", time.Time{}, ErrSyntax)
	check(t, "bool", true, time.Time{}, ErrType)
	check(t, "nil", nil, time.Time{}, ErrNil)
}

func TestDuration(t *testing.T) {
	check(t, "text", " 1m30s ", 90*time.Second, nil)
	check(t, "nanoseconds", 1500, 1500*time.Nanosecond, nil)
	check(t, "same type", time.Hour, time.Hour, nil)
	check(t, "a number without a unit", "90", time.Duration(0), ErrSyntax)
	check(t, "bool", true, time.Duration(0), ErrType)
	check(t, "nil", nil, time.Duration(0), ErrNil)
}

func TestUnmarshalText(t *testing.T) {
	addr := netip.MustParseAddr("10.0.0.1")
	check(t, "address", "10.0.0.1", addr, nil)
	check(t, "address from net.IP", net.IPv4(10, 0, 0, 1), addr, nil)
	check(t, "bad address", "10.0.0", netip.Addr{}, ErrSyntax)
	check(t, "big.Int", 5, *big.NewInt(5), nil)
	check(t, "pointer to big.Int", "5", big.NewInt(5), nil)
	check(t, "map with address keys", map[string]any{"10.0.0.1": "80"}, map[netip.Addr]int{addr: 80}, nil)
	check(t, "nil", nil, netip.Addr{}, ErrNil)
	check(t, "list", []int{1}, netip.Addr{}, ErrType)
}

func TestPointer(t *testing.T) {
	check(t, "new", "5", pointer(5), nil)
	check(t, "nil", nil, (*int)(nil), nil)
	check(t, "bad", "abc", (*int)(nil), ErrSyntax)
	same := pointer(5)
	if To[*int](same) != same {
		t.Error("a pointer of the wanted type was not passed on")
	}
}

func TestSlice(t *testing.T) {
	check(t, "mixed", []any{1, "2", 3.0, uint8(4)}, []int{1, 2, 3, 4}, nil)
	check(t, "strings", []string{"1", "2"}, []float64{1, 2}, nil)
	check(t, "array", [2]string{"1", "2"}, []int{1, 2}, nil)
	check(t, "pointers", []*string{pointer("a"), nil}, []string{"a", ""}, ErrNil)
	check(t, "nested", []any{[]string{"1"}, []any{2, "3"}}, [][]int{{1}, {2, 3}}, nil)
	check(t, "one bad", []any{"1", "x", "3"}, []int{1, 0, 3}, ErrSyntax)
	check(t, "one value", "5", []int{5}, nil)
	check(t, "one value two levels down", 5, [][]int{{5}}, nil)
	check(t, "one bad value", "x", []int(nil), ErrSyntax)
	check(t, "one map", map[string]any{"a": 1}, []map[string]int{{"a": 1}}, nil)
	check(t, "a map is no text", map[string]any{"a": 1}, []string(nil), ErrType)
	check(t, "empty", []any{}, []int{}, nil)
	check(t, "nil", nil, []int(nil), nil)
	check(t, "nil slice", []string(nil), []int(nil), nil)
	check(t, "text to bytes", "abc", []byte("abc"), nil)
	check(t, "bytes to one string", []byte("abc"), []string{"abc"}, nil)
	check(t, "any", []int{1, 2}, []any{1, 2}, nil)
	check(t, "bottomless type", 5, tree(nil), ErrType)
}

func TestMap(t *testing.T) {
	check(t, "values", map[string]any{"a": "1", "b": 2}, map[string]int{"a": 1, "b": 2}, nil)
	check(t, "yaml", map[any]any{"a": 1, 2: true}, map[string]string{"a": "1", "2": "true"}, nil)
	check(t, "keys", map[string]string{"1": "a"}, map[int]string{1: "a"}, nil)
	check(t, "url.Values", url.Values{"id": {"1", "2"}}, map[string][]int{"id": {1, 2}}, nil)
	check(t, "nested", map[string]any{"a": map[string]any{"b": "1.5"}}, map[string]map[string]float64{"a": {"b": 1.5}}, nil)
	check(t, "bad value", map[string]any{"a": "x", "b": 1}, map[string]int{"a": 0, "b": 1}, ErrSyntax)
	check(t, "bad key", map[string]int{"x": 1, "2": 2}, map[int]int{2: 2}, ErrSyntax)
	check(t, "empty list from PHP", []any{}, map[string]int{}, nil)
	check(t, "list", []any{1}, map[string]int(nil), ErrType)
	check(t, "text", "a", map[string]int(nil), ErrType)
	check(t, "nil", nil, map[string]int(nil), nil)
	check(t, "nil map", map[string]any(nil), map[string]int(nil), nil)
	check(t, "two keys become the same", map[any]any{1: 5, "1": 5}, map[int]int{1: 5}, ErrDuplicate)
}

func TestInterface(t *testing.T) {
	check(t, "any", 5, any(5), nil)
	check(t, "nil", nil, any(nil), nil)
	if _, err := Try[error](5); !errors.Is(err, ErrType) {
		t.Errorf("5 became an error: %v", err)
	}
}

func TestResultIsACopy(t *testing.T) {
	in := map[string]string{"a": "b"}
	To[map[string]string](in)["a"] = "changed"
	ToMapOfStrings(in)["a"] = "changed"
	list := []string{"a"}
	To[[]string](list)[0] = "changed"
	bytes := []byte("a")
	To[[]byte](bytes)[0] = 'b'
	if in["a"] != "b" || list[0] != "a" || bytes[0] != 'a' {
		t.Errorf("the input changed with the result: %v %v %s", in, list, bytes)
	}
}

func TestSelfReference(t *testing.T) {
	loop := []any{nil}
	loop[0] = loop
	if _, err := Try[tree](loop); !errors.Is(err, ErrType) {
		t.Errorf("a list that holds itself: %v, want ErrType", err)
	}
	type self *self
	var p self
	p = &p
	if _, err := Try[int](p); !errors.Is(err, ErrType) {
		t.Errorf("a pointer to itself: %v, want ErrType", err)
	}
}

func TestOr(t *testing.T) {
	if got := Or("80", 8080); got != 80 {
		t.Errorf("Or(80) = %d", got)
	}
	if got := Or("", 8080); got != 8080 {
		t.Errorf("Or with empty text = %d, want the fallback", got)
	}
}

func TestErrorMessage(t *testing.T) {
	long := strings.Repeat("š", 100)
	type row = map[string]any
	tests := []struct {
		name string
		try  func() error
		path string
		want string
	}{
		{"value", func() error { _, err := Try[int]("abc"); return err }, "", `convert: "abc" is not a number`},
		{"nil", func() error { _, err := Try[int](nil); return err }, "", `convert: nil is not a number`},
		{"nil time", func() error { _, err := Try[time.Time](nil); return err }, "", `convert: nil is not a time`},
		{"nil string", func() error { _, err := Try[string](nil); return err }, "", `convert: nil is not a string`},
		{"range", func() error { _, err := Try[uint8](300); return err }, "", `convert: 300 does not fit uint8`},
		{"bool", func() error { _, err := Try[bool]("maybe"); return err }, "", `convert: "maybe" is not a boolean`},
		{"duration", func() error { _, err := Try[time.Duration]("90"); return err }, "", `convert: "90" is not a duration`},
		{"address", func() error { _, err := Try[netip.Addr]("x"); return err }, "", `convert: "x" is not a valid netip.Addr`},
		{"type", func() error { _, err := Try[int]([]string{"a"}); return err }, "", `convert: []string does not convert to int`},
		{"cut", func() error { _, err := Try[int](long); return err }, "", `convert: "` + strings.Repeat("š", 40) + `..." is not a number`},
		{"list", func() error { _, err := Try[[]int]([]any{1, "x"}); return err }, "[1]", `convert: [1]: "x" is not a number`},
		{"list of maps", func() error {
			_, err := Try[[]map[string]float64]([]any{row{}, row{}, row{}, row{"price": "abc"}})
			return err
		}, "[3].price", `convert: [3].price: "abc" is not a number`},
		{"map of lists", func() error {
			_, err := Try[map[string]map[string][]int](row{"shop": row{"unit price": []any{1, "x"}}})
			return err
		}, `shop["unit price"][1]`, `convert: shop["unit price"][1]: "x" is not a number`},
		{"number key", func() error { _, err := Try[map[int]int](map[int]string{7: "x"}); return err }, "[7]", `convert: [7]: "x" is not a number`},
		{"empty key", func() error { _, err := Try[map[string]int](row{"": "x"}); return err }, `[""]`, `convert: [""]: "x" is not a number`},
		{"same key twice", func() error { _, err := Try[map[int]int](map[any]any{1: 1, 1.0: 1}); return err }, "[1]", `convert: [1]: two keys become the same`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.try()
			var located *Error
			if !errors.As(err, &located) {
				t.Fatalf("got %T (%v), want *Error", err, err)
			}
			if located.Path != tt.path {
				t.Errorf("path %q, want %q", located.Path, tt.path)
			}
			if err.Error() != tt.want {
				t.Errorf("got  %s\nwant %s", err, tt.want)
			}
		})
	}
}

func TestNamedFunctions(t *testing.T) {
	list := []any{"1", 0}
	object := map[string]any{"a": 1}
	tests := []struct {
		name      string
		got, want any
	}{
		{"ToString", ToString(1), "1"},
		{"ToInt", ToInt("1"), 1},
		{"ToInt64", ToInt64("1"), int64(1)},
		{"ToFloat", ToFloat("1"), 1.0},
		{"ToBool", ToBool("1"), true},
		{"ToStringP", *ToStringP(1), "1"},
		{"ToIntP", *ToIntP(nil), 0},
		{"ToInt64P", *ToInt64P("1"), int64(1)},
		{"ToBoolP", *ToBoolP("1"), true},
		{"ToFloat32P", *ToFloat32P("1"), float32(1)},
		{"ToFloat64P", *ToFloat64P("1"), 1.0},
		{"ToSliceOfString", ToSliceOfString(list), []string{"1", "0"}},
		{"ToSliceOfFloat", ToSliceOfFloat(list), []float64{1, 0}},
		{"ToSliceOfBool", ToSliceOfBool(list), []bool{true, false}},
		{"ToSliceOfMap", ToSliceOfMap([]any{object, "x"}), []map[string]string{{"a": "1"}, {}}},
		{"ToSliceOfMap of nil", ToSliceOfMap(nil), []map[string]string{}},
		{"ToSliceOfMapOfInterfaces", ToSliceOfMapOfInterfaces([]map[string]string{{"a": "1"}}), []map[string]any{{"a": "1"}}},
		{"ToMapOfStrings", ToMapOfStrings(object), map[string]string{"a": "1"}},
		{"ToMapOfStrings of nil", ToMapOfStrings(nil), map[string]string{}},
		{"ToMapOfInterfaces", ToMapOfInterfaces(map[string]string{"a": "b"}), map[string]any{"a": "b"}},
		{"ToMapOfStruct", ToMapOfStruct[url.URL](map[string]any{"a": url.URL{Host: "go.dev"}}), map[string]url.URL{"a": {Host: "go.dev"}}},
	}
	for _, tt := range tests {
		if !reflect.DeepEqual(tt.got, tt.want) {
			t.Errorf("%s = %#v, want %#v", tt.name, tt.got, tt.want)
		}
	}
}
