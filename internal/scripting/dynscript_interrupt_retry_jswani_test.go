//go:build asagao_js

package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Issue #835 (residual): a dynamically inserted external script whose
// execution is stopped by the per-job time limit leaves the page in a
// state no later work repairs: the fetch is done (no network in
// flight), the script's load event fires anyway, but the code never
// ran to completion. On Wikipedia this is how mw.loader was observed
// stuck in "loading" — the load.php response is a single
// mw.loader.impl(...) call, so an aborted execution never registers
// the module, and nothing ever retries it.
//
// The script body below models that shape: the first execution is
// cut off by the watchdog before it can register its completion, and
// a re-execution (which a browser would never have needed, because a
// browser does not stop a classic script mid-run) finishes at once.
// The session must re-run an interrupted dynamic script once, in a
// fresh job, before firing its load event.
func TestDynScriptInterruptedExecutionIsRetriedOnce(t *testing.T) {
	body := `
		if (window.__attempted) {
			console.log("second-run");
			window.__done = true;
		} else {
			window.__attempted = true;
			console.log("first-run");
			var t = Date.now();
			while (Date.now() - t < 3000) {}
			window.__done = "first-run-completed";
		}
	`
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return makeResponse(req, 200, "OK", body,
			http.Header{"Content-Type": {"text/javascript"}}), nil
	})}
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	logs := &syncLog{}
	// A 300ms job limit against a 3000ms busy loop: the first
	// execution is interrupted deterministically, whatever the
	// machine speed, because both the watchdog and the loop measure
	// wall time.
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 300*time.Millisecond, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.run([]Script{{Name: "inline", Source: `
		var sc = document.createElement("script");
		sc.src = "slow.js";
		sc.addEventListener("load", function() { console.log("load-fired", window.__done); });
		sc.addEventListener("error", function() { console.log("error-fired"); });
		window.addEventListener("load", function() { console.log("window-load", window.__done); });
		document.head.appendChild(sc);
	`}})
	waitUntil(t, 10*time.Second, func() bool {
		return strings.Contains(logs.String(), "window-load")
	})
	got := logs.String()
	if !strings.Contains(got, "log: first-run") {
		t.Errorf("first execution did not start: %s", got)
	}
	if !strings.Contains(got, "log: second-run") {
		t.Errorf("interrupted dynamic script was not re-executed: %s", got)
	}
	if !strings.Contains(got, "log: load-fired true") {
		t.Errorf("load event did not observe the completed re-execution: %s", got)
	}
	if !strings.Contains(got, "log: window-load true") {
		t.Errorf("window load event did not observe the completed re-execution: %s", got)
	}
	// Order: the re-execution completes first, then the script's own
	// load event, then the window load event.
	iSecond := strings.Index(got, "log: second-run")
	iLoad := strings.Index(got, "log: load-fired true")
	iWin := strings.Index(got, "log: window-load true")
	if !(iSecond >= 0 && iSecond < iLoad && iLoad < iWin) {
		t.Errorf("event order = second-run@%d load@%d window-load@%d, want increasing: %s", iSecond, iLoad, iWin, got)
	}
	if strings.Contains(got, "error-fired") {
		t.Errorf("error event fired for an eventually successful script: %s", got)
	}
	if n := s.pendingNet.Load(); n != 0 {
		t.Errorf("pendingNet = %d after the script completed, want 0", n)
	}
	// pendingDyn must be released exactly once across the first
	// execution and the retry: an early release would fire the
	// window load event before the retry ran, a double release
	// would drive the count negative and wedge later loads.
	var pd int
	s.sync(func() { pd = s.pendingDyn })
	if pd != 0 {
		t.Errorf("pendingDyn = %d after the script completed, want 0", pd)
	}
	waitUntil(t, 2*time.Second, func() bool { return !s.busy() })
}

// A dynamic script that never finishes, however often it runs, must
// not be retried forever: exactly one re-execution, then the load
// event fires as it does today for a failed script.
func TestDynScriptInterruptedTwiceIsNotRetriedAgain(t *testing.T) {
	body := `
		window.__runs = (window.__runs || 0) + 1;
		console.log("run", window.__runs);
		var t = Date.now();
		while (Date.now() - t < 3000) {}
	`
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return makeResponse(req, 200, "OK", body,
			http.Header{"Content-Type": {"text/javascript"}}), nil
	})}
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 300*time.Millisecond, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.run([]Script{{Name: "inline", Source: `
		var sc = document.createElement("script");
		sc.src = "forever.js";
		sc.addEventListener("load", function() { console.log("load-fired"); });
		document.head.appendChild(sc);
	`}})
	waitUntil(t, 10*time.Second, func() bool {
		return strings.Contains(logs.String(), "load-fired")
	})
	got := logs.String()
	if !strings.Contains(got, "log: run 1") || !strings.Contains(got, "log: run 2") {
		t.Errorf("script did not run exactly twice (original + one retry): %s", got)
	}
	if strings.Contains(got, "log: run 3") {
		t.Errorf("script was retried more than once: %s", got)
	}
	waitUntil(t, 2*time.Second, func() bool { return !s.busy() })
}
