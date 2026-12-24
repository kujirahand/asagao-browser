//go:build asagao_js

package scripting

import "testing"

// Issue #907 (WPT style_attribute_html): the style attribute parses
// into a declaration block whose cssText serializes each declaration
// with a trailing semicolon; invalid declarations drop out, while
// the raw attribute value is left as set.
func TestStyleAttributeSerialization(t *testing.T) {
	got := runJS(t, `
var doc = (new DOMParser()).parseFromString('<div style="color: red">Foo</div>', 'text/html');
var div = doc.querySelector('div');
console.log("t1:", JSON.stringify(div.style.cssText), div.style.color, JSON.stringify(div.getAttribute('style')));
div.setAttribute('style', 'color:: invalid');
console.log("t2:", JSON.stringify(div.style.cssText), JSON.stringify(div.style.color), JSON.stringify(div.getAttribute('style')));
div.setAttribute('style', 'color: green');
console.log("t3:", JSON.stringify(div.style.cssText), div.style.color);
div.style.backgroundColor = 'blue';
console.log("t4:", JSON.stringify(div.style.cssText), JSON.stringify(div.getAttribute('style')));
`)
	want := `log: t1: "color: red;" red "color: red"|log: t2: "" "" "color:: invalid"|log: t3: "color: green;" green|log: t4: "color: green; background-color: blue;" "color: green; background-color: blue;"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
