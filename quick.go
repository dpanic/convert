package convert

// quick converts between the most common types without reflection. It reports
// false for everything else and for every failure: the general path then does
// the work again and names the error.
func quick[T any](v any, strict bool) (T, bool) {
	var out T
	ok := false
	switch out := any(&out).(type) {
	case *string, *int, *int64, *float64, *bool:
		ok = quickScalar(out, v, strict)
	case *[]string:
		*out, ok = quickSlice[string](v, strict)
	case *[]int:
		*out, ok = quickSlice[int](v, strict)
	case *[]float64:
		*out, ok = quickSlice[float64](v, strict)
	case *map[string]string:
		*out, ok = quickMap[string](v, strict)
	case *map[string]int:
		*out, ok = quickMap[int](v, strict)
	case *map[string]float64:
		*out, ok = quickMap[float64](v, strict)
	}
	return out, ok
}

func quickScalar(out, v any, strict bool) bool {
	var src source
	if !src.basic(v) {
		return false
	}
	var err error
	switch out := out.(type) {
	case *string:
		*out, err = src.text()
	case *int:
		var n int64
		n, err = src.signed(intBits, strict)
		*out = int(n)
	case *int64:
		*out, err = src.signed(64, strict)
	case *float64:
		*out, err = src.float(64)
	case *bool:
		*out, err = src.boolean()
	}
	return err == nil
}

func quickSlice[E any](v any, strict bool) ([]E, bool) {
	list, ok := v.([]any)
	if !ok || list == nil {
		return nil, false
	}
	out := make([]E, len(list))
	for i, item := range list {
		if !quickScalar(&out[i], item, strict) {
			if strict {
				return nil, false
			}
			out[i] = To[E](item)
		}
	}
	return out, true
}

func quickMap[E any](v any, strict bool) (map[string]E, bool) {
	object, ok := v.(map[string]any)
	if !ok || object == nil {
		return nil, false
	}
	out := make(map[string]E, len(object))
	for key, item := range object {
		var value E
		if !quickScalar(&value, item, strict) {
			if strict {
				return nil, false
			}
			value = To[E](item)
		}
		out[key] = value
	}
	return out, true
}
