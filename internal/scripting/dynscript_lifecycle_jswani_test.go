//go:build asagao_js

package scripting

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// dynSession starts a session whose HTTP client answers every request
// with the given status and JavaScript body (or a transport error when
// status is 0).
func dynSession(t *testing.T, status int, body string) (*jswaniSession, *syncLog) {
	t.Helper()
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if status == 0 {
			return nil, errors.New("boom")
		}
		return makeResponse(req, status, http.StatusText(status), body,
			http.Header{"Content-Type": {"text/javascript"}}), nil
	})}
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	s.setHTTPClient(client)
	return s, logs
}

// Issue #569: a dynamically inserted inline script must see itself in
// document.currentScript while it runs (Turbopack chunks register
// themselves through it), and the previous value must be restored
// afterwards, including across nested insertions.
func TestDynScriptInlineCurrentScript(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		console.log("outer-before", document.currentScript);
		var b = document.createElement("script");
		window.__b = b;
		b.text = "console.log('B-self', document.currentScript === window.__b);" +
			"var c = document.createElement('script');" +
			"window.__c = c;" +
			"c.text = \"console.log('C-self', document.currentScript === window.__c)\";" +
			"document.head.appendChild(c);" +
			"console.log('B-restored', document.currentScript === window.__b);";
		document.head.appendChild(b);
		console.log("outer-after", document.currentScript);
	`}})
	s.sync(func() {})
	got := logs.String()
	for _, want := range []string{
		"log: outer-before null", "log: B-self true", "log: C-self true",
		"log: B-restored true", "log: outer-after null",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs: %s", want, got)
		}
	}
}

// Issue #569: a dynamically inserted external script runs with
// document.currentScript pointing at its own element, and its load
// event fires after execution (property handler and listener alike),
// with currentScript back to null by then.
func TestDynScriptExternalCurrentScriptAndLoad(t *testing.T) {
	body := `console.log("exec", document.currentScript !== null,
		document.currentScript.tagName,
		document.currentScript.getAttribute("src"));`
	s, logs := dynSession(t, 200, body)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var sc = document.createElement("script");
		sc.src = "lib.js";
		sc.onload = function() { console.log("load-prop", document.currentScript); };
		sc.addEventListener("load", function(e) { console.log("load-listener", e.target === sc); });
		sc.addEventListener("error", function() { console.log("error-fired"); });
		document.head.appendChild(sc);
	`}})
	waitUntil(t, 5*time.Second, func() bool {
		return strings.Contains(logs.String(), "load-listener true")
	})
	got := logs.String()
	if !strings.Contains(got, "log: exec true SCRIPT lib.js") {
		t.Errorf("external script did not run with itself as currentScript: %s", got)
	}
	if !strings.Contains(got, "log: load-prop null") {
		t.Errorf("onload property handler did not fire: %s", got)
	}
	if strings.Contains(got, "error-fired") {
		t.Errorf("error event fired for a successful script: %s", got)
	}
	if strings.Index(got, "exec") > strings.Index(got, "load-prop") {
		t.Errorf("load fired before the script executed: %s", got)
	}
}

// A dynamic script that throws still leaves document.currentScript
// restored for the code that inserted it.
func TestDynScriptThrowRestoresCurrentScript(t *testing.T) {
	s, logs := dynSession(t, 200, `throw new Error("extfail");`)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var inner = document.createElement("script");
		inner.text = "throw new Error('innerfail');";
		document.head.appendChild(inner);
		console.log("after-inline-throw", document.currentScript);
		var outer = document.createElement("script");
		window.__outer = outer;
		outer.text = "var c = document.createElement('script');" +
			"c.text = \"throw new Error('nestedfail');\";" +
			"document.head.appendChild(c);" +
			"console.log('outer-restored', document.currentScript === window.__outer);";
		document.head.appendChild(outer);
		var ext = document.createElement("script");
		ext.src = "throws.js";
		ext.addEventListener("load", function() {
			console.log("ext-load-cs", document.currentScript);
		});
		document.head.appendChild(ext);
	`}})
	waitUntil(t, 5*time.Second, func() bool {
		return strings.Contains(logs.String(), "ext-load-cs null")
	})
	got := logs.String()
	for _, want := range []string{
		"log: after-inline-throw null", "log: outer-restored true", "log: ext-load-cs null",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs: %s", want, got)
		}
	}
}

// Issue #569 / #581: a dynamic external script that fails to load
// fires error (and never load, and never executes).
func TestDynScriptExternalErrorEvent(t *testing.T) {
	for _, status := range []int{404, 0} {
		s, logs := dynSession(t, status, `console.log("should-not-run");`)
		s.run([]Script{{Name: "inline", Source: `
			var sc = document.createElement("script");
			sc.src = "missing.js";
			sc.onerror = function() { console.log("error-prop"); };
			sc.addEventListener("error", function(e) { console.log("error-listener", e.target === sc); });
			sc.addEventListener("load", function() { console.log("load-fired"); });
			document.head.appendChild(sc);
		`}})
		waitUntil(t, 5*time.Second, func() bool {
			return strings.Contains(logs.String(), "error-listener true")
		})
		got := logs.String()
		if !strings.Contains(got, "log: error-prop") {
			t.Errorf("status %d: onerror property handler did not fire: %s", status, got)
		}
		if strings.Contains(got, "load-fired") || strings.Contains(got, "should-not-run") {
			t.Errorf("status %d: load fired or script executed on failure: %s", status, got)
		}
		s.close()
	}
}

// A dynamic external script that throws while executing still fires
// load: the fetch succeeded, only the code failed (as in browsers).
func TestDynScriptExternalThrowStillLoads(t *testing.T) {
	s, logs := dynSession(t, 200, `throw new Error("execfail");`)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var sc = document.createElement("script");
		sc.src = "throws.js";
		sc.addEventListener("load", function() { console.log("load-after-throw"); });
		sc.addEventListener("error", function() { console.log("error-fired"); });
		document.head.appendChild(sc);
	`}})
	waitUntil(t, 5*time.Second, func() bool {
		return strings.Contains(logs.String(), "load-after-throw")
	})
	if strings.Contains(logs.String(), "error-fired") {
		t.Errorf("error event fired for an executed script: %s", logs.String())
	}
}
