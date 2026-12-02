//go:build asagao_js

package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Issue #74: getElementsByTagName on document and elements, with the
// root element itself included for the document version.
func TestGetElementsByTagName(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<div id="a"><p>one</p><P>two</P><span><p>three</p></span></div>`),
		nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		console.log("doc-p", document.getElementsByTagName("p").length);
		console.log("doc-P", document.getElementsByTagName("P").length);
		console.log("doc-html", document.getElementsByTagName("html").length,
			document.getElementsByTagName("html")[0] === document.documentElement);
		console.log("doc-star", document.getElementsByTagName("*").length);
		var div = document.getElementById("a");
		console.log("el-p", div.getElementsByTagName("p").length,
			div.getElementsByTagName("p")[2].textContent);
		console.log("el-self", div.getElementsByTagName("div").length);
		console.log("none", document.getElementsByTagName("table").length);
		console.log("head", document.head.tagName, document.getElementsByTagName("head")[0] === document.head);
	`}})
	s.sync(func() {})
	got := logs.String()
	for _, frag := range []string{"log: doc-p 3", "log: doc-P 3", "log: doc-html 1 true",
		"log: el-p 3 three", "log: el-self 0", "log: none 0", "log: head HEAD true"} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
}

// Issue #74: the interface constructors exist, wrappers carry the
// matching prototypes, and calling a constructor throws.
func TestInterfaceConstructors(t *testing.T) {
	logs := &syncLog{}
	// The parser keeps script elements out of the tree (they live in
	// doc.Scripts), so the script element here is one inserted by the
	// test itself and read back through getElementsByTagName.
	s := startSession(parseDoc(t, `<div id="d">x</div>`),
		nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		document.head.appendChild(document.createElement("script"));
		var sc = document.getElementsByTagName("script")[0];
		var div = document.getElementById("d");
		console.log("types", typeof HTMLScriptElement, typeof HTMLElement, typeof Node);
		console.log("script-chain", sc instanceof HTMLScriptElement, sc instanceof HTMLElement,
			sc instanceof Element, sc instanceof Node);
		console.log("div-chain", div instanceof HTMLDivElement, div instanceof HTMLScriptElement,
			div instanceof HTMLElement);
		console.log("created", document.createElement("script") instanceof HTMLScriptElement,
			document.createElement("input") instanceof HTMLInputElement,
			document.createElement("h3") instanceof HTMLHeadingElement,
			document.createElement("bogus") instanceof HTMLElement);
		console.log("doc", document instanceof HTMLDocument, document instanceof Document);
		try { new HTMLScriptElement(); console.log("ctor", "no-throw"); }
		catch (e) { console.log("ctor", e instanceof TypeError); }
	`}})
	s.sync(func() {})
	want := strings.Join([]string{
		"log: types function function function",
		"log: script-chain true true true true",
		"log: div-chain true false true",
		"log: created true true true true",
		"log: doc true true",
		"log: ctor true",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #74: the classic dynamic-loader pattern — create a script,
// set .src as a property, append it to <head> — fetches and runs it;
// inline scripts inserted with appendChild run at once; a node never
// runs twice.
func TestDynamicScripts(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://example.com/lib.js" {
			t.Errorf("unexpected request: %s", req.URL)
		}
		return makeResponse(req, 200, "200 OK", `console.log("lib-loaded");`, http.Header{"Content-Type": {"text/javascript"}}), nil
	})}
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p id="x">hi</p>`), pageURL, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.run([]Script{{Name: "inline", Source: `
		var lib = document.createElement("script");
		lib.src = "../lib.js";
		document.getElementsByTagName("head")[0].appendChild(lib);
		var inline = document.createElement("script");
		inline.text = "console.log('inline-ran')";
		document.head.appendChild(inline);
		document.body.appendChild(inline); // moved, must not run again
		console.log("sync-done");
	`}})
	waitUntil(t, 5*time.Second, func() bool {
		return strings.Contains(logs.String(), "lib-loaded")
	})
	got := logs.String()
	if n := strings.Count(got, "inline-ran"); n != 1 {
		t.Errorf("inline-ran count = %d, want 1: %s", n, got)
	}
	if strings.Index(got, "inline-ran") > strings.Index(got, "sync-done") {
		t.Errorf("inline script did not run synchronously: %s", got)
	}
}

// Issue #74: window.addEventListener works, click events reach the
// window at the end of the bubble path, and DOMContentLoaded / load
// fire after the initial scripts.
func TestWindowEventsAndLoad(t *testing.T) {
	logs := &syncLog{}
	doc := parseDoc(t, `<button id="b">x</button>`)
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		window.addEventListener("click", function(e) {
			console.log("win-click", e.target.id, e.currentTarget === window);
		});
		document.addEventListener("DOMContentLoaded", function() { console.log("dcl"); });
		window.addEventListener("load", function() { console.log("loaded"); });
		console.log("script-ran");
	`}})
	s.sync(func() {})
	want := "log: script-ran|log: dcl|log: loaded"
	if got := logs.String(); got != want {
		t.Fatalf("logs:\n got %s\nwant %s", got, want)
	}
	ran, _ := s.dispatchClick(byID(doc, "b"))
	if !ran {
		t.Fatal("dispatchClick reported no listener ran")
	}
	s.sync(func() {})
	if got := logs.String(); !strings.HasSuffix(got, "|log: win-click b true") {
		t.Errorf("window click listener: %s", got)
	}
}
