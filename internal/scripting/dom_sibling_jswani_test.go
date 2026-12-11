//go:build asagao_js

package scripting

import "testing"

// Issue #404: jQuery 1.12.2 died during its load-time support checks
// because firstChild (and its sibling accessors) were undefined, so
// `div.firstChild.nodeType` threw. These accessors and cloneNode are
// the DOM primitives that block exercises.
func TestSiblingAccessors404(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a"><p id="p1">one</p>mid<span id="s1">two</span></div><div id="empty"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b) { if (a !== b) bad.push(label + "=" + a + "!=" + b); }
var a = document.getElementById("a");
var p1 = document.getElementById("p1");
var s1 = document.getElementById("s1");
eq("firstChild", a.firstChild, p1);
eq("lastChild", a.lastChild, s1);
eq("firstChild.nodeType", a.firstChild.nodeType, 1);
// The middle child is the "mid" text node.
var mid = p1.nextSibling;
if (!mid || mid.nodeType !== 3 || mid.textContent !== "mid") bad.push("nextSibling text=" + (mid && mid.textContent));
eq("nextSibling elem", mid && mid.nextSibling, s1);
eq("previousSibling", s1.previousSibling, mid);
eq("prev of first", p1.previousSibling, null);
eq("next of last", s1.nextSibling, null);
eq("empty firstChild", document.getElementById("empty").firstChild, null);
eq("empty lastChild", document.getElementById("empty").lastChild, null);
eq("detached next", document.createElement("i").nextSibling, null);
// Live view: after appending, firstChild/lastChild follow.
var b = document.createElement("b");
a.appendChild(b);
eq("lastChild after append", a.lastChild, b);
eq("b.previousSibling", b.previousSibling, s1);
bad.join(",");
`, "siblings404")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("sibling accessor failures: %s", got)
	}
}

func TestCloneNode404(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a" class="x"><p>one</p><p>two</p></div><input id="i" type="checkbox" checked>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b) { if (a !== b) bad.push(label + "=" + a + "!=" + b); }
var a = document.getElementById("a");
// Shallow clone: same tag/attributes, no children, no parent.
var sh = a.cloneNode(false);
eq("shallow tag", sh.tagName, "DIV");
eq("shallow class", sh.getAttribute("class"), "x");
eq("shallow children", sh.childNodes.length, 0);
eq("shallow parent", sh.parentNode, null);
// Deep clone: children copied, parent links point into the clone.
var dp = a.cloneNode(true);
eq("deep children", dp.childNodes.length, 2);
eq("deep child text", dp.firstChild.textContent, "one");
eq("deep last text", dp.lastChild.textContent, "two");
eq("deep child parent", dp.firstChild.parentNode, dp);
if (dp.firstChild === a.firstChild) bad.push("deep clone shares child objects");
// Independence: mutating the clone leaves the original alone.
dp.setAttribute("class", "y");
dp.firstChild.textContent = "changed";
eq("original class", a.getAttribute("class"), "x");
eq("original text", a.firstChild.textContent, "one");
// cloneNode() with no argument is a shallow clone.
eq("no-arg clone children", a.cloneNode().childNodes.length, 0);
// Form state survives cloning (jQuery's support checks read it).
var ic = document.getElementById("i").cloneNode(false);
eq("clone checked", ic.checked, true);
bad.join(",");
`, "clone404")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("cloneNode failures: %s", got)
	}
}

// The exact jQuery 1.12.2 load-time support sequence that failed on
// Rakuten's top page (Issue #404), reduced to the DOM operations it
// performs before it can finish initializing.
func TestJQuerySupportSequence404(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
var div = document.createElement("div"),
    fragment = document.createDocumentFragment(),
    input = document.createElement("input");
div.innerHTML = "  <link/><table></table><a href='/a'>a</a><input type='checkbox'/>";
if (div.firstChild.nodeType !== 3) bad.push("leadingWhitespace firstChild=" + div.firstChild);
if (!!div.getElementsByTagName("tbody").length) bad.push("tbody");
if (!div.getElementsByTagName("link").length) bad.push("htmlSerialize");
var navClone = document.createElement("nav").cloneNode(true);
if (navClone === null || typeof navClone !== "object") bad.push("html5Clone");
input.type = "checkbox";
input.checked = true;
fragment.appendChild(input);
if (!input.checked) bad.push("appendChecked");
div.innerHTML = "<textarea>x</textarea>";
if (!div.cloneNode(true).lastChild.defaultValue) bad.push("noCloneChecked");
fragment.appendChild(div);
input = document.createElement("input");
input.setAttribute("type", "radio");
input.setAttribute("checked", "checked");
input.setAttribute("name", "t");
div.appendChild(input);
if (!div.cloneNode(true).cloneNode(true).lastChild.checked) bad.push("checkClone");
bad.join(",");
`, "jq-support404")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("jQuery support sequence failures: %s", got)
	}
}

// jQuery's event support probe (same initialization pass) reads
// div.attributes["onsubmit"] after setting the attribute: named
// access on the attributes map must answer, not undefined.
func TestAttributesNamedAccess404(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a" class="x"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
var el = document.getElementById("a");
if (!el.attributes["class"] || el.attributes["class"].value !== "x") bad.push("named class");
el.setAttribute("onsubmit", "t");
if (!el.attributes["onsubmit"] || el.attributes["onsubmit"].value !== "t") bad.push("named onsubmit");
if (el.attributes["onsubmit"].expando !== undefined) bad.push("expando read");
if (el.attributes.length !== 3) bad.push("length=" + el.attributes.length);
if (el.attributes[0].name !== "class" || el.attributes[1].name !== "id" || el.attributes[2].name !== "onsubmit") bad.push("index order");
if (el.attributes["missing"] !== undefined) bad.push("missing not undefined");
// A numeric attribute name must not corrupt the indexed view.
var n = document.createElement("div");
n.setAttribute("10", "z");
n.setAttribute("class", "y");
if (n.attributes.length !== 2) bad.push("numeric length=" + n.attributes.length);
if (n.attributes[0].name !== "10" || n.attributes[1].name !== "class") bad.push("numeric index order");
if (n.attributes["class"].value !== "y") bad.push("numeric named class");
bad.join(",");
`, "attrs404")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("attributes named access failures: %s", got)
	}
}
