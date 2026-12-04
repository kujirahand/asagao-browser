//go:build browser

package viewer

import (
	"image"
	"io"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

func TestPageClipboardReadRequiresBrowserClick(t *testing.T) {
	var router input.Router
	var ops op.Ops
	size := image.Pt(600, 400)
	c := pageClipboard{queue: make(chan scripting.ClipboardRequest, 1)}
	now := time.Now()
	sh := text.NewShaper()
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Now: now,
			Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)}
		c.poll(gtx, false)
		c.layout(gtx, size, sh, "https://example.test")
		router.Frame(&ops)
	}
	click := func(x float32) {
		pos := f32.Pt(x, 18)
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos})
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
		frame()
	}
	var got string
	var gotErr error
	complete := func(s string, err error) { got, gotErr = s, err }
	c.queue <- scripting.ClipboardRequest{Read: true, Complete: complete}
	frame()
	frame()
	if router.ClipboardRequested() {
		t.Fatal("page requested the OS clipboard before approval")
	}
	click(475) // Deny (x=444..521).
	if router.ClipboardRequested() || gotErr == nil {
		t.Fatal("deny must reject without accessing the clipboard")
	}
	c.queue <- scripting.ClipboardRequest{Read: true, Complete: complete}
	frame()
	frame()
	click(565) // Allow (x=522..599).
	if !router.ClipboardRequested() {
		t.Fatal("browser approval did not issue the Gio read command")
	}
	router.Queue(transfer.DataEvent{Type: clipboardMIME, Open: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader("貼り付け"))
	}})
	frame()
	if got != "貼り付け" || gotErr != nil || c.read != nil {
		t.Fatalf("unexpected clipboard response %q / %v, pending = %v", got, gotErr, c.read != nil)
	}

	// A read approved by the old page may still have an OS response in
	// flight after navigation. A later page must not inherit that response.
	c.queue <- scripting.ClipboardRequest{Read: true, Complete: complete}
	frame()
	frame()
	click(565)
	if !router.ClipboardRequested() {
		t.Fatal("second read did not reach the OS adapter")
	}
	c.resetPage()
	c.queue = make(chan scripting.ClipboardRequest, 1)
	rejected := false
	c.queue <- scripting.ClipboardRequest{Read: true, Complete: func(_ string, err error) {
		rejected = err != nil
	}}
	frame()
	if !rejected || router.ClipboardRequested() {
		t.Fatal("a second page tried to read before the old OS response drained")
	}
	router.Queue(transfer.DataEvent{Type: clipboardMIME, Open: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader("stale"))
	}})
	frame()
	if c.inFlight != nil || got == "stale" || gotErr == nil {
		t.Fatal("old OS response was not discarded")
	}

}

func TestPageClipboardWriteAndCancel(t *testing.T) {
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: router.Source(), Now: time.Now()}
	c := pageClipboard{queue: make(chan scripting.ClipboardRequest, 1)}
	completed := 0
	c.queue <- scripting.ClipboardRequest{Text: "copy 日本語", Complete: func(_ string, err error) {
		if err != nil {
			t.Error(err)
		}
		completed++
	}}
	c.poll(gtx, false)
	router.Frame(&ops)
	mime, b, ok := router.WriteClipboard()
	if !ok || mime != clipboardMIME || string(b) != "copy 日本語" || completed != 1 {
		t.Fatalf("clipboard write = %q %q %v, completions=%d", mime, b, ok, completed)
	}
	c.queue <- scripting.ClipboardRequest{Read: true, Complete: func(_ string, err error) {
		if err == nil {
			t.Error("navigation did not cancel pending read")
		}
		completed++
	}}
	c.poll(gtx, false)
	c.poll(gtx, true)
	if completed != 2 || c.read != nil || router.ClipboardRequested() {
		t.Fatal("stale read survived navigation")
	}
}
