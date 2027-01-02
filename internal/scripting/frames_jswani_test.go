//go:build asagao_js

package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// frameSession starts a session over the given body markup, runs src and
// returns the console log.
func frameSession(t *testing.T, markup, src string) (*jswaniSession, *syncLog) {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, markup), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(s.close)
	s.run([]Script{{Name: "inline", Source: src}})
	s.sync(func() {})
	return s, logs
}

func wantLogs(t *testing.T, logs *syncLog, wants ...string) {
	t.Helper()
	got := logs.String()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs: %s", want, got)
		}
	}
}

func TestFrameContentWindowAndDocument(t *testing.T) {
	_, logs := frameSession(t, `<iframe id="f"></iframe>`, `
		var f = document.getElementById("f");
		var w = f.contentWindow, d = f.contentDocument;
		console.log("types", typeof w, typeof d);
		console.log("doc-same", d === w.document);
		console.log("frameElement", w.frameElement === f);
		console.log("parent", w.parent === window, w.top === window);
		console.log("self", w.window === w, w.self === w);
		console.log("stable", f.contentWindow === w);
	`)
	wantLogs(t, logs, "log: types object object", "log: doc-same true",
		"log: frameElement true", "log: parent true true",
		"log: self true true", "log: stable true")
}

func TestFrameDocumentIsSeparate(t *testing.T) {
	_, logs := frameSession(t, `<iframe id="f"></iframe>`, `
		var d = document.getElementById("f").contentDocument;
		console.log("parts", !!d.head, !!d.body, !!d.documentElement);
		var p = d.createElement("p");
		p.id = "inner";
		d.body.appendChild(p);
		console.log("frame-find", d.querySelector("#inner") === p);
		console.log("main-find", document.querySelector("#inner"));
	`)
	wantLogs(t, logs, "log: parts true true true", "log: frame-find true",
		"log: main-find null")
}

func TestFrameInlineScriptRunsInFrame(t *testing.T) {
	_, logs := frameSession(t, `<iframe id="f"></iframe>`, `
		var d = document.getElementById("f").contentDocument;
		var sc = d.createElement("script");
		sc.text = "document.body.setAttribute('data-ran', 'yes');" +
			"console.log('self-ok', window === self, parent !== window, typeof frameElement);";
		d.body.appendChild(sc);
		console.log("frame-body", d.body.getAttribute("data-ran"));
		console.log("main-body", document.body.getAttribute("data-ran"));
	`)
	wantLogs(t, logs, "log: frame-body yes", "log: main-body null",
		"log: self-ok true true object")
}

func TestFrameExternalScriptRunsInFrame(t *testing.T) {
	s, logs := dynSession(t, 200, `document.body.setAttribute("data-ext", "yes");
		console.log("ext-ran", parent !== window);`)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var d = document.createElement("iframe");
		document.body.appendChild(d);
		var fd = d.contentDocument;
		var sc = fd.createElement("script");
		sc.src = "lib.js";
		sc.onload = function() {
			console.log("onload", fd.body.getAttribute("data-ext"),
				document.body.getAttribute("data-ext"));
		};
		fd.body.appendChild(sc);
	`}})
	waitUntil(t, 5*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: onload")
	})
	wantLogs(t, logs, "log: ext-ran true", "log: onload yes null")
}

// The about:blank load of an inserted iframe keeps the document a script
// already reached through contentDocument, so a script put there still
// gets its load event when its response arrives after the frame's load.
func TestFrameBlankLoadKeepsDocument(t *testing.T) {
	respond := make(chan struct{})
	logs := &syncLog{}
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-respond
		return makeResponse(req, 200, "OK", `console.log("ext-ran");`,
			http.Header{"Content-Type": {"text/javascript"}}), nil
	})})
	s.run([]Script{{Name: "inline", Source: `
		var d = document.createElement("iframe");
		document.body.appendChild(d);
		var fd = d.contentDocument, fw = d.contentWindow;
		fd.body.textContent = "kept";
		d.onload = function() {
			console.log("frame load", d.contentDocument === fd, d.contentWindow === fw, d.contentDocument.body.textContent);
		};
		var sc = fd.createElement("script");
		sc.src = "lib.js";
		sc.onload = function() { console.log("script load"); };
		fd.body.appendChild(sc);
	`}})
	released := false
	release := func() {
		if !released {
			released = true
			close(respond)
		}
	}
	defer release()
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "log: frame load") })
	release()
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "log: script load") })
	wantLogs(t, logs, "log: frame load true true kept", "log: ext-ran", "log: script load")
}

func TestFrameTopLevelFrameElementAndLength(t *testing.T) {
	_, logs := frameSession(t, `<iframe></iframe><p>x</p><iframe></iframe>`, `
		console.log("fe", window.frameElement === null);
		console.log("len", window.length, window.frames.length);
	`)
	wantLogs(t, logs, "log: fe true", "log: len 2 2")
}

func TestFrameSrcdoc(t *testing.T) {
	_, logs := frameSession(t, `<iframe id="f" srcdoc="<p>hello srcdoc</p>"></iframe>`, `
		var w = document.getElementById("f").contentWindow;
		console.log("text", w.document.body.textContent.indexOf("hello srcdoc") >= 0);
		console.log("href", w.location.href);
	`)
	wantLogs(t, logs, "log: text true", "log: href about:srcdoc")
}

func TestFrameNonFrameElementHasNoContentWindow(t *testing.T) {
	_, logs := frameSession(t, `<div id="d"></div>`, `
		var d = document.getElementById("d");
		console.log("cw", typeof d.contentWindow, typeof d.contentDocument);
	`)
	wantLogs(t, logs, "log: cw undefined undefined")
}
