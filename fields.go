package resp

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
)

// OnlyFields extracts only the specified fields from the provided
// data and returns them as an `R` map. This function is useful
// for creating JSON responses with a subset of the original data.
// The operation can be performed on a single object, a slice of
// objects, an array of objects, or a map. When a slice or an array
// is provided, the function returns a slice of `R` maps. If the data
// is not a struct, slice/array of structs, or map with string keys,
// it returns the original data unchanged.
//
// Parameters:
//   - data: The input data from which fields will be extracted. It
//     can be a struct, a slice/array of structs, or a map with
//     string keys (`map[string]any`).
//   - fields: A list of field names to include in the resulting map.
//
// Returns:
//   - An `R` map containing only the specified fields from the input
//     data, a slice of `R` maps if the input data is a slice or an array,
//     or the original input data unchanged if it is not a struct, a map
//     with string keys, or a slice/array of structs.
//
// Example Usage:
// The following example demonstrates how to use `OnlyFields` to create
// a JSON response that includes only specific fields from a user object.
//
//	import (
//		"net/http"
//		"github.com/goloop/resp/v2"
//	)
//
//	type User struct {
//		ID       int
//		Email    string
//		Password string
//		IsActive bool
//	}
//
//	func UserData(w http.ResponseWriter, r *http.Request) {
//		user := User{
//			ID:       1,
//			Email:    "user_a@example.com",
//			Password: "secret",
//			IsActive: true,
//		}
//		data := resp.OnlyFields(user, "ID", "Email", "IsActive")
//		if err := resp.JSON(w, data); err != nil {
//			// handle error
//		}
//	}
//
//	func UserList(w http.ResponseWriter, r *http.Request) {
//		users := []User{
//		    {
//			    ID:       1,
//			    Email:    "user_a@example.com",
//			    Password: "secret",
//			    IsActive: true,
//		    },
//		    {
//			    ID:       2,
//			    Email:    "user_b@example.com",
//			    Password: "secret",
//			    IsActive: true,
//		    },
//		}
//		data := resp.OnlyFields(users, "ID", "Email", "IsActive")
//		if err := resp.JSON(w, data); err != nil {
//			// handle error
//		}
//	}
func OnlyFields(data any, fields ...string) any {
	return filterFields(data, fields, true)
}

// ExcludeFields removes the specified fields from the provided data
// and returns the remaining fields as an `R` map. This function is
// useful for creating JSON responses without sensitive or unwanted
// fields from the original data. The operation can be performed on
// a single object, a slice of objects, an array of objects, or a map.
// When a slice or an array is provided, the function returns a slice of
// `R` maps. If the data is not a struct, slice/array of structs, or map
// with string keys, it returns the original data unchanged.
//
// Parameters:
//   - data: The input data from which fields will be excluded. It
//     can be a struct, a slice/array of structs, or a map with
//     string keys (`map[string]any`).
//   - fields: A list of field names to exclude from the resulting map.
//
// Returns:
//   - An `R` map containing the fields from the input data except
//     the specified fields, a slice of `R` maps if the input data
//     is a slice or an array, or the original input data unchanged
//     if it is not a struct, a map with string keys, or a slice/array
//     of structs.
//
// Example Usage:
// The following example demonstrates how to use `ExcludeFields` to create
// a JSON response that excludes specific fields from a user object.
//
//	import (
//		"net/http"
//		"github.com/goloop/resp/v2"
//	)
//
//	type User struct {
//		ID       int
//		Email    string
//		Password string
//		IsActive bool
//	}
//
//	func UserData(w http.ResponseWriter, r *http.Request) {
//		user := User{
//			ID:       1,
//			Email:    "user_a@example.com",
//			Password: "secret",
//			IsActive: true,
//		}
//		data := resp.ExcludeFields(user, "Password")
//		if err := resp.JSON(w, data); err != nil {
//			// handle error
//		}
//	}
//
//	func UserList(w http.ResponseWriter, r *http.Request) {
//	 	users := []User{
//		    {
//	 		    ID:       1,
//	 		    Email:    "user_a@example.com",
//	 		    Password: "secret",
//	 		    IsActive: true,
//	 	    },
//		    {
//	 		    ID:       2,
//	 		    Email:    "user_b@example.com",
//	 		    Password: "secret",
//	 		    IsActive: true,
//	 	    },
//	 	}
//		data := resp.ExcludeFields(users, "Password")
//		if err := resp.JSON(w, data); err != nil {
//			// handle error
//		}
//	}
func ExcludeFields(data any, fields ...string) any {
	return filterFields(data, fields, false)
}

// filterFields is the shared implementation behind OnlyFields and
// ExcludeFields. The keep flag selects the mode: when true, only the named
// fields are retained; when false, the named fields are dropped. The field
// set is built once and reused across every element of a slice/array, so a
// list of N structs costs O(N) work instead of rebuilding the set N times.
func filterFields(data any, fields []string, keep bool) any {
	set := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		set[field] = struct{}{}
	}

	rv := reflect.ValueOf(data)
	switch rv.Kind() {
	case reflect.Ptr:
		rv = rv.Elem()
		if rv.Kind() == reflect.Struct {
			return pickStruct(rv, set, keep)
		}
	case reflect.Slice, reflect.Array:
		length := rv.Len()
		if length > 0 {
			// Determine the element kind from the slice's element type, not the
			// first value, so a nil pointer at index 0 does not misclassify the
			// slice.
			et := rv.Type().Elem()
			if et.Kind() == reflect.Ptr {
				et = et.Elem()
			}
			if et.Kind() == reflect.Struct {
				result := make([]R, length)
				for i := range length {
					elem := rv.Index(i)
					if elem.Kind() == reflect.Ptr {
						if elem.IsNil() {
							result[i] = nil
							continue
						}
						elem = elem.Elem()
					}
					result[i] = pickStruct(elem, set, keep)
				}
				return result
			}
		}
	case reflect.Struct:
		return pickStruct(rv, set, keep)
	case reflect.Map:
		if rv.Type().Key().Kind() == reflect.String {
			return pickMap(rv, set, keep)
		}
	}

	return data
}

// pickStruct projects the fields of a struct value into an R map, keeping or
// dropping the fields named in set according to keep. The result mirrors what
// encoding/json would produce for the same value:
//
//   - a field carrying a `json` tag is emitted under its tag name, and a field
//     tagged `json:"-"` is never emitted (it must not leak through a redaction
//     helper);
//   - the fields of an embedded struct stand beside the others, as if they
//     were declared there; an outer field hides an embedded one of its name;
//   - a field tagged omitempty or omitzero is left out when it is empty or
//     zero, and one tagged string is written as a string.
//
// A field matches the set by either its json name or its Go field name, so
// ExcludeFields(u, "password") and ExcludeFields(u, "Password") both drop a
// `Password string json:"password"` field. Fields without a json tag keep
// emitting under their Go field name.
func pickStruct(rv reflect.Value, set map[string]struct{}, keep bool) R {
	result := make(R)
	depths := make(map[string]int)
	collectFields(rv, set, keep, 0, result, depths, nil)

	return result
}

// collectFields adds the fields of rv to result. depth is how many embedded
// structs deep rv is; depths remembers at what depth each name was taken, so
// that a field hides the deeper ones of its name and never the other way.
// expanding lists the embedded types on the way down, which stops a type that
// embeds itself through a pointer.
func collectFields(
	rv reflect.Value,
	set map[string]struct{},
	keep bool,
	depth int,
	result R,
	depths map[string]int,
	expanding []reflect.Type,
) {
	rt := rv.Type()
	for i := range rt.NumField() {
		f := rt.Field(i)
		tag := parseJSONTag(f)
		if tag.skip {
			continue // json:"-": never serialized, never leaked
		}

		// An embedded struct without a name of its own gives its fields to
		// the struct that embeds it. This holds for an unexported type too:
		// its exported fields are still promoted.
		if f.Anonymous && !tag.named {
			fv, ft := rv.Field(i), f.Type
			if ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
				if ft.Kind() == reflect.Struct {
					if fv.IsNil() || slicesContains(expanding, ft) {
						continue
					}
					fv = fv.Elem()
				}
			}
			if ft.Kind() == reflect.Struct {
				collectFields(fv, set, keep, depth+1, result, depths, append(expanding, rt))
				continue
			}
		}

		// What is left of the unexported fields is an embedded struct that
		// the tag gives a name to. It cannot be read as one value, but its
		// fields can, so it is written as the map of them.
		var whole any
		readable := f.IsExported()
		if !readable {
			if !f.Anonymous {
				continue // reflect cannot read unexported fields; skip them
			}
			fv, ft := rv.Field(i), f.Type
			if ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
			}
			if ft.Kind() != reflect.Struct {
				continue
			}
			if fv.Kind() == reflect.Ptr {
				if !fv.IsNil() {
					whole = pickStruct(fv.Elem(), nil, false)
				}
			} else {
				whole = pickStruct(fv, nil, false)
			}
		}

		// A field hides the deeper ones of its name, whether or not it is
		// itself selected: a name that is dropped must not come back from
		// an embedded struct. Of two at the same depth the first stands.
		if d, taken := depths[tag.name]; taken && d <= depth {
			continue
		}
		depths[tag.name] = depth
		delete(result, tag.name)

		_, byName := set[tag.name]
		_, byField := set[f.Name]
		if (byName || byField) != keep {
			continue
		}

		if !readable {
			if whole != nil || !tag.omitEmpty {
				result[tag.name] = whole
			}
			continue
		}

		fv := rv.Field(i)
		if tag.omitEmpty && isEmptyValue(fv) || tag.omitZero && isZeroValue(fv) {
			continue
		}
		if tag.asString {
			if quoted, ok := quotedValue(fv); ok {
				result[tag.name] = quoted
				continue
			}
		}
		result[tag.name] = fv.Interface()
	}
}

func slicesContains(list []reflect.Type, t reflect.Type) bool {
	for _, v := range list {
		if v == t {
			return true
		}
	}
	return false
}

// jsonTag is what the json tag of a field says.
type jsonTag struct {
	name      string // the key the field serializes under
	named     bool   // the tag gives the name; it is not the Go field name
	skip      bool   // the field is never serialized
	omitEmpty bool
	omitZero  bool
	asString  bool
}

// parseJSONTag reads the json tag of a field the way encoding/json does: the
// tag value "-" (no options) drops the field; "-," names it "-"; an empty or
// absent name falls back to the Go field name.
func parseJSONTag(f reflect.StructField) jsonTag {
	tag, ok := f.Tag.Lookup("json")
	if !ok {
		return jsonTag{name: f.Name}
	}
	if tag == "-" {
		return jsonTag{skip: true}
	}

	name, options, _ := strings.Cut(tag, ",")
	t := jsonTag{name: name, named: name != ""}
	if name == "" {
		t.name = f.Name
	}
	for options != "" {
		var option string
		option, options, _ = strings.Cut(options, ",")
		switch option {
		case "omitempty":
			t.omitEmpty = true
		case "omitzero":
			t.omitZero = true
		case "string":
			t.asString = true
		}
	}

	return t
}

// jsonName reports the key a field serializes under and whether it is omitted
// entirely.
func jsonName(f reflect.StructField) (name string, skip bool) {
	t := parseJSONTag(f)
	return t.name, t.skip
}

// isEmptyValue reports what omitempty means by empty: false, 0, a nil pointer
// or interface, and an array, slice, map or string of no length.
func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32,
		reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16,
		reflect.Uint32, reflect.Uint64, reflect.Uintptr, reflect.Float32,
		reflect.Float64, reflect.Interface, reflect.Ptr:
		return v.IsZero()
	}
	return false
}

// isZeroValue reports what omitzero means by zero: the IsZero method of the
// value when it has one, the zero value of the type otherwise.
func isZeroValue(v reflect.Value) bool {
	if v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return true
		}
	}
	if v.CanInterface() {
		if z, ok := v.Interface().(interface{ IsZero() bool }); ok {
			return z.IsZero()
		}
	}
	return v.IsZero()
}

// quotedValue is the value of a field tagged string: its JSON form inside a
// string. The option applies to strings, numbers and booleans only.
func quotedValue(v reflect.Value) (string, bool) {
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return "", false
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Bool:
		return strconv.FormatBool(v.Bool()), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(v.Uint(), 10), true
	case reflect.Float32, reflect.Float64, reflect.String:
		b, err := json.Marshal(v.Interface())
		if err != nil {
			return "", false
		}
		return string(b), true
	}
	return "", false
}

// pickMap projects a string-keyed map into an R map, keeping or dropping
// the keys present in set according to keep. It uses reflection so it works
// for any map[string]T, not only map[string]any.
func pickMap(rv reflect.Value, set map[string]struct{}, keep bool) R {
	result := make(R, rv.Len())
	iter := rv.MapRange()
	for iter.Next() {
		key := iter.Key().String()
		if _, ok := set[key]; ok == keep {
			result[key] = iter.Value().Interface()
		}
	}

	return result
}
