package convert

import (
	"encoding/json"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"
)

// agree checks that To gives the same value whenever Try accepts the input.
func agree[T any](t *testing.T, in any) {
	t.Helper()
	strict, err := Try[T](in)
	loose := To[T](in)
	if err == nil && !reflect.DeepEqual(strict, loose) {
		t.Errorf("%#v: Try gives %#v, To gives %#v", in, strict, loose)
	}
	if err != nil && err.Error() == "" {
		t.Errorf("%#v: an error without a message", in)
	}
	// The path without reflection must give what the general one gives.
	for _, strict := range []bool{true, false} {
		fast, ok := quick[T](in, strict)
		if !ok {
			continue
		}
		var slow T
		if err := (mode{strict}).set(reflect.ValueOf(&slow).Elem(), in, 0); err != nil || !reflect.DeepEqual(fast, slow) {
			t.Errorf("%#v: quick gives %#v, the general path %#v (%v)", in, fast, slow, err)
		}
	}
}

func FuzzJSON(f *testing.F) {
	for _, seed := range []string{
		`null`, `"12.5"`, `[1,"2",null,[3]]`, `{"a":{"b":["1",2]},"":null}`, `1e400`, `-0`, `"2026-12-24"`, `"\u0000"`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		for _, numbers := range []bool{false, true} {
			var in any
			dec := json.NewDecoder(strings.NewReader(text))
			if numbers {
				dec.UseNumber()
			}
			if dec.Decode(&in) != nil {
				return
			}
			agree[int](t, in)
			agree[int64](t, in)
			agree[float64](t, in)
			agree[[]string](t, in)
			agree[[]float64](t, in)
			agree[map[string]string](t, in)
			agree[map[string]int](t, in)
			agree[map[string]float64](t, in)
			agree[int8](t, in)
			agree[uint64](t, in)
			agree[string](t, in)
			agree[bool](t, in)
			agree[time.Time](t, in)
			agree[time.Duration](t, in)
			agree[*big.Int](t, in)
			agree[[]int](t, in)
			agree[[]byte](t, in)
			agree[map[string]any](t, in)
			agree[map[int][]string](t, in)
			agree[[]map[string]map[string]bool](t, in)
		}
	})
}

// FuzzIntegerText compares the reading of numbers with exact arithmetic.
func FuzzIntegerText(f *testing.F) {
	for _, seed := range []string{"12", "-12.50", "1.25e3", "9223372036854775807", "9223372036854775808", "0.05e2", "00", "-0.0", "1e-3"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 60 || strings.ContainsAny(text, "/_xXpPbBoO") {
			return // forms that big.Rat reads and this package does not
		}
		if i := strings.IndexAny(text, "eE"); i >= 0 && len(text)-i > 4 {
			return // an exponent too large for exact arithmetic
		}
		exact, ok := new(big.Rat).SetString(strings.TrimSpace(text))
		got, err := Try[int64](text)
		fits := ok && exact.IsInt() && exact.Num().IsInt64()
		if fits != (err == nil) {
			t.Fatalf("%q: error %v, exact value %v", text, err, exact)
		}
		if fits && got != exact.Num().Int64() {
			t.Fatalf("%q = %d, want %s", text, got, exact.Num())
		}
	})
}
