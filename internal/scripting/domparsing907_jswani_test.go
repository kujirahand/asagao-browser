//go:build asagao_js

package scripting

import "testing"

// Issue #907: Range.createContextualFragment parses markup in the
// context of the range's start node and returns a DocumentFragment.
func TestCreateContextualFragment(t *testing.T) {
	got := runJS(t, `
var range = document.createRange();
range.selectNodeContents(document.body);
var frag = range.createContextualFragment("<p class=testclass> Hi! <p>Hi!");
console.log(frag.nodeType, frag.childNodes.length, frag.firstChild.tagName, frag.firstChild.getAttribute("class"));
var detached = document.createRange();
detached.detach();
detached.createContextualFragment("");
console.log("detached ok");
var threw = false;
try { range.createContextualFragment(); } catch (e) { threw = e instanceof TypeError; }
console.log("no-arg TypeError:", threw);`)
	want := "log: 11 2 P testclass|log: detached ok|log: no-arg TypeError: true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: a script from createContextualFragment runs when the
// fragment is appended to the document, not before.
func TestCreateContextualFragmentScriptRunsOnInsert(t *testing.T) {
	got := runJS(t, `
window.ccfRan = 0;
var range = document.createRange();
range.selectNodeContents(document.body);
var frag = range.createContextualFragment("<script>window.ccfRan = 1;</sc" + "ript>");
console.log("before insert:", window.ccfRan);
document.body.appendChild(frag);
console.log("after insert:", window.ccfRan);`)
	want := "log: before insert: 0|log: after insert: 1"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: insertAdjacentHTML throws DOMExceptions per spec: a
// SyntaxError for an invalid position, and NoModificationAllowedError
// for beforebegin/afterend when the parent is null or a Document.
func TestInsertAdjacentHTMLErrors(t *testing.T) {
	got := runJS(t, `
function nameOf(fn) {
  try { fn(); return "no-throw"; } catch (e) { return e.name + "/" + e.code; }
}
var el = document.createElement("div");
console.log(nameOf(function() { el.insertAdjacentHTML("bar", "foo"); }));
console.log(nameOf(function() { el.insertAdjacentHTML("beforebegin", "x"); }));
console.log(nameOf(function() { el.insertAdjacentHTML("afterend", "x"); }));
console.log(nameOf(function() { document.documentElement.insertAdjacentHTML("beforebegin", "x"); }));
console.log(nameOf(function() { document.documentElement.insertAdjacentHTML("afterend", "x"); }));`)
	want := "log: SyntaxError/12|log: NoModificationAllowedError/7|log: NoModificationAllowedError/7|log: NoModificationAllowedError/7|log: NoModificationAllowedError/7"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: a script parsed by insertAdjacentHTML into a detached
// element must not run when the element is later connected (browsers
// mark fragment-parsed scripts already started).
func TestInsertAdjacentHTMLScriptStaysInert(t *testing.T) {
	got := runJS(t, `
window.iahRan = 0;
var outer = document.createElement("div");
outer.insertAdjacentHTML("beforeend", "<script>window.iahRan = 1;</sc" + "ript>");
document.body.appendChild(outer);
console.log(window.iahRan);`)
	want := "log: 0"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: an unclosed <script> at the end of a fragment parse is
// marked already started (HTML fragment parsing algorithm): it never
// runs, even when its text is completed later or it is cloned.
func TestUnclosedFragmentScriptNeverRuns(t *testing.T) {
	got := runJS(t, `
window.unclosedRan = false;
var outer = document.createElement("div");
outer.innerHTML = "<script id=u>window.unclosedRan = true;";
document.body.appendChild(outer);
var script = document.getElementById("u");
console.log("on insert:", window.unclosedRan);
script.appendChild(document.createTextNode(""));
var clone = script.cloneNode(true);
document.body.appendChild(clone);
console.log("clone:", window.unclosedRan);`)
	want := "log: on insert: false|log: clone: false"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: setting innerHTML / outerHTML to undefined stringifies
// the value like a WebIDL DOMString ("undefined"), it does not
// become the empty string.
func TestInnerOuterHTMLUndefinedConversion(t *testing.T) {
	got := runJS(t, `
var d = document.createElement("div");
d.innerHTML = undefined;
console.log(JSON.stringify(d.textContent));
d.innerHTML = null;
console.log(JSON.stringify(d.textContent));
var host = document.createElement("div");
var kid = document.createElement("span");
host.appendChild(kid);
kid.outerHTML = undefined;
console.log(JSON.stringify(host.textContent));`)
	want := `log: "undefined"|log: ""|log: "undefined"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: setting outerHTML on an element whose parent is a
// Document throws NoModificationAllowedError.
func TestOuterHTMLDocumentChildThrows(t *testing.T) {
	got := runJS(t, `
var name = "no-throw";
try { document.documentElement.outerHTML = "<html></html>"; }
catch (e) { name = e.name + "/" + e.code; }
console.log(name);`)
	want := "log: NoModificationAllowedError/7"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
