//go:build asagao_js

package scripting

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

type submitCall struct {
	formID, submitterID string
	hasSubmitter        bool
}

// submitHarness runs scripts on a page with a form and records what the
// submit hook receives.
type submitHarness struct {
	t     *testing.T
	s     *jswaniSession
	mu    sync.Mutex
	calls []submitCall
}

const submitPage = `<form id="f" action="/r">
	<input name="a" value="1">
	<button id="go" type="submit">Go</button>
	<button id="plain" type="button">Plain</button>
</form>
<form id="g"><button id="other" type="submit">Other</button></form>
<div id="d"></div>`

func newSubmitHarness(t *testing.T) *submitHarness {
	t.Helper()
	h := &submitHarness{t: t}
	h.s = startSession(parseDoc(t, submitPage), nil, nil, nil, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(h.s.close)
	h.s.setOnSubmitForm(func(f, sub *dom.Node) {
		c := submitCall{formID: f.Attr["id"]}
		if sub != nil {
			c.hasSubmitter = true
			c.submitterID = sub.Attr["id"]
		}
		h.mu.Lock()
		h.calls = append(h.calls, c)
		h.mu.Unlock()
	})
	return h
}

func (h *submitHarness) eval(src string) (string, error) {
	h.t.Helper()
	out, _, err := h.s.eval(src, "test")
	return out, err
}

func (h *submitHarness) got() []submitCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]submitCall(nil), h.calls...)
}

func TestFormSubmitMethodsExist(t *testing.T) {
	h := newSubmitHarness(t)
	got, err := h.eval(`var f = document.getElementById("f");
		typeof f.submit + "," + typeof f.requestSubmit + "," + typeof document.getElementById("d").submit`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "function,function,undefined" {
		t.Errorf("got %q", got)
	}
}

func TestFormSubmitSkipsSubmitEvent(t *testing.T) {
	h := newSubmitHarness(t)
	got, err := h.eval(`var n = 0, f = document.getElementById("f");
		f.addEventListener("submit", function () { n++; });
		f.submit();
		String(n)`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "0" {
		t.Errorf("submit handler ran %s times, want 0", got)
	}
	calls := h.got()
	if len(calls) != 1 || calls[0] != (submitCall{formID: "f"}) {
		t.Errorf("hook calls = %+v, want one (f, nil)", calls)
	}
}

func TestFormRequestSubmitDispatchesEvent(t *testing.T) {
	h := newSubmitHarness(t)
	got, err := h.eval(`var n = 0, f = document.getElementById("f");
		f.addEventListener("submit", function () { n++; });
		f.requestSubmit();
		String(n)`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1" {
		t.Errorf("submit handler ran %s times, want 1", got)
	}
	calls := h.got()
	if len(calls) != 1 || calls[0] != (submitCall{formID: "f"}) {
		t.Errorf("hook calls = %+v, want one (f, nil)", calls)
	}
}

func TestFormRequestSubmitWithSubmitter(t *testing.T) {
	h := newSubmitHarness(t)
	for _, arg := range []string{`document.getElementById("go")`} {
		if _, err := h.eval(`document.getElementById("f").requestSubmit(` + arg + `)`); err != nil {
			t.Fatal(err)
		}
	}
	for _, arg := range []string{"null", "undefined"} {
		if _, err := h.eval(`document.getElementById("f").requestSubmit(` + arg + `)`); err != nil {
			t.Fatal(err)
		}
	}
	want := []submitCall{
		{formID: "f", hasSubmitter: true, submitterID: "go"},
		{formID: "f"},
		{formID: "f"},
	}
	got := h.got()
	if len(got) != len(want) {
		t.Fatalf("hook calls = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestFormRequestSubmitPrevented(t *testing.T) {
	h := newSubmitHarness(t)
	got, err := h.eval(`var n = 0, f = document.getElementById("f");
		f.addEventListener("submit", function (e) { n++; e.preventDefault(); });
		f.requestSubmit();
		String(n)`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1" {
		t.Errorf("submit handler ran %s times, want 1", got)
	}
	if calls := h.got(); len(calls) != 0 {
		t.Errorf("hook called after preventDefault: %+v", calls)
	}
}

func TestFormRequestSubmitInvalidSubmitter(t *testing.T) {
	h := newSubmitHarness(t)
	for name, arg := range map[string]string{
		"not a submit button": `document.getElementById("plain")`,
		"not a button":        `document.getElementById("d")`,
		"other form's button": `document.getElementById("other")`,
		"not a node":          `{}`,
	} {
		_, err := h.eval(`document.getElementById("f").requestSubmit(` + arg + `)`)
		if err == nil {
			t.Errorf("%s: no exception", name)
		}
	}
	if calls := h.got(); len(calls) != 0 {
		t.Errorf("hook called for invalid submitter: %+v", calls)
	}
	got, err := h.eval(`var r;
		try { document.getElementById("f").requestSubmit(document.getElementById("plain")); }
		catch (e) { r = e.name; }
		r`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "TypeError") {
		t.Errorf("exception name = %q, want TypeError", got)
	}
	got, err = h.eval(`var r2;
		try { document.getElementById("f").requestSubmit(document.getElementById("other")); }
		catch (e) { r2 = e.name; }
		r2`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "NotFoundError") {
		t.Errorf("exception name = %q, want NotFoundError", got)
	}
}

// A submit() made before the host registers the hook (an auto-submitting
// page) is delivered when the hook is registered.
func TestFormSubmitPendingUntilHook(t *testing.T) {
	s := startSession(parseDoc(t, submitPage), nil, nil, nil, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	if _, _, err := s.eval(`document.getElementById("f").submit();
		document.getElementById("g").submit()`, "test"); err != nil {
		t.Fatal(err)
	}
	var got []string
	s.setOnSubmitForm(func(f, sub *dom.Node) { got = append(got, f.Attr["id"]) })
	if len(got) != 1 || got[0] != "g" {
		t.Errorf("delivered = %v, want [g] (latest wins)", got)
	}
	s.setOnSubmitForm(func(f, sub *dom.Node) { got = append(got, "again") })
	if len(got) != 1 {
		t.Errorf("pending delivered twice: %v", got)
	}
}

// requestSubmit() called from a submit handler is ignored instead of
// recursing.
func TestFormRequestSubmitReentrant(t *testing.T) {
	h := newSubmitHarness(t)
	got, err := h.eval(`var n = 0, f = document.getElementById("f");
		f.addEventListener("submit", function () { n++; f.requestSubmit(); });
		f.requestSubmit();
		String(n)`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1" {
		t.Errorf("submit handler ran %s times, want 1", got)
	}
	if calls := h.got(); len(calls) != 1 {
		t.Errorf("hook calls = %+v, want 1", calls)
	}
}

func TestFormSubmitWithoutHook(t *testing.T) {
	s := startSession(parseDoc(t, submitPage), nil, nil, nil, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	got, _, err := s.eval(`var n = 0, f = document.getElementById("f");
		f.addEventListener("submit", function () { n++; });
		f.submit();
		f.requestSubmit();
		String(n)`, "test")
	if err != nil {
		t.Fatal(err)
	}
	if got != "1" {
		t.Errorf("submit handler ran %s times, want 1", got)
	}
}
