//go:build browser

package viewer

import (
	"testing"

	"gioui.org/app"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
)

func TestKioskEscape(t *testing.T) {
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: router.Source()}
	if kioskEscape(gtx) {
		t.Fatal("closed on startup")
	}
	router.Frame(&ops)
	for _, tc := range []struct {
		event key.Event
		close bool
	}{
		{key.Event{Name: key.NameF5, State: key.Press}, false},
		{key.Event{Name: key.NameEscape, State: key.Release}, false},
		{key.Event{Name: key.NameEscape, State: key.Press}, true},
	} {
		router.Queue(tc.event)
		if got := kioskEscape(gtx); got != tc.close {
			t.Errorf("%v: close = %v, want %v", tc.event, got, tc.close)
		}
		router.Frame(&ops)
	}
}

func TestKioskWindowMode(t *testing.T) {
	if got := kioskWindowMode(); got != app.Fullscreen {
		t.Fatalf("kioskWindowMode() = %v, want app.Fullscreen", got)
	}
	if kioskWindowMode() == app.Maximized {
		t.Fatal("kiosk must not use Maximized")
	}
}
