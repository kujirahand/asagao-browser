//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// Issue #896: the transition / animation events generated from style
// changes, and the legacy webkit-prefixed listeners of the DOM invoke.

// waitAnimLog waits until the session log contains want.
func waitAnimLog(t *testing.T, ts *testSession, want string) {
	t.Helper()
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(ts.logs.String(), want) })
}

const animTransitionSetup = `
var el = document.createElement('div');
document.body.appendChild(el);
el.addEventListener('transitionrun', function (e) { console.log('run', e.propertyName, e.elapsedTime) });
getComputedStyle(el).color;
el.style.color = 'green';
el.style.transition = 'color 30ms';
`

func TestTransitionEndLegacyListener(t *testing.T) {
	ts := newTestSession(t, `<body></body>`)
	ts.run([]Script{{Name: "s", Source: `
var elLog = function (e) { console.log('legacy', e.type, e.propertyName, e.elapsedTime, e.isTrusted, e instanceof TransitionEvent) };
` + animTransitionSetup + `
el.addEventListener('webkitTransitionEnd', elLog);
el.addEventListener('transitionstart', function (e) { console.log('start', e.propertyName) });
`}})
	ts.waitJob(t)
	waitAnimLog(t, ts, "log: run color 0")
	waitAnimLog(t, ts, "log: start color")
	if strings.Contains(ts.logs.String(), "legacy") {
		t.Fatalf("transitionend fired before its duration: %s", ts.logs.String())
	}
	ts.clk.Advance(30 * time.Millisecond)
	waitAnimLog(t, ts, "log: legacy webkitTransitionEnd color 0.03 true true")
}

func TestTransitionEndListenerSuppressesLegacy(t *testing.T) {
	ts := newTestSession(t, `<body></body>`)
	ts.run([]Script{{Name: "s", Source: animTransitionSetup + `
el.addEventListener('webkitTransitionEnd', function () { console.log('legacy') });
el.addEventListener('transitionend', function (e) { console.log('end', e.type, e.propertyName) });
`}})
	ts.waitJob(t)
	waitAnimLog(t, ts, "log: run color 0")
	ts.clk.Advance(30 * time.Millisecond)
	waitAnimLog(t, ts, "log: end transitionend color")
	if strings.Contains(ts.logs.String(), "legacy") {
		t.Errorf("legacy listener ran alongside a transitionend listener: %s", ts.logs.String())
	}
}

func TestTransitionNoBeforeChangeStyle(t *testing.T) {
	// An element styled before any style flush has no before-change
	// style, so nothing transitions; a later change does.
	ts := newTestSession(t, `<body></body>`)
	ts.run([]Script{{Name: "s", Source: `
var el = document.createElement('div');
el.style.transition = 'color 30ms';
el.style.color = 'green';
el.addEventListener('transitionrun', function (e) { console.log('run', e.propertyName) });
document.body.appendChild(el);
getComputedStyle(el).color;
el.style.color = 'blue';
`}})
	ts.waitJob(t)
	waitAnimLog(t, ts, "log: run color")
	if n := strings.Count(ts.logs.String(), "log: run color"); n != 1 {
		t.Errorf("transitionrun fired %d times, want 1: %s", n, ts.logs.String())
	}
}

func TestUntrustedEventSkipsLegacy(t *testing.T) {
	ts := newTestSession(t, `<div id="d"></div>`)
	ts.run([]Script{{Name: "s", Source: `
var d = document.getElementById('d');
d.addEventListener('webkitTransitionEnd', function () { console.log('legacy') });
d.addEventListener('webkitAnimationStart', function () { console.log('legacy-anim') });
d.dispatchEvent(new TransitionEvent('transitionend'));
d.dispatchEvent(new AnimationEvent('animationstart'));
var t = new EventTarget();
t.addEventListener('webkitTransitionEnd', function () { console.log('legacy-target') });
t.dispatchEvent(new TransitionEvent('transitionend'));
console.log('done');
`}})
	ts.waitJob(t)
	if got := ts.logs.String(); got != "log: done" {
		t.Errorf("log = %q, want only done", got)
	}
}

func TestAnimationEventsAndLegacyListeners(t *testing.T) {
	ts := newTestSession(t, `<style>@keyframes test { 0% { color: red } 100% { color: green } }</style><body></body>`)
	ts.run([]Script{{Name: "s", Source: `
var el = document.createElement('div');
document.body.appendChild(el);
el.addEventListener('webkitAnimationStart', function (e) { console.log('legacy-start', e.type, e.animationName, e.isTrusted) });
el.addEventListener('animationend', function (e) { console.log('end', e.animationName, e.elapsedTime) });
el.addEventListener('webkitAnimationEnd', function () { console.log('legacy-end') });
el.style.animation = 'test 30ms';
`}})
	ts.waitJob(t)
	waitAnimLog(t, ts, "log: legacy-start webkitAnimationStart test true")
	ts.clk.Advance(30 * time.Millisecond)
	waitAnimLog(t, ts, "log: end test 0.03")
	if strings.Contains(ts.logs.String(), "legacy-end") {
		t.Errorf("legacy animationend listener ran alongside an animationend listener: %s", ts.logs.String())
	}
}

func TestWindowAnimationHandlerProperties(t *testing.T) {
	ts := newTestSession(t, `<style>@keyframes test { 0% { color: red } 100% { color: green } }</style><body></body>`)
	ts.run([]Script{{Name: "s", Source: `
console.log('init', window.onanimationend === null, window.onwebkitanimationend === null, window.ontransitionend === null);
window.onanimationend = function (e) { console.log('win-end', e.type, e.animationName, this === window) };
var el = document.createElement('div');
document.body.appendChild(el);
el.addEventListener('animationstart', function () { console.log('el-start') });
el.style.animation = 'test 30ms';
`}})
	ts.waitJob(t)
	waitAnimLog(t, ts, "log: init true true true")
	// The style-change task must run (and schedule the animationend
	// timer against the un-advanced clock) before the clock moves,
	// or the end lands 30ms past the advanced time.
	waitAnimLog(t, ts, "log: el-start")
	ts.clk.Advance(30 * time.Millisecond)
	waitAnimLog(t, ts, "log: win-end animationend test true")
}

func TestAnimationIterationsAndCancel(t *testing.T) {
	ts := newTestSession(t, `<style>@keyframes spin { to { color: red } }</style><body></body>`)
	ts.run([]Script{{Name: "s", Source: `
var el = document.createElement('div');
document.body.appendChild(el);
['animationstart', 'animationiteration', 'animationend', 'animationcancel'].forEach(function (type) {
	el.addEventListener(type, function (e) { console.log(type, e.animationName, e.elapsedTime) });
});
el.style.animation = 'spin 10ms infinite';
`}})
	ts.waitJob(t)
	waitAnimLog(t, ts, "log: animationstart spin 0")
	ts.clk.Advance(10 * time.Millisecond)
	waitAnimLog(t, ts, "log: animationiteration spin 0.01")
	ts.clk.Advance(10 * time.Millisecond)
	waitAnimLog(t, ts, "log: animationiteration spin 0.02")
	if _, _, err := ts.eval(`el.style.animation = 'none'`, "cancel"); err != nil {
		t.Fatal(err)
	}
	waitAnimLog(t, ts, "log: animationcancel spin")
	if strings.Contains(ts.logs.String(), "animationend") {
		t.Errorf("infinite animation ended: %s", ts.logs.String())
	}
}

func TestAnimationWithoutKeyframesFiresNothing(t *testing.T) {
	ts := newTestSession(t, `<style>@keyframes other { to { color: red } }</style><body></body>`)
	ts.run([]Script{{Name: "s", Source: `
var el = document.createElement('div');
document.body.appendChild(el);
el.addEventListener('animationstart', function (e) { console.log('start', e.animationName) });
el.style.animation = 'missing 10ms';
var ok = document.createElement('div');
document.body.appendChild(ok);
ok.addEventListener('animationstart', function (e) { console.log('start', e.animationName) });
ok.style.animation = 'other 10ms';
`}})
	ts.waitJob(t)
	waitAnimLog(t, ts, "log: start other")
	if strings.Contains(ts.logs.String(), "start missing") {
		t.Errorf("animation without @keyframes started: %s", ts.logs.String())
	}
}
