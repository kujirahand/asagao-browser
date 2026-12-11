//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// modalSession starts a session over a document with one dialog #m and
// returns it with the dialog node and its log.
func modalSession(t *testing.T) (*jswaniSession, *dom.Node, *syncLog) {
	t.Helper()
	doc := parseDoc(t, `<dialog id="m"><p>hi</p></dialog>`)
	logs := &syncLog{}
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(s.close)
	var m *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == "m" {
			m = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(dom.RootOf(doc.Body))
	if m == nil {
		t.Fatal("dialog not found")
	}
	return s, m, logs
}

func runModal(s *jswaniSession, src string) {
	s.run([]Script{{Name: "inline", Source: src}})
	s.sync(func() {})
	waitQuiescent(s)
}

// modalState reads the node's modal flag on the loop goroutine.
func modalState(s *jswaniSession, m *dom.Node) (modal, open bool) {
	s.sync(func() {
		modal = m.DialogModal
		_, open = m.Attr["open"]
	})
	return
}

func TestDialogModalStateOnNode(t *testing.T) {
	s, m, _ := modalSession(t)
	check := func(label string, wantModal, wantOpen bool) {
		t.Helper()
		if modal, open := modalState(s, m); modal != wantModal || open != wantOpen {
			t.Errorf("%s: modal=%v open=%v, want modal=%v open=%v", label, modal, open, wantModal, wantOpen)
		}
	}
	runModal(s, `var d = document.getElementById("m"); d.show();`)
	check("show", false, true)
	runModal(s, `d.close();`)
	check("close after show", false, false)
	runModal(s, `d.showModal();`)
	check("showModal", true, true)
	runModal(s, `d.close();`)
	check("close after showModal", false, false)
	runModal(s, `d.showModal(); d.open = false;`)
	check("open=false", false, false)
}

// The top layer orders modal dialogs by the order showModal() opened
// them: each opening takes a larger DialogModalSeq, and closing clears it.
func TestDialogModalSeqOrdering(t *testing.T) {
	doc := parseDoc(t, `<dialog id="a"></dialog><dialog id="b"></dialog>`)
	logs := &syncLog{}
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(s.close)
	nodes := map[string]*dom.Node{}
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			nodes[id] = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(dom.RootOf(doc.Body))
	seq := func(id string) int64 {
		var v int64
		s.sync(func() { v = nodes[id].DialogModalSeq })
		return v
	}
	runModal(s, `document.getElementById("b").showModal(); document.getElementById("a").showModal();`)
	if seq("b") == 0 || seq("a") <= seq("b") {
		t.Errorf("seq b=%d a=%d, want 0 < b < a (a opened later)", seq("b"), seq("a"))
	}
	runModal(s, `document.getElementById("a").close();`)
	if seq("a") != 0 {
		t.Errorf("seq a=%d after close, want 0", seq("a"))
	}
	if seq("b") == 0 {
		t.Error("seq b cleared by closing a")
	}
}

func TestDialogRequestClose(t *testing.T) {
	s, m, logs := modalSession(t)
	runModal(s, `
		var d = document.getElementById("m");
		var block = true;
		d.addEventListener("cancel", function (e) { console.log("cancel", e.cancelable); if (block) e.preventDefault(); });
		d.addEventListener("close", function () { console.log("closed", d.returnValue); });
		d.requestClose(); // closed dialog: nothing happens
		d.showModal();
		d.requestClose("r1"); // prevented: stays open
		console.log("after-prevented", d.open, JSON.stringify(d.returnValue));
		block = false;
		d.requestClose("r2");
		console.log("after-allowed", d.open, d.returnValue);
	`)
	got := logs.String()
	for _, frag := range []string{
		"log: cancel true",
		`log: after-prevented true ""`,
		"log: closed r2",
		"log: after-allowed false r2",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if n := strings.Count(got, "log: cancel"); n != 2 {
		t.Errorf("cancel fired %d times, want 2 (none for the closed dialog): %s", n, got)
	}
	if modal, open := modalState(s, m); modal || open {
		t.Errorf("modal=%v open=%v after close, want both false", modal, open)
	}
}

func TestSessionRequestCloseDialog(t *testing.T) {
	s, m, logs := modalSession(t)
	runModal(s, `
		var d = document.getElementById("m");
		window.block = true;
		d.addEventListener("cancel", function (e) { console.log("cancel"); if (window.block) e.preventDefault(); });
		d.addEventListener("close", function () { console.log("closed"); });
		d.showModal();
	`)
	if s.requestCloseDialog(m) {
		t.Error("request closed a dialog whose cancel was prevented")
	}
	if modal, open := modalState(s, m); !modal || !open {
		t.Errorf("modal=%v open=%v after prevented cancel, want both true", modal, open)
	}
	runModal(s, `window.block = false;`)
	if !s.requestCloseDialog(m) {
		t.Fatal("request did not close the dialog")
	}
	if modal, open := modalState(s, m); modal || open {
		t.Errorf("modal=%v open=%v after close, want both false", modal, open)
	}
	if s.requestCloseDialog(m) {
		t.Error("request on a closed dialog reported closed")
	}
	got := logs.String()
	if n := strings.Count(got, "log: cancel"); n != 2 {
		t.Errorf("cancel fired %d times, want 2: %s", n, got)
	}
	if n := strings.Count(got, "log: closed"); n != 1 {
		t.Errorf("close fired %d times, want 1: %s", n, got)
	}
}
