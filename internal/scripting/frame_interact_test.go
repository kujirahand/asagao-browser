//go:build asagao_js

package scripting

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// A remote frame's controls are driven through the TOP session:
// value edits and clicks route to the frame's own session, whose
// scripts see them (Issue #819).
func TestRemoteFrameInputAndClickRouting(t *testing.T) {
	dir := t.TempDir()
	frameHTML := `<html><body>
<textarea id="in"></textarea>
<button id="go">go</button>
<p id="out">empty</p>
<script>
document.getElementById('go').addEventListener('click', function () {
  document.getElementById('out').textContent = 'got:' + document.getElementById('in').value;
});
</script>
</body></html>`
	if err := os.WriteFile(filepath.Join(dir, "frame-w.html"), []byte(frameHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><iframe src="frame-w.html" data-asagao-src="http://example.test/widget"></iframe></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL, _ := url.Parse("http://example.test/page")
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	session.SetBaseDir(dir)
	session.Run(Collect(doc, func(src string) (string, bool) { return "", false }))
	session.Sync(func() {})

	iframe := findFrameTag(doc.Body, "iframe")
	if iframe == nil {
		t.Fatal("no iframe in parent doc")
	}
	sub := session.FrameSession(iframe)
	if sub == nil {
		t.Fatal("frame has no live session")
	}
	subDoc := sub.Document()
	if subDoc == nil {
		t.Fatal("sub-session has no document")
	}
	textarea := findByID(subDoc.Body, "in")
	button := findByID(subDoc.Body, "go")
	out := findByID(subDoc.Body, "out")
	if textarea == nil || button == nil || out == nil {
		t.Fatalf("frame elements missing: %v %v %v", textarea, button, out)
	}
	if !session.InFrame(textarea) {
		t.Error("InFrame(textarea) = false, want true")
	}
	if session.InFrame(doc.Body) {
		t.Error("InFrame(parent body) = true, want false")
	}

	// Edit through the top session, click through the top session.
	session.SetControlValue(textarea, "hello-frame", true, false)
	if ran, _ := session.DispatchClick(button); !ran {
		t.Error("click on frame button ran no listener")
	}
	got := ""
	sub.Sync(func() { got = nodeText(out) })
	if got != "got:hello-frame" {
		t.Errorf("frame output = %q, want %q (logs: %s)", got, "got:hello-frame", logs.String())
	}

	// Focus routes too, and the deepest focus is reported.
	if !session.FocusElement(textarea) {
		t.Error("FocusElement(frame textarea) did not move focus")
	}
	if f := session.FocusedElement(); f != textarea {
		t.Errorf("FocusedElement = %v, want the frame textarea", f)
	}
}

// Dispatching into a frame from inside the top session's Sync (the
// viewer's layout path) works through the park instead of
// deadlocking (Issue #819).
func TestRemoteFrameDispatchInsideSync(t *testing.T) {
	dir := t.TempDir()
	frameHTML := `<html><body>
<button id="go">go</button>
<p id="out">empty</p>
<script>
document.getElementById('go').addEventListener('click', function () {
  document.getElementById('out').textContent = 'clicked';
});
</script>
</body></html>`
	if err := os.WriteFile(filepath.Join(dir, "frame-w.html"), []byte(frameHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><iframe src="frame-w.html" data-asagao-src="http://example.test/widget"></iframe></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL, _ := url.Parse("http://example.test/page")
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	session.SetBaseDir(dir)
	session.Run(Collect(doc, func(src string) (string, bool) { return "", false }))
	session.Sync(func() {})

	iframe := findFrameTag(doc.Body, "iframe")
	sub := session.FrameSession(iframe)
	if sub == nil {
		t.Fatal("frame has no live session")
	}
	button := findByID(sub.Document().Body, "go")
	out := findByID(sub.Document().Body, "out")
	session.Sync(func() {
		if ran, _ := session.DispatchClick(button); !ran {
			t.Error("click inside Sync ran no listener")
		}
	})
	got := ""
	sub.Sync(func() { got = nodeText(out) })
	if got != "clicked" {
		t.Errorf("frame output = %q, want clicked", got)
	}
}

func findFrameTag(n *dom.Node, tag string) *dom.Node {
	if n == nil {
		return nil
	}
	if !n.IsText() && n.Tag == tag {
		return n
	}
	for _, c := range n.Children {
		if f := findFrameTag(c, tag); f != nil {
			return f
		}
	}
	return nil
}

// nodeText concatenates the text children of n.
func nodeText(n *dom.Node) string {
	var sb strings.Builder
	var walk func(*dom.Node)
	walk = func(x *dom.Node) {
		if x.IsText() {
			sb.WriteString(x.Text)
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

// Publishing a frame's snapshot must not rewrite the live tree:
// the textarea's child text and the input's value attribute are the
// frame scripts' own state (Issue #819).
func TestPublishFrameDoesNotMutateLiveTree(t *testing.T) {
	dir := t.TempDir()
	frameHTML := `<html><body>
<textarea id="in">default-text</textarea>
<input id="fld" value="default-value">
<script>
document.getElementById('in').value = 'script-set';
document.getElementById('fld').value = 'script-value';
</script>
</body></html>`
	if err := os.WriteFile(filepath.Join(dir, "frame-p.html"), []byte(frameHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><iframe src="frame-p.html" data-asagao-src="http://example.test/w"></iframe></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL, _ := url.Parse("http://example.test/page")
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	session.SetBaseDir(dir)
	session.Run(Collect(doc, func(src string) (string, bool) { return "", false }))
	session.Sync(func() {})

	iframe := findFrameTag(doc.Body, "iframe")
	sub := session.FrameSession(iframe)
	if sub == nil {
		t.Fatal("frame has no live session")
	}
	ta := findByID(sub.Document().Body, "in")
	fld := findByID(sub.Document().Body, "fld")
	readLive := func() (string, string) {
		var taText, fldAttr string
		sub.Sync(func() {
			taText = nodeText(ta)
			fldAttr = fld.Attr["value"]
		})
		return taText, fldAttr
	}
	before, beforeAttr := readLive()
	session.RepublishFrames()
	after, afterAttr := readLive()
	if before != "default-text" || after != "default-text" {
		t.Errorf("live textarea text = %q -> %q, want default-text throughout", before, after)
	}
	if beforeAttr != "default-value" || afterAttr != "default-value" {
		t.Errorf("live input value attr = %q -> %q, want default-value throughout", beforeAttr, afterAttr)
	}
	// The published snapshot itself carries the script-set values.
	snap := iframe.Attr["srcdoc"]
	if !strings.Contains(snap, "script-set") || !strings.Contains(snap, "script-value") {
		t.Errorf("snapshot missing script-set values: %.200q", snap)
	}
}

// A frame session inherits the host's OnJobDone callback: a timer
// in the frame wakes the host like a top-document job (Issue #819).
func TestFrameSessionInheritsOnJobDone(t *testing.T) {
	dir := t.TempDir()
	frameHTML := `<html><body><p id="out">empty</p>
<script>
setTimeout(function () { document.getElementById('out').textContent = 'fired'; }, 30);
</script>
</body></html>`
	if err := os.WriteFile(filepath.Join(dir, "frame-t.html"), []byte(frameHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><iframe src="frame-t.html" data-asagao-src="http://example.test/w"></iframe></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL, _ := url.Parse("http://example.test/page")
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	var doneCount atomic.Int64
	wake := make(chan struct{}, 16)
	session.SetOnJobDone(func() {
		doneCount.Add(1)
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	session.SetBaseDir(dir)
	session.Run(Collect(doc, func(src string) (string, bool) { return "", false }))

	iframe := findFrameTag(doc.Body, "iframe")
	sub := session.FrameSession(iframe)
	if sub == nil {
		t.Fatal("frame has no live session")
	}
	out := findByID(sub.Document().Body, "out")
	// The baseline is what the initial run alone produced; the
	// frame's timer job must add to it through the inherited
	// callback.
	base := doneCount.Load()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var txt string
		sub.Sync(func() { txt = nodeText(out) })
		if txt == "fired" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("frame timer never ran")
		}
		select {
		case <-wake:
		case <-time.After(20 * time.Millisecond):
		}
	}
	if doneCount.Load() <= base {
		t.Errorf("OnJobDone count = %d, baseline %d: the frame's timer job did not fire the inherited callback", doneCount.Load(), base)
	}
}

// Focus moving between two frames leaves no stale focus behind:
// FocusedElement always reports the element focused last
// (Issue #819).
func TestFocusAcrossTwoFrames(t *testing.T) {
	dir := t.TempDir()
	frameHTML := `<html><body><textarea id="ta"></textarea></body></html>`
	for _, name := range []string{"frame-a.html", "frame-b.html"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(frameHTML), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body>` +
			`<iframe id="fa" src="frame-a.html" data-asagao-src="http://example.test/a"></iframe>` +
			`<iframe id="fb" src="frame-b.html" data-asagao-src="http://example.test/b"></iframe>` +
			`</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL, _ := url.Parse("http://example.test/page")
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	session.SetBaseDir(dir)
	session.Run(Collect(doc, func(src string) (string, bool) { return "", false }))
	session.Sync(func() {})

	taOf := func(id string) *dom.Node {
		ifr := findByID(doc.Body, id)
		sub := session.FrameSession(ifr)
		if sub == nil {
			t.Fatalf("frame %s has no live session", id)
		}
		return findByID(sub.Document().Body, "ta")
	}
	taA, taB := taOf("fa"), taOf("fb")
	if !session.FocusElement(taA) {
		t.Fatal("focus into frame A did not move")
	}
	if got := session.FocusedElement(); got != taA {
		t.Fatalf("focused = %p, want frame A's textarea", got)
	}
	if !session.FocusElement(taB) {
		t.Fatal("focus into frame B did not move")
	}
	if got := session.FocusedElement(); got != taB {
		t.Errorf("focused = %p after moving to B, want frame B's textarea (stale A focus?)", got)
	}
}
