//go:build asagao_js

package scripting

import "testing"

// Node.nodeValue and CharacterData.data (Issue #496): React's
// hydration text check reads textNode.nodeValue; it used to be
// undefined here, so every SSR text mismatched and React dropped
// the hydrated tree. These tests pin the DOM-spec behavior: the
// value lives on text and comment nodes, elements and documents
// report null, and assigning null to either nodeValue or data
// stores the empty string: both attributes carry
// [LegacyNullToEmptyString] in the DOM Standard's IDL, which
// maps null only — undefined still stringifies (an earlier
// version of this test pinned data as a plain DOMString where
// null stringified too; WPT CharacterData-data.html and the IDL
// say otherwise, corrected in Issue #866).

func TestNodeValueAndData(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a"><p id="p">hello</p></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
var p = document.getElementById("p");
var text = p.childNodes[0];
if (text.nodeType !== 3) bad.push("nodeType=" + text.nodeType);
if (text.nodeValue !== "hello") bad.push("text nodeValue=" + text.nodeValue);
if (text.data !== "hello") bad.push("text data=" + text.data);
text.nodeValue = "world";
if (text.data !== "world") bad.push("nodeValue set -> data=" + text.data);
if (text.textContent !== "world") bad.push("nodeValue set -> textContent=" + text.textContent);
if (p.textContent !== "world") bad.push("parent text=" + p.textContent);
text.data = "again";
if (text.nodeValue !== "again") bad.push("data set -> nodeValue=" + text.nodeValue);
text.nodeValue = null;
if (text.nodeValue !== "") bad.push("nodeValue null set -> " + JSON.stringify(text.nodeValue));
// data is [LegacyNullToEmptyString] too: null becomes the
// empty string, but undefined still stringifies.
text.data = "x";
text.data = null;
if (text.data !== "") bad.push("data null set -> " + JSON.stringify(text.data));
text.data = undefined;
if (text.data !== "undefined") bad.push("data undefined set -> " + JSON.stringify(text.data));
// Elements, fragments and the document report null, and assigning
// to an element's nodeValue is a no-op.
if (p.nodeValue !== null) bad.push("element nodeValue=" + p.nodeValue);
p.nodeValue = "nope";
if (p.nodeValue !== null) bad.push("element nodeValue after set=" + p.nodeValue);
if (document.nodeValue !== null) bad.push("document nodeValue=" + document.nodeValue);
document.nodeValue = "nope";
if (document.nodeValue !== null) bad.push("document nodeValue after set=" + document.nodeValue);
var frag = document.createDocumentFragment();
if (frag.nodeValue !== null) bad.push("fragment nodeValue=" + frag.nodeValue);
// Comments carry the value too.
var c = document.createComment("note");
if (c.nodeValue !== "note") bad.push("comment nodeValue=" + c.nodeValue);
if (c.data !== "note") bad.push("comment data=" + c.data);
c.nodeValue = "edited";
if (c.data !== "edited") bad.push("comment nodeValue set -> data=" + c.data);
c.data = "back";
if (c.nodeValue !== "back") bad.push("comment data set -> nodeValue=" + c.nodeValue);
// A text node created from script behaves the same.
var t2 = document.createTextNode("made");
if (t2.nodeValue !== "made" || t2.data !== "made") bad.push("createTextNode=" + t2.nodeValue + "/" + t2.data);
bad.join(",");
`, "nodevalue")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("nodeValue/data failures: %s", got)
	}
}

// Assigning through nodeValue queues a characterData mutation
// record with the old value, like a textContent assignment does.
func TestNodeValueMutationRecord(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var kid = document.getElementById("kid");
var text = kid.childNodes[0];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) {
    seen.push(r.type + "@" + r.target.nodeName + "=" + r.oldValue);
  });
});
ob.observe(text, { characterData: true, characterDataOldValue: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("kid").childNodes[0].nodeValue = "world";
"done"`)
	got := evalMutation(t, ts, `seen.join(",")`)
	want := "characterData@#text=hello"
	if got != want {
		t.Errorf("nodeValue mutation records:\n got %q\nwant %q", got, want)
	}
}
