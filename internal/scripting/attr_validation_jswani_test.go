//go:build asagao_js

package scripting

import "testing"

func TestAttrValidation(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
["", "a b", "a/b", "a=b"].forEach(function(n) {
  try { e.setAttribute(n, "v"); console.log("no throw"); }
  catch (x) { console.log(x.name, e.hasAttribute(n)); }
});
try { e.toggleAttribute("a b"); console.log("no throw"); } catch (x) { console.log(x.name); }
try { e.toggleAttribute(); console.log("no throw"); } catch (x) { console.log(x.name, e.hasAttribute("undefined")); }
try { e.setAttribute("x"); console.log("no throw"); } catch (x) { console.log(x.name, e.hasAttribute("x")); }`)
	want := "log: InvalidCharacterError false|log: InvalidCharacterError false|log: InvalidCharacterError false|log: InvalidCharacterError false|log: InvalidCharacterError|log: TypeError false|log: TypeError false"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestToggleAttributeNormal(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
console.log(e.toggleAttribute("open"), e.hasAttribute("open"));
console.log(e.toggleAttribute("open"), e.hasAttribute("open"));
console.log(e.toggleAttribute("open", true), e.hasAttribute("open"));
console.log(e.toggleAttribute("open", true), e.hasAttribute("open"));
console.log(e.toggleAttribute("open", false), e.hasAttribute("open"));
console.log(e.toggleAttribute("open", false), e.hasAttribute("open"));`)
	want := "log: true true|log: false false|log: true true|log: true true|log: false false|log: false false"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// An explicit undefined argument is not a missing argument: WebIDL
// converts it to the string "undefined", a valid attribute name.
func TestToggleAttributeExplicitUndefined(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
console.log(e.toggleAttribute(undefined), e.hasAttribute("undefined"));
console.log(e.toggleAttribute(undefined), e.hasAttribute("undefined"));`)
	want := "log: true true|log: false false"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestAttrLookupInvalidName(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
console.log(e.getAttribute("a b") === null, e.hasAttribute("a b"));
try { e.removeAttribute("a b"); console.log("ok"); } catch (x) { console.log("threw", x.name); }`)
	want := "log: true false|log: ok"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestAttrASCIILowercase(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
e.setAttribute("DATA-X", "1");
console.log(e.getAttribute("data-x"));
e.setAttribute("Ä", "1");
console.log(e.getAttribute("Ä"), e.getAttribute("ä"));`)
	want := "log: 1|log: 1 null"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
