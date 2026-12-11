//go:build asagao_js

package scripting

import "testing"

// Issue #580: document.links / anchors / images / forms were undefined,
// so `for (const e of document.links)` threw a TypeError.
func TestDocumentCollections580(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<a href="/x" id="l1">x</a><a name="top" id="n1">top</a><a id="plain">p</a>
<map><area href="/area" id="ar"></map><img src="a.png"><img src="b.png"><form id="f"></form>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b) { if (a !== b) bad.push(label + "=" + a + "!=" + b); }
eq("links", document.links.length, 2);
eq("anchors", document.anchors.length, 1);
eq("images", document.images.length, 2);
eq("forms", document.forms.length, 1);
var ids = [];
for (var e of document.links) ids.push(e.id);
eq("links ids", ids.join(","), "l1,ar");
eq("anchor id", document.anchors[0].id, "n1");
eq("links instanceof", document.links[0] instanceof HTMLAnchorElement, true);
eq("images instanceof", document.images[0] instanceof HTMLImageElement, true);
eq("forms instanceof", document.forms[0] instanceof HTMLFormElement, true);
document.body.appendChild(document.createElement("img"));
eq("images after append", document.images.length, 3);
bad.join("; ");
`, "collections580")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatal(got)
	}
}
