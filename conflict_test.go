package resp

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

type clashA struct{ ID int }
type clashB struct{ ID int }
type clashC struct {
	Code int `json:"ID"`
}
type clashDeep struct{ clashB }

type clashTwice struct {
	clashA
	Other clashA `json:"-"`
}
type clashLeft struct{ clashTwice }
type clashRight struct{ clashTwice }

type zeroSeven int

func (v *zeroSeven) IsZero() bool { return *v == 7 }

type zeroNine int

func (v zeroNine) IsZero() bool { return v == 9 }

type zeroRow struct {
	Any     any                        `json:",omitzero"`
	Seven   zeroSeven                  `json:",omitzero"`
	Nine    zeroNine                   `json:",omitzero"`
	NinePtr *zeroNine                  `json:",omitzero"`
	Zeroer  interface{ IsZero() bool } `json:",omitzero"`
	When    time.Time                  `json:",omitzero"`
	WhenPtr *time.Time                 `json:",omitzero"`
	Plain   int                        `json:",omitzero"`
	Inner   struct{ X int }            `json:",omitzero"`
}

type badTag struct {
	A int `json:"a\"b"`
	B int `json:"ok name"`
}

// sameAsJSON checks that a projection which drops nothing, and one that
// keeps every key, encode to the same JSON value as the data itself. Key
// order is not compared: a map is written sorted, a struct in field order.
func sameAsJSON(t *testing.T, name string, v any) {
	t.Helper()
	decoded := func(x any) any {
		t.Helper()
		b, err := json.Marshal(x)
		if err != nil {
			t.Fatal(err)
		}
		var out any
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	want := decoded(v)
	if got := decoded(ExcludeFields(v, "no such field")); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: ExcludeFields gives %v, encoding/json gives %v", name, got, want)
	}
	var names []string
	rows, isList := want.([]any)
	if !isList {
		rows = []any{want}
	}
	for _, row := range rows {
		for k := range row.(map[string]any) {
			names = append(names, k)
		}
	}
	if got := decoded(OnlyFields(v, names...)); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: OnlyFields gives %v, encoding/json gives %v", name, got, want)
	}
}

// Fields that claim one name are settled the way encoding/json settles them,
// by the types alone.
func TestConflictingFieldsMirrorJSON(t *testing.T) {
	sameAsJSON(t, "two at one depth", struct {
		clashA
		clashB
	}{clashA{1}, clashB{2}})
	sameAsJSON(t, "tag wins", struct {
		clashA
		clashC
	}{clashA{1}, clashC{9}})
	sameAsJSON(t, "tag wins, other order", struct {
		clashC
		clashA
	}{clashC{9}, clashA{1}})
	sameAsJSON(t, "nil pointer still hides", struct {
		*clashA
		clashDeep
	}{nil, clashDeep{clashB{2}}})
	sameAsJSON(t, "set pointer", struct {
		*clashA
		clashDeep
	}{&clashA{1}, clashDeep{clashB{2}}})
	sameAsJSON(t, "one type twice", struct {
		clashLeft
		clashRight
	}{})
	sameAsJSON(t, "outer field", struct {
		clashA
		clashB
		ID string
	}{ID: "outer"})
	sameAsJSON(t, "unusable tag name", badTag{1, 2})
	sameAsJSON(t, "slice", []struct {
		clashA
		clashC
	}{{clashA{1}, clashC{9}}, {clashA{2}, clashC{8}}})

	// The Go name of a field that lost its place selects nothing.
	got, _ := json.Marshal(OnlyFields(struct {
		clashA
		clashC
	}{clashA{1}, clashC{9}}, "Code"))
	if string(got) != `{"ID":9}` {
		t.Errorf("by Go name: %s", got)
	}
}

// omitzero asks the method of the declared type and never calls it on a nil
// pointer.
func TestOmitZeroMirrorsJSON(t *testing.T) {
	var nilTime *time.Time
	now := time.Unix(1, 0).UTC()
	seven, nine, one := zeroSeven(7), zeroNine(9), zeroNine(1)
	rows := map[string]zeroRow{
		"empty":                  {},
		"nil pointer in any":     {Any: nilTime},
		"zero time in any":       {Any: time.Time{}},
		"set time in any":        {Any: now},
		"pointer method, zero":   {Seven: seven},
		"pointer method, set":    {Seven: 1},
		"value method, zero":     {Nine: nine, NinePtr: &nine},
		"value method, set":      {Nine: one, NinePtr: &one},
		"interface, nil pointer": {Zeroer: (*zeroNine)(nil)},
		"interface, zero":        {Zeroer: nine},
		"interface, set":         {Zeroer: one},
		"times":                  {When: now, WhenPtr: &now},
		"zero time pointer":      {WhenPtr: &time.Time{}},
		"plain":                  {Plain: 3, Inner: struct{ X int }{4}},
	}
	for name, row := range rows {
		sameAsJSON(t, name, row)
		sameAsJSON(t, name+" by pointer", &row)
	}
	sameAsJSON(t, "slice", []zeroRow{rows["empty"], rows["nil pointer in any"], rows["times"]})
}
