package css

import "testing"

// Issue #637: :enabled and :disabled follow the HTML "actually disabled"
// rules over button, input, select, textarea, optgroup, option and
// fieldset. Wikipedia's Codex CSS gates the quiet button's transparent
// background behind :enabled, so an unimplemented pseudo-class left the
// UA default fill in place.

func enabledColor(t *testing.T, src, id string) Color {
	t.Helper()
	doc, cs := compute(t, src)
	n := findByID(doc.Body, id)
	if n == nil {
		t.Fatalf("no element #%s", id)
	}
	return cs.Style(n).Color
}

const enabledSheet = `<style>
button:enabled, input:enabled, select:enabled, textarea:enabled,
optgroup:enabled, option:enabled, fieldset:enabled { color: rgb(1, 0, 0) }
button:disabled, input:disabled, select:disabled, textarea:disabled,
optgroup:disabled, option:disabled, fieldset:disabled { color: rgb(2, 0, 0) }
div:enabled, a:enabled { color: rgb(3, 0, 0) }
div:disabled, a:disabled { color: rgb(4, 0, 0) }
</style>`

func TestEnabledDisabledBasic(t *testing.T) {
	src := enabledSheet + `
<button id="btn"></button>
<button id="btn-dis" disabled></button>
<button id="btn-dis-false" disabled="false"></button>
<input id="in">
<input id="in-dis" disabled>
<input id="in-hidden" type="hidden">
<input id="in-hidden-dis" type="hidden" disabled>
<select id="sel"></select>
<textarea id="ta" disabled></textarea>
<div id="plain"></div>
<a id="link" href="https://example.invalid/"></a>
<fieldset id="fs"></fieldset>
<fieldset id="fs-dis" disabled></fieldset>`
	want := map[string]float64{ // R channel: 1=enabled, 2=disabled, 0=neither
		"btn":           1,
		"btn-dis":       2,
		"btn-dis-false": 2, // presence of the attribute, not its value
		"in":            1,
		"in-dis":        2,
		"in-hidden":     1, // the element set alone decides, not the type
		"in-hidden-dis": 2,
		"sel":           1,
		"ta":            2,
		"plain":         0,
		"link":          0,
		"fs":            1,
		"fs-dis":        2,
	}
	for id, r := range want {
		if got := enabledColor(t, src, id); got.R != r/255 {
			t.Errorf("#%s color R = %v, want %v (1=enabled 2=disabled 0=neither)", id, got.R, r/255)
		}
	}
}

func TestEnabledDisabledGroups(t *testing.T) {
	src := enabledSheet + `
<select id="s1"><optgroup id="og1"><option id="op1"></option></optgroup></select>
<select id="s2"><optgroup id="og2" disabled><option id="op2"></option></optgroup></select>
<select id="s3" disabled><optgroup id="og3"><option id="op3"></option></optgroup></select>
<select id="s4"><option id="op4" disabled></option></select>`
	want := map[string]float64{
		"og1": 1, "op1": 1,
		"og2": 2, "op2": 2, // a disabled optgroup disables its options
		"og3": 2, "op3": 2, // a disabled select disables its groups and options
		"op4": 2,
	}
	for id, r := range want {
		if got := enabledColor(t, src, id); got.R != r/255 {
			t.Errorf("#%s color R = %v, want %v", id, got.R, r/255)
		}
	}
}

func TestEnabledDisabledFieldset(t *testing.T) {
	src := enabledSheet + `
<fieldset disabled>
  <legend><button id="in-first-legend"></button></legend>
  <legend><button id="in-second-legend"></button></legend>
  <button id="in-fs"></button>
  <div><input id="in-fs-deep"></div>
</fieldset>
<fieldset disabled>
  <legend><span><fieldset><button id="nested-legend"></button></fieldset></span></legend>
</fieldset>
<fieldset>
  <fieldset disabled><button id="nested-inner"></button></fieldset>
</fieldset>
<fieldset disabled><fieldset disabled><legend><button id="nested-both-leg"></button></legend></fieldset></fieldset>`
	want := map[string]float64{
		"in-first-legend":  1, // the first legend keeps its contents enabled
		"in-second-legend": 2,
		"in-fs":            2,
		"in-fs-deep":       2,
		"nested-legend":    1,
		"nested-inner":     2,
		// First legend of the inner fieldset exempts it there, but the
		// outer disabled fieldset still applies (no legend on that path).
		"nested-both-leg": 2,
	}
	for id, r := range want {
		if got := enabledColor(t, src, id); got.R != r/255 {
			t.Errorf("#%s color R = %v, want %v", id, got.R, r/255)
		}
	}
}

// A disabled fieldset also disables a nested select and its groups and
// options (verified against Chrome: a select, optgroup and option inside
// a disabled fieldset all match :disabled, as do an optgroup and option
// whose nearest ancestor select is disabled — the current HTML "actually
// disabled" definition includes that select propagation).
func TestEnabledDisabledFieldsetGroups(t *testing.T) {
	src := enabledSheet + `
<fieldset disabled>
  <select id="fs-sel"><optgroup id="fs-og"><option id="fs-op"></option></optgroup></select>
</fieldset>`
	want := map[string]float64{
		"fs-sel": 2, "fs-og": 2, "fs-op": 2,
	}
	for id, r := range want {
		if got := enabledColor(t, src, id); got.R != r/255 {
			t.Errorf("#%s color R = %v, want %v", id, got.R, r/255)
		}
	}
}

// The Codex pattern from Issue #637: the transparent background of a
// quiet button is declared only for :enabled.
func TestEnabledCodexQuietButton(t *testing.T) {
	// The base rule stands in for the UA default fill (#f0f0f0); the
	// keyword transparent is stored as a nil background color.
	doc, cs := compute(t, `<style>
.cdx-button { background-color: rgb(240, 240, 240) }
.cdx-button:enabled.cdx-button--weight-quiet { background-color: transparent }
</style>
<button id="on" class="cdx-button cdx-button--weight-quiet"></button>
<button id="off" class="cdx-button cdx-button--weight-quiet" disabled></button>`)
	on := cs.Style(findByID(doc.Body, "on"))
	if on.BackgroundColor != nil {
		t.Errorf("enabled quiet button background = %v, want transparent (nil)", on.BackgroundColor)
	}
	off := cs.Style(findByID(doc.Body, "off"))
	if off.BackgroundColor == nil || off.BackgroundColor.R != 240.0/255 {
		t.Errorf("disabled quiet button background = %v, want the base fill", off.BackgroundColor)
	}
}

func TestEnabledNotComposition(t *testing.T) {
	doc, cs := compute(t, `<style>
button:not(:disabled) { color: rgb(5, 0, 0) }
button:not(:enabled) { color: rgb(6, 0, 0) }
</style><button id="a"></button><button id="b" disabled></button>`)
	if got := cs.Style(findByID(doc.Body, "a")).Color; got.R != 5.0/255 {
		t.Errorf("enabled button :not(:disabled) R = %v, want %v", got.R, 5.0/255)
	}
	if got := cs.Style(findByID(doc.Body, "b")).Color; got.R != 6.0/255 {
		t.Errorf("disabled button :not(:enabled) R = %v, want %v", got.R, 6.0/255)
	}
}
