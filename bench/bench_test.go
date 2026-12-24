// Package bench compares convert with spf13/cast. It is a module of its own,
// so that convert itself depends on nothing.
package bench

import (
	"testing"

	"github.com/dpanic/convert"
	"github.com/spf13/cast"
)

var (
	text    any = "12345"
	number  any = 12345.0
	list    any = []any{"1", 2, 3.0, "4", 5, 6.0, "7", 8}
	object  any = map[string]any{"a": "1", "b": 2, "c": 3.0, "d": "4"}
	sinkInt int
	sinkStr string
	sinkAny any
)

func BenchmarkTextToInt(b *testing.B) {
	b.Run("convert", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkInt = convert.To[int](text)
		}
	})
	b.Run("cast", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkInt = cast.ToInt(text)
		}
	})
}

func BenchmarkFloatToString(b *testing.B) {
	b.Run("convert", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkStr = convert.To[string](number)
		}
	})
	b.Run("cast", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkStr = cast.ToString(number)
		}
	})
}

func BenchmarkListToInts(b *testing.B) {
	b.Run("convert", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkAny = convert.To[[]int](list)
		}
	})
	b.Run("cast", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkAny = cast.ToIntSlice(list)
		}
	})
}

func BenchmarkMapToStrings(b *testing.B) {
	b.Run("convert", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkAny = convert.To[map[string]string](object)
		}
	})
	b.Run("cast", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			sinkAny = cast.ToStringMapString(object)
		}
	})
}
