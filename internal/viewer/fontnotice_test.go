//go:build browser

package viewer

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
)

func TestFontNoticeText(t *testing.T) {
	for _, ui := range []uiStrings{uiStringsJA, uiStringsEN} {
		if got := fontNoticeText(fontNoticeNone, ui); got != "" {
			t.Fatalf("none = %q", got)
		}
		if got := fontNoticeText(fontNoticeDownloading, ui); got == "" || got != ui.FontDownloading {
			t.Fatalf("downloading = %q", got)
		}
		if got := fontNoticeText(fontNoticeDownloaded, ui); got == "" || got != ui.FontDownloaded {
			t.Fatalf("downloaded = %q", got)
		}
		if got := fontNoticeText(fontNoticeFailed, ui); got == "" || got != ui.FontDownloadFailed {
			t.Fatalf("failed = %q", got)
		}
	}
}

func TestFontNoticeState(t *testing.T) {
	defer setFontNotice(fontNoticeCurrent())
	for _, s := range []fontNoticeState{fontNoticeDownloading, fontNoticeDownloaded, fontNoticeFailed, fontNoticeNone} {
		setFontNotice(s)
		if got := fontNoticeCurrent(); got != s {
			t.Fatalf("got %v, want %v", got, s)
		}
	}
}

func TestLayoutFontNotice(t *testing.T) {
	defer setFontNotice(fontNoticeCurrent())
	size := image.Pt(400, 300)
	newGtx := func(ops *op.Ops) layout.Context {
		return layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)}
	}
	sh := text.NewShaper()

	setFontNotice(fontNoticeNone)
	var none op.Ops
	if h := fontNoticeBarHeight(newGtx(&none)); h != 0 {
		t.Fatalf("state none bar height = %d, want 0", h)
	}
	if layoutFontNoticeAt(newGtx(&none), sh, size.X, 80, 44) {
		t.Fatal("state none drew the notice bar")
	}

	setFontNotice(fontNoticeDownloading)
	var on op.Ops
	gtx := newGtx(&on)
	h := fontNoticeBarHeight(gtx)
	if h <= 0 {
		t.Fatalf("downloading bar height = %d, want > 0", h)
	}
	if !layoutFontNoticeAt(gtx, sh, size.X, 80, h) {
		t.Fatal("downloading state did not draw the notice bar")
	}
	if layoutFontNoticeAt(newGtx(&on), sh, size.X, 80, 0) {
		t.Fatal("zero-height strip drew the notice bar")
	}
}
