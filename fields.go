package resp

import (
	"encoding/json"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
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
//     were declared there; an outer field hides an embedded one of its name,
//     and two fields that claim one name on equal terms are both left out;
//   - a field tagged omitempty or omitzero is left out when it is empty or
//     zero, and one tagged string is written as a string.
//
// A field matches the set by either its json name or its Go field name, so
// ExcludeFields(u, "password") and ExcludeFields(u, "Password") both drop a
// `Password string json:"password"` field. Fields without a json tag keep
// emitting under their Go field name.
func pickStruct(rv reflect.Value, set map[string]struct{}, keep bool) R {
	fields := visibleFields(rv.Type())
	result := make(R, len(fields))

fieldLoop:
	for i := range fields {
		f := &fields[i]
		_, byName := set[f.name]
		_, byField := set[f.goName]
		if (byName || byField) != keep {
			continue
		}

		// A field that sits behind a nil embedded pointer is absent.
		fv := rv
		for _, n := range f.index {
			if fv.Kind() == reflect.Ptr {
				if fv.IsNil() {
					continue fieldLoop
				}
				fv = fv.Elem()
			}
			fv = fv.Field(n)
		}

		if f.whole {
			// An unexported embedded struct that the tag gives a name to
			// cannot be read as one value, but its fields can, so it is
			// written as the map of them.
			var whole any
			if fv.Kind() != reflect.Ptr {
				whole = pickStruct(fv, nil, false)
			} else if !fv.IsNil() {
				whole = pickStruct(fv.Elem(), nil, false)
			}
			if whole == nil && f.omitEmpty || f.omitZero && fv.IsZero() {
				continue
			}
			result[f.name] = whole
			continue
		}

		if f.omitEmpty && isEmptyValue(fv) {
			continue
		}
		if f.omitZero && (f.isZero == nil && fv.IsZero() || f.isZero != nil && f.isZero(fv)) {
			continue
		}
		if f.asString {
			if quoted, ok := quotedValue(fv); ok {
				result[f.name] = quoted
				continue
			}
		}
		result[f.name] = fv.Interface()
	}

	return result
}

// visibleField is one field of a struct as encoding/json sees it.
type visibleField struct {
	name      string // the key the field serializes under
	goName    string // the Go name of the field
	index     []int  // the way to the field through embedded structs
	tagged    bool   // the name comes from the tag
	whole     bool   // an unexported embedded struct with a tag name
	omitEmpty bool
	omitZero  bool
	asString  bool
	isZero    func(reflect.Value) bool // the IsZero method, when the type has one
}

// zeroer is what omitzero asks a value that can tell by itself.
type zeroer interface{ IsZero() bool }

var (
	zeroerType = reflect.TypeFor[zeroer]()
	fieldCache sync.Map // reflect.Type -> []visibleField
)

// visibleFields lists the fields encoding/json writes for a struct type. The
// answer depends on the type alone, never on a value: which of two fields of
// one name stands is settled before any of them is read.
//
// The rules are those of encoding/json. Embedded structs give their fields
// to the struct that embeds them. Of several fields with one name the least
// deeply nested stands; at the same depth the one named by a tag does; and
// when that still leaves more than one, none of them is written.
func visibleFields(t reflect.Type) []visibleField {
	if cached, ok := fieldCache.Load(t); ok {
		return cached.([]visibleField)
	}

	type embedded struct {
		typ   reflect.Type
		index []int
	}
	current, next := []embedded{}, []embedded{{typ: t}}
	var count, nextCount map[reflect.Type]int
	visited := map[reflect.Type]bool{}
	var fields []visibleField

	for len(next) > 0 {
		current, next = next, current[:0]
		count, nextCount = nextCount, map[reflect.Type]int{}

		for _, e := range current {
			if visited[e.typ] {
				continue
			}
			visited[e.typ] = true

			for i := range e.typ.NumField() {
				sf := e.typ.Field(i)
				if sf.Anonymous {
					et := sf.Type
					if et.Kind() == reflect.Ptr {
						et = et.Elem()
					}
					if !sf.IsExported() && et.Kind() != reflect.Struct {
						continue
					}
				} else if !sf.IsExported() {
					continue // reflect cannot read unexported fields; skip them
				}
				tag := parseJSONTag(sf)
				if tag.skip {
					continue // json:"-": never serialized, never leaked
				}

				index := make([]int, len(e.index)+1)
				copy(index, e.index)
				index[len(e.index)] = i

				ft := sf.Type
				if ft.Name() == "" && ft.Kind() == reflect.Ptr {
					ft = ft.Elem()
				}

				if tag.named || !sf.Anonymous || ft.Kind() != reflect.Struct {
					f := visibleField{
						name:      tag.name,
						goName:    sf.Name,
						index:     index,
						tagged:    tag.named,
						whole:     !sf.IsExported(),
						omitEmpty: tag.omitEmpty,
						omitZero:  tag.omitZero,
						asString:  tag.asString,
					}
					if f.omitZero && !f.whole {
						f.isZero = zeroFunc(sf.Type)
					}
					fields = append(fields, f)
					if count[e.typ] > 1 {
						// The type is embedded more than once at this
						// depth: its fields meet themselves and cancel out.
						fields = append(fields, f)
					}
					continue
				}

				// An embedded struct without a name of its own. This holds
				// for an unexported type too: its exported fields are still
				// promoted.
				nextCount[ft]++
				if nextCount[ft] == 1 {
					next = append(next, embedded{typ: ft, index: index})
				}
			}
		}
	}

	sort.SliceStable(fields, func(i, j int) bool {
		a, b := &fields[i], &fields[j]
		if a.name != b.name {
			return a.name < b.name
		}
		if len(a.index) != len(b.index) {
			return len(a.index) < len(b.index)
		}
		return a.tagged && !b.tagged
	})

	out := fields[:0]
	for i := 0; i < len(fields); {
		j := i + 1
		for j < len(fields) && fields[j].name == fields[i].name {
			j++
		}
		// The first of a group stands unless the second is its equal in
		// depth and in having a tag.
		if j == i+1 || len(fields[i].index) != len(fields[i+1].index) ||
			fields[i].tagged != fields[i+1].tagged {
			out = append(out, fields[i])
		}
		i = j
	}

	cached, _ := fieldCache.LoadOrStore(t, out)
	return cached.([]visibleField)
}

// zeroFunc returns the IsZero method omitzero uses for a field of type t, or
// nil when the type has none and the zero value of the type decides. The
// method is chosen by the declared type of the field, and is not called on a
// nil pointer or on an interface that holds one.
func zeroFunc(t reflect.Type) func(reflect.Value) bool {
	switch {
	case t.Kind() == reflect.Interface && t.Implements(zeroerType):
		return func(v reflect.Value) bool {
			return v.IsNil() ||
				(v.Elem().Kind() == reflect.Ptr && v.Elem().IsNil()) ||
				v.Interface().(zeroer).IsZero()
		}
	case t.Kind() == reflect.Ptr && t.Implements(zeroerType):
		return func(v reflect.Value) bool {
			return v.IsNil() || v.Interface().(zeroer).IsZero()
		}
	case t.Implements(zeroerType):
		return func(v reflect.Value) bool {
			return v.Interface().(zeroer).IsZero()
		}
	case reflect.PointerTo(t).Implements(zeroerType):
		return func(v reflect.Value) bool {
			if !v.CanAddr() {
				boxed := reflect.New(v.Type()).Elem()
				boxed.Set(v)
				v = boxed
			}
			return v.Addr().Interface().(zeroer).IsZero()
		}
	}
	return nil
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
	if !validTagName(name) {
		name = ""
	}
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

// validTagName reports whether a tag may name a field: letters, digits and
// the punctuation encoding/json allows. Any other name is ignored.
func validTagName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c):
		case !unicode.IsLetter(c) && !unicode.IsDigit(c):
			return false
		}
	}
	return true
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
