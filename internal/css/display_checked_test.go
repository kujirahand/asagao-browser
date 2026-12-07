package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestDisplayVendorAliasDoesNotOverrideFlex(t *testing.T) {
	for _, in := range []string{
		"display:flex;display:-webkit-flex",
		"display:-webkit-flex;display:flex",
		"display:flex;display:nope",
	} {
		if got := flexStyle(t, in).Display; got != "flex" {
			t.Errorf("%q: Display = %q, want flex", in, got)
		}
	}
	// An invalid-only declaration falls back to the UA default for a div.
	if got := flexStyle(t, "display:nope").Display; got != "block" {
		t.Errorf("unknown-only Display = %q, want block", got)
	}
}

func TestDisplayAliases(t *testing.T) {
	for in, want := range map[string]string{
		"-webkit-flex":        "flex",
		"-webkit-inline-flex": "inline-flex",
		"-ms-flexbox":         "flex",
		"-ms-inline-flexbox":  "inline-flex",
	} {
		if got := flexStyle(t, "display:"+in).Display; got != want {
			t.Errorf("display:%s -> %q, want %q", in, got, want)
		}
	}
}

func TestCheckedPseudoClass(t *testing.T) {
	const src = `<style>
		input, option { display: inline }
		input:checked, option:checked { display: block }
		.n:not(:checked) { display: flex }
	</style><body>
		<input id="a" type="checkbox" checked>
		<input id="b" type="checkbox">
		<input id="c" type="radio" checked>
		<input id="d" type="checkbox" checked>
		<input id="e" type="checkbox">
		<input id="f" class="n" type="checkbox" checked>
		<input id="g" class="n" type="checkbox">
		<input id="h" type="text" checked>
		<select><option id="o1" selected>x</option><option id="o2">y</option><option id="o3" selected>z</option></select>
		</body>`
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	byID := func(id string) *dom.Node {
		for _, tag := range []string{"input", "option"} {
			for _, n := range findAll(doc.Body, tag) {
				if n.Attr["id"] == id {
					return n
				}
			}
		}
		t.Fatalf("no element %q", id)
		return nil
	}
	f, tr := false, true
	byID("d").FormChecked = &f  // overrides the checked attribute
	byID("e").FormChecked = &tr // overrides the absent attribute
	byID("o2").FormSelected = &tr
	byID("o3").FormSelected = &f
	styles := ComputeStyles(doc, doc.StylesheetText)
	// In the single select, o1 and o3 carry the selected attribute and
	// o2/o3 carry live overrides (o2 on, o3 off): as in internal/form,
	// the last selected option (o2) is the only :checked one.
	for id, want := range map[string]string{
		"a": "block", "b": "inline", "c": "block", "d": "inline", "e": "block",
		"f": "block", "g": "flex", "h": "inline",
		"o1": "inline", "o2": "block", "o3": "inline",
	} {
		if got := styles.Style(byID(id)).Display; got != want {
			t.Errorf("#%s Display = %q, want %q", id, got, want)
		}
	}
}

func TestDisplayTwoKeywordForms(t *testing.T) {
	for in, want := range map[string]string{
		"block flex":       "flex",
		"inline flex":      "inline-flex",
		"block grid":       "grid",
		"inline grid":      "inline-grid",
		"block flow-root":  "block",
		"inline flow-root": "inline-block",
		"block flow":       "block",
		"inline flow":      "inline",
		"block table":      "table",
		"inline table":     "inline-table",
	} {
		if got := flexStyle(t, "display:"+in).Display; got != want {
			t.Errorf("display:%s -> %q, want %q", in, got, want)
		}
	}
	// A two-keyword value with an unknown half is dropped like any
	// other invalid value.
	if got := flexStyle(t, "display:flex;display:block nope").Display; got != "flex" {
		t.Errorf("Display = %q, want flex", got)
	}
}

func TestCheckedOptionSelectedness(t *testing.T) {
	const src = `<style>
		option { display: inline }
		option:checked { display: block }
	</style><body>
		<select id="s1"><option id="a1">x</option><option id="a2">y</option></select>
		<select id="s2"><option id="b1" selected>x</option><option id="b2" selected>y</option></select>
		<select id="s3" multiple><option id="c1" selected>x</option><option id="c2" selected>y</option></select>
		<select id="s4"><option id="d1" disabled>x</option><option id="d2">y</option></select>
		</body>`
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	byID := func(id string) *dom.Node {
		for _, n := range findAll(doc.Body, "option") {
			if n.Attr["id"] == id {
				return n
			}
		}
		t.Fatalf("no option %q", id)
		return nil
	}
	styles := ComputeStyles(doc, doc.StylesheetText)
	for id, want := range map[string]string{
		"a1": "block",  // first option of a single select is selected by default
		"a2": "inline", //
		"b1": "inline", // single select: the last selected attribute wins
		"b2": "block",  //
		"c1": "block",  // multiple: every marked option is selected
		"c2": "block",  //
		"d1": "inline", // disabled options are skipped for the default
		"d2": "block",  //
	} {
		if got := styles.Style(byID(id)).Display; got != want {
			t.Errorf("#%s Display = %q, want %q", id, got, want)
		}
	}
}
