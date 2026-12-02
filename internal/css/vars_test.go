package css

import (
	"strings"
	"testing"
)

func varStyle(t *testing.T, src string) *Style {
	t.Helper()
	doc, styles := compute(t, src)
	return styles.Style(find(doc.Body, "p"))
}

func TestVarFromRoot(t *testing.T) {
	s := varStyle(t, `<style>:root { --c: #ff0000 } p { color: var(--c) }</style><p>x</p>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("color = %v, want red from :root var", s.Color)
	}
}

func TestVarInheritAndOverride(t *testing.T) {
	s := varStyle(t, `<style>body { --s: 10pt } div { --s: 18pt } p { font-size: var(--s) }</style><div><p>x</p></div>`)
	if s.FontSize.Value != 18 {
		t.Errorf("font-size = %v, want 18 (div override)", s.FontSize.Value)
	}
	s = varStyle(t, `<style>body { --s: 10pt } p { font-size: var(--s) }</style><p>x</p>`)
	if s.FontSize.Value != 10 {
		t.Errorf("font-size = %v, want 10 (inherited)", s.FontSize.Value)
	}
}

func TestVarFallbacks(t *testing.T) {
	s := varStyle(t, `<style>p { font-size: var(--missing, 20pt) }</style><p>x</p>`)
	if s.FontSize.Value != 20 {
		t.Errorf("fallback font-size = %v, want 20", s.FontSize.Value)
	}
	s = varStyle(t, `<style>:root { --b: 9pt } p { font-size: var(--a, var(--b, 7pt)) }</style><p>x</p>`)
	if s.FontSize.Value != 9 {
		t.Errorf("nested fallback = %v, want 9", s.FontSize.Value)
	}
	s = varStyle(t, `<style>p { font-size: var(--a, var(--b, 7pt)) }</style><p>x</p>`)
	if s.FontSize.Value != 7 {
		t.Errorf("double fallback = %v, want 7", s.FontSize.Value)
	}
}

func TestVarChainAndShorthand(t *testing.T) {
	s := varStyle(t, `<style>:root { --a: 5pt; --b: var(--a); --bg: #123456 } p { font-size: var(--b); background: var(--bg) }</style><p>x</p>`)
	if s.FontSize.Value != 5 {
		t.Errorf("chained font-size = %v, want 5", s.FontSize.Value)
	}
	if s.BackgroundColor == nil || *s.BackgroundColor != mustColor(t, "#123456") {
		t.Errorf("shorthand background = %v, want #123456", s.BackgroundColor)
	}
}

func TestVarCycleAndUndefined(t *testing.T) {
	// A cycle makes both names invalid: the fallback is used.
	s := varStyle(t, `<style>:root { --a: var(--b); --b: var(--a) } p { color: var(--a, #0000ff) }</style><p>x</p>`)
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf("cycle fallback color = %v, want blue", s.Color)
	}
	// Without a fallback the declaration is invalid at
	// computed-value time: the property takes its unset value (the
	// inherited color here), not the earlier declaration.
	s = varStyle(t, `<style>body { color: #ff0000 } :root { --a: var(--b); --b: var(--a) } p { color: #00ff00; color: var(--a) }</style><p>x</p>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("cycle no-fallback color = %v, want inherited red (unset)", s.Color)
	}
	s = varStyle(t, `<style>body { color: #ff0000 } p { color: #00ff00; color: var(--nope) }</style><p>x</p>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("undefined color = %v, want inherited red (unset)", s.Color)
	}
	// A later valid declaration still wins over an invalid one.
	s = varStyle(t, `<style>p { color: var(--nope); color: #00ff00 }</style><p>x</p>`)
	if s.Color != mustColor(t, "#00ff00") {
		t.Errorf("invalid-then-valid color = %v, want green", s.Color)
	}
}

func TestVarCycleThroughFallback(t *testing.T) {
	// References inside fallbacks count for cycle detection:
	// --a: var(--b, ...) and --b: var(--a) form a cycle, so both are
	// invalid even though --a carries a fallback.
	s := varStyle(t, `<style>:root { --a: var(--b, #111111); --b: var(--a) } p { color: var(--a, #0000ff) }</style><p>x</p>`)
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf("fallback-cycle color = %v, want blue (both names invalid)", s.Color)
	}
	s = varStyle(t, `<style>:root { --a: var(--b, #111111); --b: var(--a) } p { background-color: var(--a) }</style><p>x</p>`)
	if s.BackgroundColor != nil {
		t.Errorf("fallback-cycle background = %v, want unset (nil)", *s.BackgroundColor)
	}
}

func TestVarTokenInsideString(t *testing.T) {
	// A var( inside a quoted string is not a function token: the
	// declaration applies with the literal value.
	s := varStyle(t, `<style>p { background-image: url("img var(--missing) x.png") }</style><p>x</p>`)
	if !strings.Contains(s.BackgroundImage, "var(--missing)") {
		t.Errorf("background-image = %q, want the literal URL kept", s.BackgroundImage)
	}
}

func TestVarCaseSensitiveAndInline(t *testing.T) {
	s := varStyle(t, `<style>:root { --Brand: 22pt; --brand: 8pt } p { font-size: var(--Brand) }</style><p>x</p>`)
	if s.FontSize.Value != 22 {
		t.Errorf("case-sensitive font-size = %v, want 22", s.FontSize.Value)
	}
	s = varStyle(t, `<p style="--x: 14pt; font-size: var(--x)">x</p>`)
	if s.FontSize.Value != 14 {
		t.Errorf("inline var font-size = %v, want 14", s.FontSize.Value)
	}
}
