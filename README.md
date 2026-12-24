# convert

[![Go Reference](https://pkg.go.dev/badge/github.com/dpanic/convert.svg)](https://pkg.go.dev/github.com/dpanic/convert)
[![Test](https://github.com/dpanic/convert/actions/workflows/test.yml/badge.svg)](https://github.com/dpanic/convert/actions/workflows/test.yml)

Turn loosely typed values into the Go type you ask for, and find out exactly which one was wrong.

```go
rows := []any{
	map[string]any{"price": 10},
	map[string]any{"price": "12.5"},
}
prices, err := convert.Try[[]map[string]float64](rows)
// prices: [map[price:10] map[price:12.5]]

rows = append(rows, map[string]any{"price": "abc"})
prices, err = convert.Try[[]map[string]float64](rows)
// err: convert: [2].price: "abc" is not a number
```

One call replaces the loops and type switches, and the error names the exact element.

Go is strictly typed, and most of the time you should keep it that way. This package is for the edges where the input does not play along: JSON in which a number is sometimes a string, query parameters, spreadsheet cells, YAML, rows scanned into `any`.

## Install

```sh
go get github.com/dpanic/convert
```

Go 1.22 or newer. No dependencies.

## Three functions

```go
convert.To[int]("42")      // 42
convert.To[int]("abc")     // 0: never fails
convert.Try[int]("abc")    // 0, error: "abc" is not a number
convert.Or("abc", 1)       // 1: your own fallback
```

| | A value that does not convert | A fraction into an integer | A number that does not fit |
|---|---|---|---|
| `To[T](v)` | zero value, in place | cut off | 0 |
| `Try[T](v)` | error with its path | error | error |
| `Or(v, fallback)` | the fallback | the fallback | the fallback |

`Or` fits query parameters: `page := convert.Or(r.URL.Query().Get("page"), 1)`.

`To` keeps the good elements of a list: `[]any{"1", "x", "3"}` becomes `[]int{1, 0, 3}`.

## What converts

`T` can be any of these, and slices, maps and pointers of them, nested as deep as you need:

| Target | Accepts |
|---|---|
| integers, floats | any number, numeric text (`" 42 "`, `"12.50"`, `"1e3"`), `json.Number`, booleans |
| `bool` | `true`/`false`, `1`/`0`, `yes`/`no`, `on`/`off`, `t`/`f`, `y`/`n` in any case |
| `string` | numbers, booleans, `[]byte`, anything with `MarshalText`, `String` or `Error` |
| `time.Time` | RFC 3339, `2006-01-02 15:04:05`, `2006-01-02`, RFC 1123 and a few more; seconds since 1970 |
| `time.Duration` | `"1m30s"`, nanoseconds |
| types with `UnmarshalText` | text: `netip.Addr`, `big.Int`, most UUID types |

The input can also be a pointer, a named type or a `sql.Null` value.

A few rules worth knowing:

- One value becomes a list of one: `To[[]int]("5")` is `[]int{5}`.
- An empty list becomes an empty map, because that is how PHP writes one.
- `"1,5"`, `"1,000"` and `"03/04/2026"` are refused. They mean different things in different countries.
- A time in milliseconds is refused rather than read as a year far in the future.
- Integers are read digit by digit, never through a float: `"9007199254740993"` stays exact.

## Errors

```go
var bad *convert.Error
if errors.As(err, &bad) {
	bad.Path  // [2].price
	bad.Value // "abc"
	bad.Want  // float64
}
errors.Is(err, convert.ErrSyntax) // or ErrRange, ErrType, ErrNil, ErrDuplicate
```

The message shows up to 40 characters of the value. Keep that in mind before you log it.

## Speed

About the same as [spf13/cast](https://github.com/spf13/cast) for single values and maps, and faster for lists, on a Ryzen 9 7900X. Run it yourself: `cd bench && go test -bench .`

## Coming from v0

All functions are still here (`ToInt`, `ToSliceOfString`, `ToMapOfStrings` and the rest) and now follow the rules of `To`. What changed:

- `ToMapOfInterfaces(map[string]string)` and a nil inside `[]*string` no longer panic.
- Unsigned integers, pointers, named types and `json.Number` convert. They used to give 0.
- `ToInt("12.5")` is 12 and `ToInt(true)` is 1. Both used to be 0.
- A number that does not fit gives 0, not the largest or a meaningless one.
- `ToString` writes a time as RFC 3339 and `[]byte` as text.
- An empty list gives an empty slice, not nil. A single value gives a list of one.
- Maps are copied, so writing to the result does not change the input.

## License

[MIT](LICENSE)

If convert saved you a type switch, a star helps others find it.
