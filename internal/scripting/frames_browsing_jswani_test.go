//go:build asagao_js

package scripting

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// frameFileSession starts a session over markup, with dir as the
// session base directory (the loader's saved-files directory), runs
// src and returns the console log.
func frameFileSession(t *testing.T, dir, markup, src string) *syncLog {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncLog{}
	session := NewSession(doc, nil, nil, logs.add)
	t.Cleanup(session.Close)
	session.SetBaseDir(dir)
	session.Run([]Script{{Name: "inline", Source: src}})
	session.Sync(func() {})
	return logs
}

func writeFrameFile(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// An iframe whose src the loader fetched keeps a document of the
// fetched type: an XML file gives an XML document (no body, case
// preserving createElement, null namespace), an XHTML file an XHTML
// document (HTML namespace, but still no case folding). The src is
// root-relative, as in the WPT files (Issue #876).
func TestFrameXMLAndXHTMLDocuments(t *testing.T) {
	dir := t.TempDir()
	writeFrameFile(t, dir, "common/dummy.xml", "<foo>Dummy XML document</foo>\n")
	writeFrameFile(t, dir, "common/dummy.xhtml",
		"<!DOCTYPE html>\n<html xmlns=\"http://www.w3.org/1999/xhtml\"><head><title>Dummy XHTML document</title></head><body /></html>\n")
	logs := frameFileSession(t, dir, `
		<iframe id="x" src="/common/dummy.xml" data-asagao-src="/common/dummy.xml"></iframe>
		<iframe id="h" src="/common/dummy.xhtml" data-asagao-src="/common/dummy.xhtml"></iframe>`, `
		var xd = document.getElementById("x").contentDocument;
		console.log("xml-root", xd.documentElement.tagName, xd.documentElement.textContent);
		console.log("xml-type", xd.contentType, xd.body === null, xd instanceof XMLDocument);
		var xe = xd.createElement("FOO");
		console.log("xml-create", xe.tagName, xe.localName, String(xe.namespaceURI));
		var hd = document.getElementById("h").contentDocument;
		console.log("xhtml-text", hd.documentElement.textContent);
		console.log("xhtml-type", hd.contentType);
		var he = hd.createElement("FOO");
		console.log("xhtml-create", he.tagName, he.localName, String(he.namespaceURI));
	`)
	wantLogs(t, logs,
		"log: xml-root foo Dummy XML document",
		"log: xml-type application/xml true true",
		"log: xml-create FOO FOO null",
		"log: xhtml-text Dummy XHTML document",
		"log: xhtml-type application/xhtml+xml",
		"log: xhtml-create FOO FOO http://www.w3.org/1999/xhtml",
	)
}

// A frame document's defaultView is the frame's window, so
// doc.defaultView.DOMException and friends resolve (Issue #876).
func TestFrameDocumentDefaultView(t *testing.T) {
	_, logs := frameSession(t, `<iframe id="f"></iframe>`, `
		var f = document.getElementById("f");
		var d = f.contentDocument;
		console.log("dv", d.defaultView === f.contentWindow, typeof d.defaultView.DOMException);
		console.log("main-dv", document.defaultView === window);
	`)
	wantLogs(t, logs, "log: dv true function", "log: main-dv true")
}

// A load handler assigned to window.onload runs when the window
// load event fires, like an addEventListener handler (Issue #876).
func TestWindowOnloadPropertyFires(t *testing.T) {
	_, logs := frameSession(t, `<p>x</p>`, `
		window.onload = function() { console.log("onload fired"); };
		console.log("set", typeof window.onload);
	`)
	wantLogs(t, logs, "log: set function", "log: onload fired")
}

// window.frames supports indexed access to the child windows, in
// document order, like window.length (Issue #876).
func TestWindowFramesIndexedAccess(t *testing.T) {
	_, logs := frameSession(t, `<iframe id="a"></iframe><iframe id="b" srcdoc="<p>s</p>"></iframe>`, `
		var a = document.getElementById("a"), b = document.getElementById("b");
		console.log("idx", frames[0] === a.contentWindow, frames[1] === b.contentWindow);
		console.log("oob", frames[2] === undefined, frames.length);
		console.log("self-frames", window.frames === window, a.contentWindow.frames === a.contentWindow);
		console.log("frame-oob", a.contentWindow.frames[0] === undefined);
	`)
	wantLogs(t, logs, "log: idx true true", "log: oob true 2",
		"log: self-frames true true", "log: frame-oob true")
}

// Document.prototype factory methods and Node.prototype.cloneNode
// can be borrowed and applied to another document / node: the
// operation follows the this value's document, as cross-realm WPT
// tests do (Issue #876).
func TestPrototypeFactoryBorrowing(t *testing.T) {
	_, logs := frameSession(t, `<p id="x">hi</p>`, `
		var other = document.implementation.createHTMLDocument("t");
		var el = Document.prototype.createElement.call(other, "P");
		console.log("borrowed-element", el.tagName, el.ownerDocument === other);
		var text = Document.prototype.createTextNode.apply(other, ["x"]);
		console.log("borrowed-text", text.data, text.ownerDocument === other);
		var p = document.getElementById("x");
		var clone = Node.prototype.cloneNode.call(p, true);
		console.log("borrowed-clone", clone !== p, clone.tagName, clone.textContent);
		var imported = Document.prototype.importNode.call(document, el);
		console.log("borrowed-import", imported.tagName, imported.ownerDocument === document);
	`)
	wantLogs(t, logs,
		"log: borrowed-element P true",
		"log: borrowed-text x true",
		"log: borrowed-clone true P hi",
		"log: borrowed-import P true",
	)
}

// tagName follows the node's current document: an element created
// in an HTML document reports its qualified name as-is once it is
// adopted into an XML document (Issue #876).
func TestTagNameFollowsAdoptionIntoXMLDocument(t *testing.T) {
	_, logs := frameSession(t, ``, `
		var el = document.createElement("t");
		console.log("before", el.tagName, el.nodeName);
		var xmlDoc = document.implementation.createDocument(
			"http://www.w3.org/1999/xhtml", "div", null);
		xmlDoc.documentElement.appendChild(el);
		console.log("after", el.tagName, el.nodeName);
	`)
	wantLogs(t, logs, "log: before T T", "log: after t t")
}

// createElement on an XHTML document does not ASCII-lowercase the
// name (that step is for HTML documents only), but the element
// still lands in the HTML namespace (Issue #876).
func TestCreateElementInXHTMLDocumentKeepsCase(t *testing.T) {
	_, logs := frameSession(t, ``, `
		var doc = new DOMParser().parseFromString("<root/>", "application/xhtml+xml");
		var el = doc.createElement("FOO");
		console.log("xhtml", el.localName, el.tagName, String(el.namespaceURI));
		var xdoc = new DOMParser().parseFromString("<root/>", "text/xml");
		var xel = xdoc.createElement("FOO");
		console.log("xml", xel.localName, xel.tagName, String(xel.namespaceURI));
	`)
	wantLogs(t, logs,
		"log: xhtml FOO FOO http://www.w3.org/1999/xhtml",
		"log: xml FOO FOO null",
	)
}
