//go:build asagao_js

package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

func parseAndStartSession(t *testing.T, html string) (*dom.Document, *scripting.Session) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	sess := scripting.NewSession(doc, nil, nil, nil)
	t.Cleanup(sess.Close)
	var scripts []scripting.Script
	for _, s := range doc.Scripts {
		scripts = append(scripts, scripting.Script{Source: s.Text, Name: "inline"})
	}
	sess.Run(scripts)
	return doc, sess
}

func TestWaitPageSelectorDynamic(t *testing.T) {
	doc, sess := parseAndStartSession(t, `<html><body>
		<div id="root"></div>
		<script>
			setTimeout(function() {
				var el = document.createElement('span');
				el.className = 'loaded';
				el.textContent = 'DONE';
				document.getElementById('root').appendChild(el);
			}, 100);
		</script>
	</body></html>`)

	err := WaitPage(doc, sess, true, WaitOptions{
		Selector:    ".loaded",
		WaitTimeout: 2 * time.Second,
		Timeout:     5 * time.Second,
		Settle:      300 * time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatalf("WaitPage(.loaded) = %v", err)
	}
}

func TestWaitPageSelectorBypassesIntervalSettle(t *testing.T) {
	// A page with a fast setInterval would never settle on its own, but
	// -wait-selector should return as soon as the element appears.
	doc, sess := parseAndStartSession(t, `<html><body>
		<div id="root"></div>
		<script>
			setInterval(function() {}, 30);
			setTimeout(function() {
				var el = document.createElement('p');
				el.id = 'target';
				document.getElementById('root').appendChild(el);
			}, 80);
		</script>
	</body></html>`)

	start := time.Now()
	err := WaitPage(doc, sess, true, WaitOptions{
		Selector:    "#target",
		WaitTimeout: 3 * time.Second,
		Timeout:     10 * time.Second,
		Settle:      300 * time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatalf("WaitPage(#target) = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("WaitPage(#target) took %v, expected prompt return", elapsed)
	}
}

func TestWaitPageSelectorTimeout(t *testing.T) {
	doc, sess := parseAndStartSession(t, `<html><body><p>hello</p></body></html>`)
	err := WaitPage(doc, sess, true, WaitOptions{
		Selector:    ".never",
		WaitTimeout: 150 * time.Millisecond,
		Timeout:     5 * time.Second,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("WaitPage(.never) = %v, want timeout error", err)
	}
}

func TestWaitPageScriptDynamicAndTruthy(t *testing.T) {
	doc, sess := parseAndStartSession(t, `<html><body>
		<script>
			window.__ready = false;
			setTimeout(function() { window.__ready = 'yes'; }, 100);
		</script>
	</body></html>`)

	err := WaitPage(doc, sess, true, WaitOptions{
		Script:      "window.__ready",
		WaitTimeout: 2 * time.Second,
		Timeout:     5 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("WaitPage(script) = %v", err)
	}
}

func TestWaitPageScriptFalsyTimesOut(t *testing.T) {
	// Ensure falsy values like 0, "", null, false do not satisfy -wait-script.
	doc, sess := parseAndStartSession(t, `<html><body><script>window.__v = 0;</script></body></html>`)
	err := WaitPage(doc, sess, true, WaitOptions{
		Script:      "window.__v",
		WaitTimeout: 150 * time.Millisecond,
		Timeout:     5 * time.Second,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("WaitPage(script=0) = %v, want timeout error", err)
	}
}

func TestWaitPageScriptErrorAborts(t *testing.T) {
	doc, sess := parseAndStartSession(t, `<html><body></body></html>`)
	err := WaitPage(doc, sess, true, WaitOptions{
		Script:      `throw new Error("bad condition")`,
		WaitTimeout: 2 * time.Second,
		Timeout:     5 * time.Second,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "bad condition") {
		t.Fatalf("WaitPage(script throw) = %v, want bad condition error", err)
	}
}

func TestWaitPageCombinedOrder(t *testing.T) {
	doc, sess := parseAndStartSession(t, `<html><body>
		<div id="root"></div>
		<script>
			setTimeout(function() {
				var el = document.createElement('div');
				el.id = 'step1';
				document.getElementById('root').appendChild(el);
				setTimeout(function() {
					window.__step2 = true;
					setTimeout(function() {
						el.textContent = 'STEP3';
					}, 60);
				}, 60);
			}, 60);
		</script>
	</body></html>`)

	err := WaitPage(doc, sess, true, WaitOptions{
		Selector:    "#step1",
		Script:      "window.__step2 === true",
		Delay:       120 * time.Millisecond,
		WaitTimeout: 2 * time.Second,
		Timeout:     5 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("WaitPage(combined) = %v", err)
	}
	var got string
	sess.Sync(func() {
		got = dom.Serialize(dom.RootOf(doc.Body))
	})
	if !strings.Contains(got, "STEP3") {
		t.Errorf("DOM = %s, want STEP3 after combined wait", got)
	}
}

func TestWaitSettleSessionWaitsForBusyJob(t *testing.T) {
	// A single timer job that runs longer than settle (100ms) must not cause
	// WaitSettleSession to return early while the job is still executing.
	doc, sess := parseAndStartSession(t, `<html><body>
		<p id="out">init</p>
		<script>
			setTimeout(function() {
				var end = Date.now() + 260;
				while (Date.now() < end) {}
				document.getElementById('out').textContent = 'DONE';
			}, 20);
		</script>
	</body></html>`)

	warned := false
	timedOut := WaitSettleSession(context.Background(), sess, 5*time.Second, 100*time.Millisecond, func(string) {
		warned = true
	})
	if timedOut || warned {
		t.Fatalf("WaitSettleSession timedOut=%v warned=%v, want settled", timedOut, warned)
	}
	var got string
	sess.Sync(func() { got = dom.Serialize(dom.RootOf(doc.Body)) })
	if !strings.Contains(got, "DONE") {
		t.Errorf("DOM = %s, want DONE (WaitSettleSession returned before busy job finished)", got)
	}
}

func TestWaitSettleSessionWaitsForDelayedFetch(t *testing.T) {
	// Issue #835: a fetch whose response arrives after the page has
	// gone quiet must still be waited for: its completion job changes
	// the document, so settling before it lands snapshots a stale
	// layout. The response delay (700ms) is well beyond the settle
	// window (200ms), so without network tracking the wait returns
	// with the placeholder text still in place, deterministically.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/data" {
			time.Sleep(700 * time.Millisecond)
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("FETCHED"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	pageURL, err := url.Parse(srv.URL + "/page.html")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(`<html><body>
		<p id="out">init</p>
		<script>
			fetch("/data").then(function(r) { return r.text(); }).then(function(txt) {
				document.getElementById('out').textContent = txt;
			});
		</script>
	</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	sess := scripting.NewSession(doc, pageURL, nil, nil)
	t.Cleanup(sess.Close)
	sess.SetHTTPClient(srv.Client())
	var scripts []scripting.Script
	for _, s := range doc.Scripts {
		scripts = append(scripts, scripting.Script{Source: s.Text, Name: "inline"})
	}
	sess.Run(scripts)

	timedOut := WaitSettleSession(context.Background(), sess, 5*time.Second, 200*time.Millisecond, nil)
	if timedOut {
		t.Fatal("WaitSettleSession timed out, want settled after the fetch landed")
	}
	var got string
	sess.Sync(func() { got = dom.Serialize(dom.RootOf(doc.Body)) })
	if !strings.Contains(got, "FETCHED") {
		t.Errorf("DOM = %s, want FETCHED (WaitSettleSession returned while the fetch was still in flight)", got)
	}
}

func TestWaitSettleSessionWaitsForDelayedDynamicScript(t *testing.T) {
	// Issue #835: the Wikipedia table-of-contents change arrives via a
	// lazily loaded module script. A dynamically inserted external
	// script whose fetch is still in flight must keep the page from
	// settling, and the DOM change its execution makes must be the
	// state the wait returns with.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mod.js" {
			time.Sleep(700 * time.Millisecond)
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write([]byte(`document.getElementById('out').textContent = 'MODULE';`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	pageURL, err := url.Parse(srv.URL + "/page.html")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(`<html><body>
		<p id="out">init</p>
		<script>
			var sc = document.createElement('script');
			sc.src = "/mod.js";
			document.head.appendChild(sc);
		</script>
	</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	sess := scripting.NewSession(doc, pageURL, nil, nil)
	t.Cleanup(sess.Close)
	sess.SetHTTPClient(srv.Client())
	var scripts []scripting.Script
	for _, s := range doc.Scripts {
		scripts = append(scripts, scripting.Script{Source: s.Text, Name: "inline"})
	}
	sess.Run(scripts)

	timedOut := WaitSettleSession(context.Background(), sess, 5*time.Second, 200*time.Millisecond, nil)
	if timedOut {
		t.Fatal("WaitSettleSession timed out, want settled after the module script ran")
	}
	var got string
	sess.Sync(func() { got = dom.Serialize(dom.RootOf(doc.Body)) })
	if !strings.Contains(got, "MODULE") {
		t.Errorf("DOM = %s, want MODULE (WaitSettleSession returned while the script fetch was still in flight)", got)
	}
}

func TestWaitSettleSessionIgnoresNonMutatingInterval(t *testing.T) {
	// An empty setInterval (period < settle) changes nothing, so the page
	// must still settle instead of waiting for the timeout (Issue #757).
	_, sess := parseAndStartSession(t, `<html><body>
		<p id="out">init</p>
		<script>setInterval(function() {}, 50);</script>
	</body></html>`)

	start := time.Now()
	timedOut := WaitSettleSession(context.Background(), sess, 5*time.Second, 250*time.Millisecond, nil)
	if timedOut {
		t.Fatal("WaitSettleSession timed out, want settled")
	}
	if d := time.Since(start); d >= 2*time.Second {
		t.Fatalf("WaitSettleSession took %v, want < 2s", d)
	}
}

func TestWaitSettleSessionWaitsForMutatingInterval(t *testing.T) {
	// An interval that rewrites the DOM a few times keeps the page unsettled
	// until it stops; the final value must be present when it returns.
	doc, sess := parseAndStartSession(t, `<html><body>
		<p id="out">init</p>
		<script>
			var n = 0;
			setInterval(function() {
				if (n < 4) {
					document.getElementById('out').textContent = 'changed' + n;
					n++;
				}
			}, 100);
		</script>
	</body></html>`)

	timedOut := WaitSettleSession(context.Background(), sess, 5*time.Second, 250*time.Millisecond, nil)
	if timedOut {
		t.Fatal("WaitSettleSession timed out, want settled")
	}
	var got string
	sess.Sync(func() { got = dom.Serialize(dom.RootOf(doc.Body)) })
	if !strings.Contains(got, "changed3") {
		t.Errorf("DOM = %s, want changed3", got)
	}
}

func TestWaitSettleSessionContextTimeoutInterrupts(t *testing.T) {
	_, sess := parseAndStartSession(t, `<html><body>
		<script>
			setTimeout(function() { while (true) {} }, 10);
		</script>
	</body></html>`)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	var warnMsg string
	start := time.Now()
	timedOut := WaitSettleSession(ctx, sess, 5*time.Second, 100*time.Millisecond, func(msg string) {
		warnMsg = msg
	})
	if !timedOut || warnMsg == "" {
		t.Fatalf("WaitSettleSession timedOut=%v warn=%q, want timeout warning", timedOut, warnMsg)
	}
	sess.Sync(func() {})
	if d := time.Since(start); d > time.Second {
		t.Fatalf("WaitSettleSession + Sync took %v, want prompt interrupt on ctx deadline", d)
	}
}

func TestWaitPageCanceledDoesNotRunWaitScript(t *testing.T) {
	doc, sess := parseAndStartSession(t, `<html><body></body></html>`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := WaitPageContext(ctx, doc, sess, true, WaitOptions{
		Script: `document.title = "unexpected"; true`, Timeout: time.Second,
	}, nil)
	if err == nil {
		t.Fatal("expected timeout")
	}
	got, _, err := sess.Eval(`document.title`, "check")
	if err != nil || got == "unexpected" {
		t.Fatalf("wait script ran after cancellation: title=%q err=%v", got, err)
	}
}
