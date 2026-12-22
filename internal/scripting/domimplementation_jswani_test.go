//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// runImpl runs src against a page with a #main div and returns the
// console.log lines.
func runImpl(t *testing.T, src string) []string {
	t.Helper()
	log, out := collectLog()
	doc := parseDoc(t, `<html><head><title>T</title></head><body><div id="main"><p>orig</p></div></body></html>`)
	New().Run(doc, []Script{{Name: "t", Source: src}}, log)
	lines := make([]string, len(*out))
	for i, l := range *out {
		lines[i] = strings.TrimPrefix(l, "log: ")
	}
	return lines
}

func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("log = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("log[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestCreateHTMLDocumentBasics(t *testing.T) {
	got := runImpl(t, `
var d = document.implementation.createHTMLDocument('Hello <b>');
console.log(d.title, d.nodeType, !!d.documentElement, d.documentElement.tagName, !!d.head, !!d.body);
d.body.innerHTML = '<form><input name="a"></form><p>x</p>';
console.log(d.body.childNodes.length, d.body.childNodes[0].tagName, !!d.querySelector('input[name=a]'));
var e = d.createElement('span'); d.body.appendChild(e);
var m = d.createElement('meta'); d.head.appendChild(m);
console.log(d.body.childNodes.length, d.head.lastChild === m);
var u = document.implementation.createHTMLDocument();
console.log(JSON.stringify(u.title), typeof document.implementation.createHTMLDocument('').body);
console.log(d.styleSheets.length);
`)
	wantLines(t, got,
		"Hello <b> 9 true HTML true true",
		"2 FORM true",
		"3 true",
		`"" object`,
		"0",
	)
}

func TestCreateHTMLDocumentAdoption(t *testing.T) {
	got := runImpl(t, `
var doc2 = document.implementation.createHTMLDocument('');
doc2.body.innerHTML = '<div class="x">hi</div>';
var el = doc2.body.firstChild;
console.log(el.className, el.textContent);
var made = doc2.createElement('em'); made.id = 'made'; made.textContent = 'm';
document.body.appendChild(el);
document.body.appendChild(made);
console.log(document.querySelector('.x').textContent, document.getElementById('made').textContent);
console.log(doc2.getElementById('made') === null, doc2.body.childNodes.length);
`)
	wantLines(t, got, "x hi", "hi m", "true 0")
}

func TestCreateHTMLDocumentDoesNotPolluteMain(t *testing.T) {
	got := runImpl(t, `
var before = document.body.innerHTML;
var d = document.implementation.createHTMLDocument('');
d.body.innerHTML = '<div id="main">other</div><i class="z">z</i>';
console.log(document.body.innerHTML === before, document.querySelector('#main').textContent, document.querySelector('.z'));
console.log(d.querySelector('#main').textContent, d.getElementsByTagName('i').length);
console.log(document.title);
`)
	wantLines(t, got, "true orig null", "other 1", "T")
}

func TestDetachedDocumentImplementation(t *testing.T) {
	got := runImpl(t, `
var d = document.implementation.createHTMLDocument('');
// Each document has its own DOMImplementation object (Issue #866
// stage 6): a doctype's ownerDocument is the document whose
// implementation created it, which requires per-document objects.
console.log(d.implementation === document.implementation, d.implementation instanceof DOMImplementation);
console.log(typeof d.implementation.createHTMLDocument);
// Since Issue #866 an element's ownerDocument is its own
// document, including for detached documents.
console.log(d.body.ownerDocument === d, d.createElement('div').ownerDocument === d);
`)
	wantLines(t, got, "false true", "function", "true true")
}

func TestDOMImplementationMisc(t *testing.T) {
	got := runImpl(t, `
var impl = document.implementation;
console.log(impl.hasFeature('HTML', '1.0') === true, impl instanceof DOMImplementation);
var dt = impl.createDocumentType('html', 'pub', 'sys');
console.log(dt.name, dt.nodeType, dt.publicId, dt.systemId);
var x = impl.createDocument(null, 'root', null);
console.log(x.documentElement.tagName, x.createElement('a').tagName, x.body);
try { new DOMImplementation(); } catch (e) { console.log(e.name); }
`)
	wantLines(t, got, "true true", "html 10 pub sys", "root a null", "TypeError")
}

// The main document must keep using the Document.prototype query
// methods (Issue #541: no own property), while a detached document
// gets own properties bound to its own root (the prototype versions
// are bound to the main document and would throw for it).
func TestQuerySelectorMainVsDetached(t *testing.T) {
	got := runImpl(t, `
console.log(document.hasOwnProperty('querySelector'), document.querySelector('#main').id);
var d = document.implementation.createHTMLDocument('');
d.body.innerHTML = '<p id="det">x</p>';
console.log(d.hasOwnProperty('querySelector'), d.querySelector('#det').id, d.querySelector('#main'));
`)
	wantLines(t, got, "false main", "true det null")
}
