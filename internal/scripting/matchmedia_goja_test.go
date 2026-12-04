//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func newMatchMediaSession(t *testing.T, log func(level, text string)) *Session {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader("<html><body></body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	if log == nil {
		log = func(string, string) {}
	}
	s := NewSession(doc, &url.URL{Scheme: "file", Path: "/x.html"}, nil, log)
	t.Cleanup(s.Close)
	return s
}

func evalString(t *testing.T, s *Session, src string) string {
	t.Helper()
	v, _, err := s.Eval(src, "t")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// TestMatchMedia covers query evaluation and the object surface
// (Issue #364).
func TestMatchMedia(t *testing.T) {
	s := newMatchMediaSession(t, nil)
	tests := []struct{ expr, want string }{
		{`typeof matchMedia`, "function"},
		{`String(matchMedia("(prefers-color-scheme: dark)").matches)`, "false"},
		{`String(matchMedia("(prefers-color-scheme: light)").matches)`, "true"},
		{`String(matchMedia("(prefers-color-scheme: no-preference)").matches)`, "false"},
		{`matchMedia("(prefers-color-scheme: dark)").media`, "(prefers-color-scheme: dark)"},
		{`String(matchMedia("screen") instanceof MediaQueryList)`, "true"},
		{`String(matchMedia("(min-width: 1000px)").matches)`, "true"},
		{`String(matchMedia("(max-width: 1000px)").matches)`, "false"},
		{`String(matchMedia("(orientation: landscape)").matches)`, "true"},
		{`String(matchMedia("screen").matches)`, "true"},
		{`String(matchMedia("print").matches)`, "false"},
		{`String(matchMedia("not print").matches)`, "true"},
		{`String(matchMedia("(hover: hover)").matches)`, "false"},
		{`String(matchMedia("((((").matches)`, "false"},
		{`String(matchMedia("").matches)`, "true"},
		{`try { matchMedia(); "no error" } catch (e) { e.name }`, "TypeError"},
	}
	for _, tt := range tests {
		if got := evalString(t, s, tt.expr); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.expr, got, tt.want)
		}
	}
}

// TestMatchMediaChange checks that a viewport change fires change
// listeners once, only when the result flips, and that removal works.
func TestMatchMediaChange(t *testing.T) {
	s := newMatchMediaSession(t, nil)
	s.Run([]Script{{Name: "a", Source: `
var mq = matchMedia("(min-width: 1000px)");
var calls = { ael: 0, legacy: 0, on: 0 }, last = [];
function ael(e) { calls.ael++; last.push(e.matches + "|" + e.media + "|" + e.type); }
function legacy(e) { calls.legacy++; }
mq.addEventListener("change", ael);
mq.addListener(legacy);
mq.onchange = function (e) { calls.on++; };
`}})
	if got := evalString(t, s, `JSON.stringify(calls)`); got != `{"ael":0,"legacy":0,"on":0}` {
		t.Fatalf("initial = %s", got)
	}
	s.SetViewport(800, 600)
	if got := evalString(t, s, `JSON.stringify(calls) + last.join(",") + mq.matches`); got != `{"ael":1,"legacy":1,"on":1}false|(min-width: 1000px)|changefalse` {
		t.Fatalf("after shrink = %s", got)
	}
	s.SetViewport(800, 600)
	s.SetViewport(700, 600) // still false: no flip, no event
	if got := evalString(t, s, `JSON.stringify(calls)`); got != `{"ael":1,"legacy":1,"on":1}` {
		t.Fatalf("unchanged result fired: %s", got)
	}
	s.Run([]Script{{Name: "b", Source: `mq.removeEventListener("change", ael); mq.removeListener(legacy); mq.onchange = null;`}})
	s.SetViewport(1200, 600)
	if got := evalString(t, s, `JSON.stringify(calls) + (mq.onchange === null)`); got != `{"ael":1,"legacy":1,"on":1}true` {
		t.Fatalf("after removal = %s", got)
	}
}

// TestMatchMediaDarkClassPattern runs the dark-mode toggle used by
// news sites; it must not log an error and must pick the light scheme.
func TestMatchMediaDarkClassPattern(t *testing.T) {
	var errs []string
	s := newMatchMediaSession(t, func(level, text string) {
		if level == "error" {
			errs = append(errs, text)
		}
	})
	s.Run([]Script{{Name: "nhk", Source: `var mq = matchMedia("(prefers-color-scheme: dark)"); document.documentElement.classList.toggle("dark", mq.matches); document.documentElement.classList.toggle("light", !mq.matches);`}})
	for _, e := range errs {
		t.Errorf("unexpected JS error: %s", e)
	}
	got := evalString(t, s, `document.documentElement.className`)
	if !strings.Contains(got, "light") || strings.Contains(got, "dark") {
		t.Errorf("className = %q, want light and not dark", got)
	}
}
