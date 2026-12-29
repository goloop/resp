package resp

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

type edgeBase struct {
	ID        int       `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Name      string    `json:"name"` // hidden by the outer field
	Secret    string    `json:"secret"`
}

type EdgeAudit struct {
	UpdatedBy string `json:"updated_by,omitempty"`
	Version   int
}

type edgeDeep struct {
	Deep string `json:"deep"`
}

type edgeMiddle struct {
	edgeDeep
	Middle string `json:"middle"`
}

type edgeUser struct {
	edgeBase
	*EdgeAudit
	edgeMiddle
	Named    edgeDeep       `json:"named"`
	Tagged   edgeDeep       `json:"tagged"`
	Name     string         `json:"name"`
	Password string         `json:"password"`
	Nick     string         `json:"nick,omitempty"`
	Tags     []string       `json:"tags,omitempty"`
	Meta     map[string]int `json:"meta,omitempty"`
	Age      int64          `json:"age,string"`
	Ratio    float64        `json:"ratio,string"`
	On       bool           `json:"on,string"`
	Label    string         `json:"label,string"`
	Note     *string        `json:"note,omitempty"`
	Seen     time.Time      `json:"seen,omitzero"`
	Count    int            `json:"count,omitzero"`
	Skip     string         `json:"-"`
	Dash     string         `json:"-,"`
	NoTag    string
	hidden   string
}

type edgeAnonTagged struct {
	edgeDeep `json:"inner"`
	X        int `json:"x"`
}

type edgeSelf struct {
	*edgeSelf
	V int `json:"v"`
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return m
}

func edgeUsers() map[string]edgeUser {
	note := "n"
	return map[string]edgeUser{
		"zero":   {},
		"sparse": {edgeBase: edgeBase{ID: 7, Name: "inner"}, Name: "outer", Password: "p"},
		"full": {
			edgeBase:   edgeBase{ID: 7, CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Name: "inner", Secret: "s"},
			EdgeAudit:  &EdgeAudit{UpdatedBy: "root", Version: 3},
			edgeMiddle: edgeMiddle{edgeDeep: edgeDeep{Deep: "d"}, Middle: "m"},
			Named:      edgeDeep{Deep: "nd"},
			Name:       "outer", Password: "p", Nick: "nk", Tags: []string{"a"}, Meta: map[string]int{"k": 1},
			Age: 41, Ratio: 1.5, On: true, Label: `q"uote`, Note: &note,
			Seen: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), Count: 2,
			Skip: "never", Dash: "dash", NoTag: "nt", hidden: "h",
		},
	}
}

// With nothing dropped, the fields are the ones encoding/json writes.
func TestFieldsMirrorJSON(t *testing.T) {
	for name, u := range edgeUsers() {
		want := asMap(t, u)

		for form, got := range map[string]map[string]any{
			"value":   asMap(t, ExcludeFields(u)),
			"pointer": asMap(t, ExcludeFields(&u)),
		} {
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s (%s):\n got  %v\n want %v", name, form, got, want)
			}
		}

		// Dropping a field removes that key and nothing else.
		for _, drop := range []string{"password", "id", "deep", "updated_by", "name", "age", "NoTag", "Version", "seen"} {
			got := asMap(t, ExcludeFields(u, drop))
			without := asMap(t, u)
			delete(without, drop)
			if !reflect.DeepEqual(got, without) {
				t.Errorf("%s without %q:\n got  %v\n want %v", name, drop, got, without)
			}
		}

		// Keeping fields keeps exactly the ones json would have written.
		keepList := []string{"id", "name", "deep", "middle", "updated_by", "nick", "age", "Version", "-", "hidden", "Skip"}
		got := asMap(t, OnlyFields(u, keepList...))
		only := map[string]any{}
		for _, k := range keepList {
			if v, ok := want[k]; ok {
				only[k] = v
			}
		}
		if !reflect.DeepEqual(got, only) {
			t.Errorf("%s only:\n got  %v\n want %v", name, got, only)
		}
	}

	// A slice, of values and of pointers.
	full := edgeUsers()["full"]
	list := []edgeUser{full, {}}
	ptrs := []*edgeUser{&full, nil}
	for name, got := range map[string]any{"values": ExcludeFields(list, "password"), "pointers": ExcludeFields(ptrs, "password")} {
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var items []map[string]any
		if err := json.Unmarshal(b, &items); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := asMap(t, full)
		delete(want, "password")
		if len(items) != 2 || !reflect.DeepEqual(items[0], want) {
			t.Errorf("%s: %s", name, b)
		}
	}
}

// The outer field stands for the name: dropping it does not bring back the
// embedded field it hides.
func TestDroppedFieldDoesNotComeBackFromAnEmbeddedStruct(t *testing.T) {
	u := edgeUser{edgeBase: edgeBase{Name: "inner", Secret: "s"}, Name: "outer"}

	got := asMap(t, ExcludeFields(u, "name"))
	if v, ok := got["name"]; ok {
		t.Errorf("name is back as %v", v)
	}
	got = asMap(t, ExcludeFields(u, "Name"))
	if v, ok := got["name"]; ok {
		t.Errorf("name is back as %v", v)
	}
	got = asMap(t, ExcludeFields(u, "secret"))
	if _, ok := got["secret"]; ok {
		t.Error("a field of an embedded struct was not dropped")
	}
	if got["name"] != "outer" {
		t.Errorf("name = %v", got["name"])
	}
	if got := asMap(t, OnlyFields(u, "name")); got["name"] != "outer" || len(got) != 1 {
		t.Errorf("only name: %v", got)
	}
}

func TestEmbeddedCorners(t *testing.T) {
	// An embedded struct with a name of its own stays one value.
	tagged := edgeAnonTagged{edgeDeep: edgeDeep{Deep: "d"}, X: 1}
	if got, want := asMap(t, ExcludeFields(tagged)), asMap(t, tagged); !reflect.DeepEqual(got, want) {
		t.Errorf("tagged embedded struct: got %v, want %v", got, want)
	}

	// A type that embeds itself does not run forever.
	self := &edgeSelf{V: 1}
	self.edgeSelf = self
	if got := asMap(t, ExcludeFields(self)); got["v"] != float64(1) || len(got) != 1 {
		t.Errorf("self-embedding struct: %v", got)
	}
	inner := &edgeSelf{V: 2}
	outer := edgeSelf{edgeSelf: inner, V: 1}
	if got := asMap(t, ExcludeFields(outer)); got["v"] != float64(1) {
		t.Errorf("nested self-embedding struct: %v", got)
	}
}

type edgeID int

type edgeOptions struct {
	*edgeDeep `json:"deep_ptr"`
	edgeID
	Count   uint       `json:"count,string"`
	Small   uint8      `json:"small,string"`
	F32     float32    `json:"f32,string"`
	PtrInt  *int       `json:"ptr_int,string"`
	PtrNil  *int       `json:"ptr_nil,string"`
	Struct  edgeDeep   `json:"struct,string"`
	List    []int      `json:"list,string"`
	ZeroPtr *time.Time `json:"zero_ptr,omitzero"`
	ZeroIfc any        `json:"zero_ifc,omitzero"`
	EmptyA  [0]int     `json:"empty_a,omitempty"`
	Iface   any        `json:"iface,omitempty"`
	Keep    struct{}   `json:"keep,omitempty"`
	Unknown string     `json:"unknown,future"`
}

func TestTagOptionsMirrorJSON(t *testing.T) {
	n := 5
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for name, v := range map[string]edgeOptions{
		"zero": {},
		"full": {
			edgeDeep: &edgeDeep{Deep: "d"}, edgeID: 3, Count: 9, Small: 200, F32: 0.25,
			PtrInt: &n, Struct: edgeDeep{Deep: "s"}, List: []int{1}, ZeroPtr: &now,
			ZeroIfc: 1, Iface: "x", Unknown: "u",
		},
	} {
		want := asMap(t, v)
		if got := asMap(t, ExcludeFields(v)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got  %v\n want %v", name, got, want)
		}
		if got := asMap(t, ExcludeFields(&v, "count")); len(got) != len(want)-1 {
			t.Errorf("%s without count: %v", name, got)
		}
	}
}

func TestJSONPIsNotSniffed(t *testing.T) {
	w := httptest.NewRecorder()
	if err := JSONP(w, R{"a": 1}, "cb"); err != nil {
		t.Fatal(err)
	}
	if got := w.Header().Get(HeaderXContentTypeOptions); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := w.Body.String(); got != `cb({"a":1});` {
		t.Errorf("body = %q", got)
	}

	// A value set by the caller stays.
	w = httptest.NewRecorder()
	if err := JSONP(w, R{}, "cb", WithHeader(HeaderXContentTypeOptions, "custom")); err != nil {
		t.Fatal(err)
	}
	if got := w.Header().Values(HeaderXContentTypeOptions); len(got) != 1 || got[0] != "custom" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}

	// A refused callback writes nothing at all.
	w = httptest.NewRecorder()
	if err := JSONP(w, R{}, "alert(1)"); err == nil || len(w.Header()) != 0 || w.Body.Len() != 0 {
		t.Errorf("refused callback: err %v, header %v, body %q", err, w.Header(), w.Body.String())
	}
}
