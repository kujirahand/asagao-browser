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

func TestSafeTopInsetPx(t *testing.T) {
	cases := []struct {
		dp, scale float32
		h, want   int
	}{
		{0, 2, 1964, 0},
		{32, 2, 1964, 64},
		{37.5, 2, 1964, 75},
		{32, 0, 1964, 0},
		{32, 2, 100, 50},
		{32, 2, 0, 0},
	}
	for _, c := range cases {
		if got := safeTopInsetPx(c.dp, c.scale, c.h); got != c.want {
			t.Errorf("safeTopInsetPx(%v, %v, %d) = %d, want %d", c.dp, c.scale, c.h, got, c.want)
		}
	}
}
