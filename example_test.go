package convert_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/dpanic/convert"
)

// An API that cannot decide whether a price is a number or a string.
func Example() {
	var reply map[string]any
	_ = json.Unmarshal([]byte(`{"id": "42", "prices": [10, "12.5", null], "active": 1}`), &reply)

	fmt.Println(convert.To[int](reply["id"]))
	fmt.Println(convert.To[[]float64](reply["prices"]))
	fmt.Println(convert.To[bool](reply["active"]))
	// Output:
	// 42
	// [10 12.5 0]
	// true
}

func ExampleTry() {
	rows := []any{
		map[string]any{"price": 10},
		map[string]any{"price": "12.5"},
		map[string]any{"price": "abc"},
	}
	_, err := convert.Try[[]map[string]float64](rows)
	fmt.Println(err)
	fmt.Println(errors.Is(err, convert.ErrSyntax))
	// Output:
	// convert: [2].price: "abc" is not a number
	// true
}

func ExampleTry_range() {
	_, err := convert.Try[uint8](300)
	fmt.Println(err)
	// Output: convert: 300 does not fit uint8
}

func ExampleOr() {
	query, _ := url.ParseQuery("page=3&size=many")
	fmt.Println(convert.Or(query.Get("page"), 1))
	fmt.Println(convert.Or(query.Get("size"), 50))
	fmt.Println(convert.Or(query.Get("wait"), 5*time.Second))
	// Output:
	// 3
	// 50
	// 5s
}

func ExampleTo_time() {
	fmt.Println(convert.To[time.Time]("2026-12-24 16:30:00"))
	fmt.Println(convert.To[time.Time](1798129800))
	// Output:
	// 2026-12-24 16:30:00 +0000 UTC
	// 2026-12-24 16:30:00 +0000 UTC
}
