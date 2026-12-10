//go:build asagao_js

package browser

import (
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
