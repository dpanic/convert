package convert

// The functions below name one target type each. They follow the rules of [To].

func ToString(v any) string   { return To[string](v) }
func ToInt(v any) int         { return To[int](v) }
func ToInt64(v any) int64     { return To[int64](v) }
func ToFloat(v any) float64   { return To[float64](v) }
func ToBool(v any) bool       { return To[bool](v) }
func ToStringP(v any) *string { return pointer(ToString(v)) }
func ToIntP(v any) *int       { return pointer(ToInt(v)) }
func ToInt64P(v any) *int64   { return pointer(ToInt64(v)) }
func ToBoolP(v any) *bool     { return pointer(ToBool(v)) }

func ToFloat32P(v any) *float32 { return pointer(To[float32](v)) }
func ToFloat64P(v any) *float64 { return pointer(ToFloat(v)) }

func ToSliceOfString(v any) []string { return To[[]string](v) }
func ToSliceOfFloat(v any) []float64 { return To[[]float64](v) }
func ToSliceOfBool(v any) []bool     { return To[[]bool](v) }

// ToSliceOfMap never returns nil, and neither is any map in it.
func ToSliceOfMap(v any) []map[string]string { return maps[string](v) }

// ToSliceOfMapOfInterfaces never returns nil, and neither is any map in it.
func ToSliceOfMapOfInterfaces(v any) []map[string]any { return maps[any](v) }

// ToMapOfStrings never returns nil.
func ToMapOfStrings(v any) map[string]string { return ToMapOfStruct[string](v) }

// ToMapOfInterfaces never returns nil.
func ToMapOfInterfaces(v any) map[string]any { return ToMapOfStruct[any](v) }

// ToMapOfStruct never returns nil.
func ToMapOfStruct[T any](v any) map[string]T {
	if out := To[map[string]T](v); out != nil {
		return out
	}
	return map[string]T{}
}

func maps[T any](v any) []map[string]T {
	out := To[[]map[string]T](v)
	if out == nil {
		return []map[string]T{}
	}
	for i := range out {
		if out[i] == nil {
			out[i] = map[string]T{}
		}
	}
	return out
}

func pointer[T any](v T) *T { return &v }
