//go:build browser

package viewer

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// fakeWindow delivers a frame event per Event call, like a window that is
// invalidated all the time. onFrame runs on the UI goroutine after each
// frame shown.
type fakeWindow struct {
	router  input.Router
	shown   int
	onFrame func()
	destroy bool // deliver DestroyEvent next
}

func (w *fakeWindow) Invalidate() {}

func (w *fakeWindow) Event() event.Event {
	time.Sleep(time.Millisecond)
	if w.destroy {
		return app.DestroyEvent{}
	}
	return app.FrameEvent{
		Now:    time.Now(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Size:   image.Pt(400, 300),
		Source: w.router.Source(),
		Frame: func(ops *op.Ops) {
			w.router.Frame(ops)
			w.shown++
			if w.onFrame != nil {
				w.onFrame()
			}
		},
	}
}

// startHost opens a page inside a frame being built, the situation every
// wait of the frame loop is in.
func startHost(t *testing.T, html string) (*browserState, *frameHost, *fakeWindow) {
	t.Helper()
	if !scripting.New().Enabled() {
		t.Skip("needs JavaScript")
	}
	p := filepath.Join(t.TempDir(), "p.html")
	if err := os.WriteFile(p, []byte("<!doctype html><title>T</title>"+html), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(p, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	w := &fakeWindow{}
	h := &frameHost{w: w, shaper: text.NewShaper()}
	uiHost = h
	st := newTabState(newToolbar())
	t.Cleanup(func() {
		st.closeNow()
		uiHost = nil
	})
	st.apply(lp)
	h.next()
	h.begin()
	return st, h, w
}

// within fails instead of hanging when f deadlocks. f runs on the test
// goroutine, which is the UI goroutine the session knows.
func within(t *testing.T, f func()) {
	t.Helper()
	timer := time.AfterFunc(20*time.Second, func() { panic(t.Name() + ": the UI goroutine is stuck") })
	defer timer.Stop()
	f()
}

func nodeByID(t *testing.T, st *browserState, id string) *dom.Node {
	t.Helper()
	var found *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == id {
			found = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	st.page.parsed.Session.Sync(func() { walk(st.page.parsed.Doc.Body) })
	if found == nil {
		t.Fatalf("no element %q", id)
	}
	return found
}

// answer returns an onFrame that answers each dialog shown and counts them.
func answer(st *browserState, n *int, ok bool) func() {
	return func() {
		if d := st.currentDialog(); d != nil {
			*n++
			st.answerDialog(d, "", ok)
		}
	}
}

// A click handler that opens dialogs gets its answers while the UI
// goroutine waits for the dispatch (Issue #1004).
func TestDialogDuringClickDispatch(t *testing.T) {
	within(t, func() {
		st, h, w := startHost(t, `<button id=b onclick="alert('a'); if (confirm('b')) event.preventDefault()">b</button>`)
		b := nodeByID(t, st, "b")
		dialogs := 0
		w.onFrame = answer(st, &dialogs, true)
		ran, prevented := st.page.parsed.Session.DispatchClick(b)
		if !ran || !prevented {
			t.Errorf("ran, prevented = %v, %v; want true, true", ran, prevented)
		}
		if dialogs != 2 {
			t.Errorf("dialogs = %d, want 2", dialogs)
		}
		// The interrupted frame is finished without an event of its own
		// if the dialog used it up; either way the loop goes on.
		h.finish()
		h.next()
		h.begin()
		shown := w.shown
		h.finish()
		if w.shown != shown+1 {
			t.Errorf("the frame after the dialog was not shown")
		}
	})
}

// A script that edits the page and then opens a dialog does not block the
// relayout for good, and the page is laid out with what the script did
// after the answer.
func TestDialogDuringRelayout(t *testing.T) {
	within(t, func() {
		st, h, w := startHost(t, `<p id=p>x</p>`)
		dialogs := 0
		w.onFrame = answer(st, &dialogs, true)
		sess := st.page.parsed.Session
		go sess.Eval(`document.body.appendChild(document.createElement('hr')); alert('x');
			var a = document.createElement('a'); a.href = 'y'; a.textContent = 'new'; document.body.appendChild(a)`, "test")
		for st.currentDialog() == nil {
			time.Sleep(time.Millisecond)
		}
		// The frame loop leaves the layout until the job ends ...
		st.updatePage(h.context(new(op.Ops)))
		if dialogs != 0 || st.currentDialog() == nil {
			t.Fatal("updatePage waited for the script behind an open dialog")
		}
		// ... and a dialog that opens just after that check is answered.
		st.relayout()
		if dialogs != 1 {
			t.Errorf("dialogs = %d, want 1", dialogs)
		}
		if len(st.page.clicks) != 1 {
			t.Errorf("links laid out = %d, want 1", len(st.page.clicks))
		}
	})
}

// Closing the window while a script keeps opening dialogs ends the wait.
func TestWindowClosedDuringDialog(t *testing.T) {
	within(t, func() {
		st, h, w := startHost(t, `<button id=b onclick="for (let i = 0; i < 50; i++) alert(i)">b</button>`)
		b := nodeByID(t, st, "b")
		w.onFrame = func() { w.destroy = w.destroy || st.currentDialog() != nil }
		st.page.parsed.Session.DispatchClick(b)
		if !h.closed {
			t.Fatal("the window did not close")
		}
		shown := w.shown
		h.finish()
		if w.shown != shown {
			t.Error("a frame was sent to a closed window")
		}
	})
}

// Leaving a page whose script is in a dialog does not show later ones.
func TestLeavePageDuringDialog(t *testing.T) {
	within(t, func() {
		st, _, w := startHost(t, `<p>x</p>`)
		go st.page.parsed.Session.Eval(`for (;;) alert(1)`, "test")
		for st.currentDialog() == nil {
			time.Sleep(time.Millisecond)
		}
		dialogs := 0
		w.onFrame = answer(st, &dialogs, true)
		st.apply(loadLivePage(t, ""))
		if dialogs != 0 {
			t.Errorf("%d dialogs of the old page were shown", dialogs)
		}
	})
}

// The dialogs take Return and Escape while the UI goroutine waits.
func TestDialogKeysDuringWait(t *testing.T) {
	within(t, func() {
		st, _, w := startHost(t, `<p>x</p>`)
		// One key per dialog, a few frames after it came up.
		keys := map[string]key.Name{
			"alert": key.NameReturn, "yes": key.NameReturn, "no": key.NameEscape,
			"text": key.NameReturn, "cancel": key.NameEscape,
		}
		var last *dialogState
		frames := 0
		w.onFrame = func() {
			d := st.currentDialog()
			if d != last {
				last, frames = d, 0
			}
			if frames++; d != nil && frames == 3 {
				w.router.Queue(key.Event{Name: keys[d.req.Message], State: key.Press},
					key.Event{Name: keys[d.req.Message], State: key.Release})
			}
		}
		got, _, err := st.page.parsed.Session.Eval(
			`[alert('alert'), confirm('yes'), confirm('no'), prompt('text', 'def'), prompt('cancel')].map(String).join()`, "test")
		if want := "undefined,true,false,def,null"; err != nil || got != want {
			t.Errorf("answers = %q, %v; want %q", got, err, want)
		}
	})
}
