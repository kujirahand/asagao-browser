//go:build asagao_js

package scripting

import "testing"

// Phase 7 of Issue #881: the non-Node EventTargets (MessagePort,
// OffscreenCanvas, AbortSignal, FileReader, Performance) answer the
// full EventTarget interface — addEventListener / removeEventListener
// / dispatchEvent with the standalone-target dispatch semantics
// (capture before bubble at the target, pre-set stop flags honored,
// window.event set while listeners run).

func TestMessagePortDispatchEvent(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		var port = new MessageChannel().port1;
		console.log(typeof port.dispatchEvent);
		var order = [];
		port.addEventListener("test", () => order.push("bubbling"));
		port.addEventListener("test", e => order.push("capturing:" + e.eventPhase), { capture: true });
		port.dispatchEvent(new Event("test", { bubbles: true }));
		console.log(order.join(","));
		// A stop flag set before dispatch keeps every listener from
		// running; the dispatch clears it, so a second dispatch of
		// the same event runs them.
		var ev = new Event("test", { bubbles: true });
		ev.stopPropagation();
		order = [];
		port.dispatchEvent(ev);
		console.log("stopped:", order.length);
		port.dispatchEvent(ev);
		console.log("second:", order.join(","));
		// stopPropagation in the capture listener cancels the bubble
		// listener on the same target.
		var port2 = new MessageChannel().port1;
		var ran = [];
		port2.addEventListener("test", e => { ran.push("cap"); e.stopPropagation(); }, { capture: true });
		port2.addEventListener("test", () => ran.push("bub"));
		port2.dispatchEvent(new Event("test"));
		console.log(ran.join(","));
	`)
	checkET(t, got,
		"log: function",
		"log: capturing:2,bubbling",
		"log: stopped: 0",
		"log: second: capturing:2,bubbling",
		"log: cap",
	)
}

func TestOffscreenCanvasDispatchEvent(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		var oc = new OffscreenCanvas(1, 1);
		console.log(typeof oc.addEventListener, typeof oc.dispatchEvent);
		var order = [];
		oc.addEventListener("test", () => order.push("bubbling"));
		oc.addEventListener("test", () => order.push("capturing"), { capture: true });
		var ev = new Event("test", { bubbles: true });
		ev.cancelBubble = true;
		oc.dispatchEvent(ev);
		console.log("stopped:", order.length);
		oc.dispatchEvent(ev);
		console.log("second:", order.join(","));
	`)
	checkET(t, got,
		"log: function function",
		"log: stopped: 0",
		"log: second: capturing,bubbling",
	)
}

func TestAbortSignalDispatchEvent(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		var signal = new AbortController().signal;
		console.log(typeof signal.dispatchEvent);
		var seen = null;
		signal.addEventListener("test", () => { seen = window.event; });
		var ev = new Event("test");
		signal.dispatchEvent(ev);
		console.log(seen === ev, window.event === undefined);
		// The abort delivery still reaches addEventListener listeners
		// of any registration shape, and onabort.
		var c = new AbortController();
		var got2 = [];
		c.signal.addEventListener("abort", () => got2.push("listener"));
		c.signal.onabort = () => got2.push("onabort");
		c.abort();
		console.log(got2.join(","));
	`)
	checkET(t, got,
		"log: function",
		"log: true true",
		"log: onabort,listener",
	)
}

func TestFileReaderDispatchEvent(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		var fr = new FileReader();
		console.log(typeof fr.dispatchEvent);
		var seen = null;
		fr.addEventListener("test", () => { seen = window.event; });
		var ev = new Event("test");
		fr.dispatchEvent(ev);
		console.log(seen === ev, window.event === undefined);
	`)
	checkET(t, got,
		"log: function",
		"log: true true",
	)
}

func TestPerformanceEventTarget(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		console.log(typeof performance.addEventListener, typeof performance.dispatchEvent);
		var seen = null;
		performance.addEventListener("test", () => { seen = window.event; });
		var ev = new Event("test");
		performance.dispatchEvent(ev);
		console.log(seen === ev, window.event === undefined);
		// A wheel listener on Performance is not passive by default:
		// preventDefault cancels the event and dispatchEvent
		// returns false.
		performance.addEventListener("wheel", e => e.preventDefault());
		var wev = new Event("wheel", { cancelable: true });
		var ret = performance.dispatchEvent(wev);
		console.log(wev.defaultPrevented, ret);
	`)
	checkET(t, got,
		"log: function function",
		"log: true true",
		"log: true false",
	)
}

// The legacy init*Event methods live on the interface prototypes,
// so constructor-created events answer them; while the event is
// being dispatched every init method is a no-op (Issue #881,
// classification I).
func TestInitEventWhileDispatching(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		console.log(typeof new Event("x").initEvent, typeof new MouseEvent("x").initMouseEvent,
			typeof new KeyboardEvent("x").initKeyboardEvent, typeof new CustomEvent("x").initCustomEvent,
			typeof new UIEvent("x").initUIEvent);
		// Outside dispatch the prototype methods initialize.
		var e = new MouseEvent("type");
		e.initMouseEvent("type2", true, true, null, 0, 1, 2, 3, 4, true, false, false, false, 1, null);
		console.log(e.type, e.bubbles, e.screenX, e.clientX, e.ctrlKey, e.button);
		// While dispatching they short-circuit: nothing changes.
		var m = new MouseEvent("type");
		var target = document.createElement("div");
		var seen = [];
		target.addEventListener("type", () => {
			m.initMouseEvent("type2", true, true, null, 0, 9, 9, 9, 9, true, true, true, true, 1, null);
			seen.push(m.type, m.bubbles, m.screenX, m.ctrlKey, m.button);
		});
		console.log(target.dispatchEvent(m), seen.join(","));
		var k = new KeyboardEvent("type", { key: "A" });
		var seen2 = [];
		target.addEventListener("type", () => {
			k.initKeyboardEvent("type2", true, true, null, "b", 1, "", true, "");
			seen2.push(k.key, k.location, k.type);
		});
		target.dispatchEvent(k);
		console.log(seen2.join(","));
	`)
	checkET(t, got,
		"log: function function function function function",
		"log: type2 true 1 3 true 1",
		"log: true type,false,0,false,0",
		"log: A,0,type",
	)
}

// createEvent works on a detached document too: the factory is
// the session's shared one, not the Document.prototype dispatcher
// (recording the dispatcher as the document's own factory made it
// call itself without bound).
func TestDetachedDocumentCreateEvent(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		var nd = new Document();
		var evt = nd.createEvent("Event");
		evt.initEvent("click", true, true);
		console.log(evt.type, evt.bubbles, evt.cancelable);
		var clone = document.cloneNode(true);
		var evt2 = clone.createEvent("MouseEvent");
		evt2.initMouseEvent("click", true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, null);
		console.log(evt2.type, evt2.bubbles);
	`)
	checkET(t, got,
		"log: click true true",
		"log: click true",
	)
}

// The Event-dispatch-bubbles WPT chains run inside documents that
// are not the session's main document (a clone, a new Document, a
// createHTMLDocument result): the document itself is an event
// target, its queries find the appended tree, and the propagation
// path ends at the document (no window for a detached document).
func TestDetachedDocumentDispatchChain(t *testing.T) {
	html := `<table id="table" border="1"><tbody id="table-body"><tr id="table-row"><td id="table-cell">Shady Grove</td><td>Aeolian</td></tr><tr id="parent"><td id="target">Over the river, Charlie</td><td>Dorian</td></tr></tbody></table>`
	got := runET(t, html, `
		function chain(doc, label) {
			var target = doc.getElementById("target");
			var targets = [doc, doc.documentElement, doc.getElementsByTagName("body")[0],
				doc.getElementById("table"), doc.getElementById("table-body"), doc.getElementById("parent"), target];
			var names = [], phases = [];
			var fn = e => { names.push(targets.indexOf(e.currentTarget)); phases.push(e.eventPhase); };
			for (var i = 0; i < targets.length; i++) {
				targets[i].addEventListener("click", fn, true);
				targets[i].addEventListener("click", fn, false);
			}
			var evt = document.createEvent("Event");
			evt.initEvent("click", true, true);
			target.dispatchEvent(evt);
			console.log(label, names.join(","));
			console.log(label, phases.join(","));
		}
		chain(document.cloneNode(true), "clone");
		var nd = new Document();
		nd.appendChild(document.documentElement.cloneNode(true));
		chain(nd, "newdoc");
		var hd = document.implementation.createHTMLDocument();
		hd.body.appendChild(document.getElementById("table").cloneNode(true));
		chain(hd, "htmldoc");
	`)
	wantNames := "0,1,2,3,4,5,6,6,5,4,3,2,1,0"
	wantPhases := "1,1,1,1,1,1,2,2,3,3,3,3,3,3"
	checkET(t, got,
		"log: clone "+wantNames,
		"log: clone "+wantPhases,
		"log: newdoc "+wantNames,
		"log: newdoc "+wantPhases,
		"log: htmldoc "+wantNames,
		"log: htmldoc "+wantPhases,
	)
}
