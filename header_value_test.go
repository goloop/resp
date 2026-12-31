package resp

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A payload that cannot be encoded must leave the response as it was: the
// error reply that follows used to be JSON labelled as XML or a script.
func TestEncodeFailureKeepsHeaders(t *testing.T) {
	bad := make(chan int)
	for name, send := range map[string]func(*Response) error{
		"JSON":       func(r *Response) error { return r.JSON(bad) },
		"JSONIndent": func(r *Response) error { return r.JSONIndent(bad, "", " ") },
		"JSONP":      func(r *Response) error { return r.JSONP(bad, "cb") },
		"XML":        func(r *Response) error { return r.XML(bad) },
	} {
		w := httptest.NewRecorder()
		if err := send(NewResponse(w)); err == nil {
			t.Fatalf("%s: no error", name)
		}
		if len(w.Header()) != 0 {
			t.Errorf("%s: headers after a failure: %v", name, w.Header())
		}
		if err := Error(w, StatusInternalServerError, "failed"); err != nil {
			t.Fatal(err)
		}
		if got := w.Header().Get(HeaderContentType); got != MIMEApplicationJSONCharsetUTF8 {
			t.Errorf("%s: error reply has type %q", name, got)
		}
	}
}

func TestRetryAfterDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                       "0",
		time.Millisecond:        "1",
		1500 * time.Millisecond: "2",
		2 * time.Second:         "2",
		-time.Second:            "0",
	} {
		w := httptest.NewRecorder()
		NewResponse(w, AddRetryAfter(d))
		if got := w.Header().Get(HeaderRetryAfter); got != want {
			t.Errorf("%v: got %q, want %q", d, got, want)
		}
	}
}

func TestLocationIsASCII(t *testing.T) {
	const in, want = "/шлях?q=%20a", "/%D1%88%D0%BB%D1%8F%D1%85?q=%20a"

	redirect := httptest.NewRecorder()
	if err := Redirect(redirect, in); err != nil {
		t.Fatal(err)
	}
	created := httptest.NewRecorder()
	if err := Created(created, in, nil); err != nil {
		t.Fatal(err)
	}
	option := httptest.NewRecorder()
	NewResponse(option, AddLocation(in))

	for _, w := range []*httptest.ResponseRecorder{redirect, created, option} {
		if got := w.Header().Get(HeaderLocation); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestQuotedHeaderValues(t *testing.T) {
	w := httptest.NewRecorder()
	NewResponse(w,
		AddLink(LinkHeader{URI: "/a", Rel: "next", Title: `say "hi"; rel="prev`}),
		AddWarning(WarningHeader{Code: 199, Agent: "-", Text: `a "b" \c`}),
	)
	if got, want := w.Header().Get(HeaderLink), `</a>; rel="next"; title="say \"hi\"; rel=\"prev"`; got != want {
		t.Errorf("Link: got %s, want %s", got, want)
	}
	if got := w.Header().Get(HeaderWarning); !strings.HasSuffix(got, `"a \"b\" \\c"`) {
		t.Errorf("Warning: got %s", got)
	}
}
