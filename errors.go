package convert

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// The reasons a conversion fails. Test for them with [errors.Is].
var (
	ErrNil       = errors.New("value is nil")
	ErrType      = errors.New("types do not convert")
	ErrSyntax    = errors.New("text cannot be read")
	ErrRange     = errors.New("value does not fit")
	ErrDuplicate = errors.New("two keys become the same")
)

// Error says what could not be converted, and where it was. Its message shows
// up to 40 characters of the value: mind that before logging it.
type Error struct {
	Path  string       // place inside the input, such as "[3].price"; empty for the input itself
	Value any          // the value found there
	Want  reflect.Type // the type it should have become
	Err   error        // one of the reasons above, possibly wrapped
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Error() string {
	where := "convert: "
	if e.Path != "" {
		where += e.Path + ": "
	}
	switch {
	case errors.Is(e.Err, ErrNil):
		return where + "nil is not " + describe(e.Want)
	case errors.Is(e.Err, ErrSyntax):
		return where + show(e.Value) + " is not " + describe(e.Want)
	case errors.Is(e.Err, ErrRange):
		return where + show(e.Value) + " does not fit " + e.Want.String()
	case errors.Is(e.Err, ErrDuplicate):
		return where + e.Err.Error()
	default:
		return fmt.Sprintf("%s%T does not convert to %s", where, e.Value, e.Want)
	}
}

func describe(t reflect.Type) string {
	switch t {
	case timeType:
		return "a time"
	case durationType:
		return "a duration"
	}
	if !reflect.PointerTo(t).Implements(unmarshalerType) {
		switch t.Kind() {
		case reflect.Bool:
			return "a boolean"
		case reflect.String:
			return "a string"
		case reflect.Float32, reflect.Float64,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return "a number"
		}
	}
	return "a valid " + t.String()
}

// show prints a value for a message, cut to a readable length.
func show(v any) string {
	const longest = 40
	src := read(v)
	text, err := src.text()
	if err != nil {
		return fmt.Sprintf("%T", v)
	}
	if r := []rune(text); len(r) > longest {
		text = string(r[:longest]) + "..."
	}
	if src.kind == textual {
		return strconv.Quote(text)
	}
	return text
}

// at puts a step in front of the path of err.
func at(step string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		if e.Path != "" && !strings.HasPrefix(e.Path, "[") {
			e.Path = "." + e.Path
		}
		e.Path = step + e.Path
	}
	return err
}

func index(i int) string { return "[" + strconv.Itoa(i) + "]" }

// member names a map entry: price, or ["unit price"] when it is not a plain word.
func member(key any) string {
	src := read(key)
	text, _ := src.text()
	if src.kind != textual {
		return "[" + text + "]"
	}
	for i, r := range text {
		letter := r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !letter && (i == 0 || r < '0' || r > '9') {
			return "[" + strconv.Quote(text) + "]"
		}
	}
	if text == "" {
		return `[""]`
	}
	return text
}
