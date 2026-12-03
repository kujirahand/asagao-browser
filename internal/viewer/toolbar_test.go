//go:build browser

package viewer

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
)

func TestNormalizeLocation(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"https://example.com/a", "https://example.com/a", true},
		{"http://127.0.0.1:8944/", "http://127.0.0.1:8944/", true},
		{"/tmp/page.html", "/tmp/page.html", true},
		{"./rel.html", "./rel.html", true},
		{"../up.html", "../up.html", true},
		{"example.com", "https://example.com", true},
		{"example.com/path?q=1", "https://example.com/path?q=1", true},
		{"page.html", "page.html", true}, // no dot-less host: taken as a path
		{"  example.com  ", "https://example.com", true},
	}
	for _, c := range cases {
		got, ok := normalizeLocation(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("normalizeLocation(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestLoadingSpinAngle(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		start time.Time
		now   time.Time
		want  float32
	}{
		{"zero start", time.Time{}, t0, 0},
		{"before start", t0, t0.Add(-100 * time.Millisecond), 0},
		{"at start", t0, t0, 0},
		{"quarter turn", t0, t0.Add(loadingSpinPeriod / 4), float32(math.Pi / 2)},
		{"half turn", t0, t0.Add(loadingSpinPeriod / 2), float32(math.Pi)},
		{"full turn wraps", t0, t0.Add(loadingSpinPeriod), 0},
		{"one and a quarter", t0, t0.Add(loadingSpinPeriod + loadingSpinPeriod/4), float32(math.Pi / 2)},
	}
	for _, c := range cases {
		got := loadingSpinAngle(c.start, c.now)
		if math.Abs(float64(got-c.want)) > 1e-5 {
			t.Errorf("%s: loadingSpinAngle = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestToolbarLoadingState(t *testing.T) {
	tb := newToolbar()
	sh := text.NewShaper()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	frame := func(now time.Time, loading bool) {
		var ops op.Ops
		var router input.Router
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(800, 600)),
			Source:      router.Source(),
		}
		textM, selectM := editorMaterials(gtx.Ops)
		tb.layout(gtx, sh, textM, selectM, true, false, loading)
	}

	frame(t0, false)
	if !tb.loadStart.IsZero() {
		t.Fatalf("loadStart while idle = %v, want zero", tb.loadStart)
	}

	t1 := t0.Add(time.Second)
	frame(t1, true)
	if !tb.loadStart.Equal(t1) {
		t.Fatalf("loadStart on first loading frame = %v, want %v", tb.loadStart, t1)
	}

	// Subsequent loading frames keep the original start timestamp so rotation advances.
	t2 := t1.Add(250 * time.Millisecond)
	frame(t2, true)
	if !tb.loadStart.Equal(t1) {
		t.Fatalf("loadStart on second loading frame = %v, want %v", tb.loadStart, t1)
	}

	// Leaving loading state resets loadStart for the next navigation.
	frame(t2.Add(time.Second), false)
	if !tb.loadStart.IsZero() {
		t.Fatalf("loadStart after loading finished = %v, want zero", tb.loadStart)
	}
}
