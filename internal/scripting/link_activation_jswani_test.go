//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #793: script-initiated clicks on an anchor must run the
// link's activation behavior. Yahoo! JAPAN's click logger
// (DSCustomLogger) preventDefaults the real click to log it, then
// re-triggers navigation by dispatching a click on a cloned anchor;
// with no activation behavior the link died and the page never
// opened.

const yahooLinkHTML = `<html><body><div id="m"><a id="a" href="https://news.yahoo.co.jp/pickup/6606022">news</a></div></body></html>`

func TestLinkActivationClickMethod(t *testing.T) {
	ts := newTestSessionURL(t, "https://www.yahoo.co.jp/", yahooLinkHTML)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `document.getElementById("a").click();`}})
	ts.waitJob(t)
	wantNav(t, ch, "https://news.yahoo.co.jp/pickup/6606022", false, false)
}

func TestLinkActivationDispatchEvent(t *testing.T) {
	ts := newTestSessionURL(t, "https://www.yahoo.co.jp/", yahooLinkHTML)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		var a = document.getElementById("a");
		var ev = document.createEvent("MouseEvents");
		ev.initEvent("click", true, false);
		a.dispatchEvent(ev);
	`}})
	ts.waitJob(t)
	wantNav(t, ch, "https://news.yahoo.co.jp/pickup/6606022", false, false)
}

// The Yahoo! pattern itself: a bubbling listener on an ancestor
// preventDefaults the host click, then dispatches a click on a
// detached clone of the anchor. The clone's dispatch has no listener
// left to cancel it, so its activation behavior must navigate.
func TestLinkActivationYahooLoggerPattern(t *testing.T) {
	ts := newTestSessionURL(t, "https://www.yahoo.co.jp/", yahooLinkHTML)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		document.getElementById("m").addEventListener("click", function(e) {
			e.preventDefault();
			var c = document.getElementById("a").cloneNode(true);
			var ev = document.createEvent("MouseEvents");
			ev.initEvent("click", true, false);
			c.dispatchEvent(ev);
		});
	`}})
	ts.waitJob(t)
	ran, prevented := ts.dispatchClick(byID(ts.doc, "a"))
	if !ran || !prevented {
		t.Fatalf("host click: ran=%v prevented=%v, want true/true", ran, prevented)
	}
	ts.waitJob(t)
	wantNav(t, ch, "https://news.yahoo.co.jp/pickup/6606022", false, false)
}

// A script click on a descendant of an anchor follows the anchor,
// as a real click on the descendant does in browsers.
func TestLinkActivationDescendantOfAnchor(t *testing.T) {
	ts := newTestSessionURL(t, "https://www.yahoo.co.jp/",
		`<html><body><a id="a" href="https://news.yahoo.co.jp/pickup/6606022"><span id="s">news</span></a></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `document.getElementById("s").click();`}})
	ts.waitJob(t)
	wantNav(t, ch, "https://news.yahoo.co.jp/pickup/6606022", false, false)
}

// A click that a script cancels must not navigate, whichever way it
// was triggered.
func TestLinkActivationPreventedClickDoesNotNavigate(t *testing.T) {
	ts := newTestSessionURL(t, "https://www.yahoo.co.jp/", yahooLinkHTML)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		var a = document.getElementById("a");
		a.addEventListener("click", function(e) { e.preventDefault(); });
		a.click();
		var ev = document.createEvent("MouseEvents");
		ev.initEvent("click", true, true);
		a.dispatchEvent(ev);
	`}})
	ts.waitJob(t)
	wantNoNav(t, ch)
}

// EventTarget.prototype.dispatchEvent borrowed onto an element runs
// the same activation behavior.
func TestLinkActivationViaEventTargetPrototype(t *testing.T) {
	ts := newTestSessionURL(t, "https://www.yahoo.co.jp/", yahooLinkHTML)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		var a = document.getElementById("a");
		var ev = new MouseEvent("click", {bubbles: true, cancelable: true});
		EventTarget.prototype.dispatchEvent.call(a, ev);
	`}})
	ts.waitJob(t)
	wantNav(t, ch, "https://news.yahoo.co.jp/pickup/6606022", false, false)
}

// A fragment-only href stays a same-document navigation: no host
// navigation request, and the session URL picks up the fragment.
func TestLinkActivationFragmentStaysInSession(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start",
		`<html><body><a id="a" href="#sec">jump</a></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		document.getElementById("a").click();
		console.log("hash", location.hash);
	`}})
	ts.waitJob(t)
	wantNoNav(t, ch)
	if !strings.Contains(ts.logs.String(), "log: hash #sec") {
		t.Errorf("logs missing fragment update: %s", ts.logs.String())
	}
}

// Non-click events and non-link elements never activate.
func TestLinkActivationOnlyForClicksOnLinks(t *testing.T) {
	ts := newTestSessionURL(t, "https://www.yahoo.co.jp/",
		`<html><body><a id="a" href="https://example.com/x">x</a><div id="d" href="https://example.com/bad">d</div></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		var a = document.getElementById("a");
		var ev = document.createEvent("MouseEvents");
		ev.initEvent("mousedown", true, false);
		a.dispatchEvent(ev);
		document.getElementById("d").click();
	`}})
	ts.waitJob(t)
	wantNoNav(t, ch)
}
