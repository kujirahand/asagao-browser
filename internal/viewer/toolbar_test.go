//go:build browser

package viewer

import (
	"image"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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
		{"python チュートリアル", "https://lite.duckduckgo.com/lite/?q=" + url.QueryEscape("python チュートリアル"), true},
		{"python tutorial", "https://lite.duckduckgo.com/lite/?q=python+tutorial", true},
		{"プログラミング", "https://lite.duckduckgo.com/lite/?q=" + url.QueryEscape("プログラミング"), true},
		{"python", "https://lite.duckduckgo.com/lite/?q=python", true},
		{"猫", "https://lite.duckduckgo.com/lite/?q=" + url.QueryEscape("猫"), true},
		{"example.com/a b", "https://example.com/a b", true},
		{"private/my notes.html", "private/my notes.html", true}, // a relative path is never searched
		{"localhost", "localhost", true},
		{"localhost:8080", "localhost:8080", true},
		{"[::1]:8080", "[::1]:8080", true},
		{"dir/file", "dir/file", true},
		{"example.com/日本", "https://example.com/日本", true},
		{"asagao:start", "asagao:start", true},
		{"about:blank", "about:blank", true},
	}
	for _, c := range cases {
		got, ok := normalizeLocation(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("normalizeLocation(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestNormalizeLocationExistingPathIsNotSearch(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// Names that would otherwise be searched: a bare word and a name
	// with a space.
	for _, name := range []string{"notes", "my notes"} {
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		got, ok := normalizeLocation(name)
		if got != name || !ok {
			t.Errorf("normalizeLocation(%q) = %q, %v; want the path as-is", name, got, ok)
		}
	}
	// An existing dot-less directory name is a path, not a search.
	if err := os.Mkdir("projects", 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := normalizeLocation("projects"); got != "projects" || !ok {
		t.Errorf("normalizeLocation(%q) = %q, %v; want the path as-is", "projects", got, ok)
	}
	// A local file named like a host does not shadow the host.
	if err := os.WriteFile("example.com", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := normalizeLocation("example.com"); got != "https://example.com" || !ok {
		t.Errorf("normalizeLocation(%q) = %q, %v; want %q", "example.com", got, ok, "https://example.com")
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

func TestToolbarSubmenus(t *testing.T) {
	tb := newToolbar()
	sh := text.NewShaper()
	var router input.Router

	render := func() (toolbarIntent, bool) {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(800, 600)),
			Source:      router.Source(),
		}
		it, ok := tb.poll(gtx)
		textM, selectM := editorMaterials(gtx.Ops)
		// The toolbar sits under the tab bar, as in the frame loop.
		off := op.Offset(image.Pt(0, tabBarHeight)).Push(gtx.Ops)
		tb.layout(gtx, sh, textM, selectM, true, false, false)
		off.Pop()
		tb.layoutMenu(gtx, sh)
		router.Frame(gtx.Ops)
		return it, ok
	}

	click := func(x, y float32) (toolbarIntent, bool) {
		router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)},
		)
		return render()
	}

	// Layout coordinates with PxPerDp=1, tab bar 32, toolbar 44, rowH=36,
	// sepH=9; the menu panel starts at y=76 and its first rows are
	// New Tab [77, 113), Close Tab [113, 149) and a separator [149, 158).
	// Every row below is 113 lower than these offsets:
	//   Bookmarks: y in [45, 81)   center=63
	//   sep:       y in [81, 90)
	//   History:   y in [90, 126)  center=108
	//   sep:       y in [126, 135)
	//   Text Size: y in [135, 171) center=153
	//   Settings:  y in [171, 207) center=189
	//   sep:       y in [207, 216)
	//   Save:      y in [216, 252) center=234
	//   sep:       y in [252, 261)
	//   Debug:     y in [261, 297) center=279
	// Main panel Min.X = 800 - 180 - 6 = 614; submenu sits at [435, 615].

	// Initial layout registers the toolbar buttons.
	render()

	// 1. Debug > View Page Source
	if _, ok := click(774, 54); ok {
		t.Fatalf("opening menu should not emit an intent")
	}
	if !tb.open {
		t.Fatalf("menu should be open after clicking hamburger button")
	}
	if _, ok := click(700, 392); ok {
		t.Fatalf("clicking Debug parent should not emit an intent")
	}
	if !tb.open || tb.openSub == nil || tb.openSub.label != uiText.Debug {
		t.Fatalf("expected Debug submenu to be open; open=%v openSub=%v", tb.open, tb.openSub)
	}
	it, ok := click(520, 392)
	if !ok || it.kind != intentViewSource {
		t.Fatalf("Debug submenu click = (%+v, %v), want intentViewSource", it, ok)
	}
	if tb.open || tb.openSub != nil {
		t.Fatalf("menu should close after selecting submenu item; open=%v openSub=%v", tb.open, tb.openSub)
	}

	// 2. History > Show History
	click(774, 54)
	if _, ok := click(700, 221); ok {
		t.Fatalf("clicking History parent should not emit an intent")
	}
	if !tb.open || tb.openSub == nil || tb.openSub.label != uiText.History {
		t.Fatalf("expected History submenu to be open; open=%v openSub=%v", tb.open, tb.openSub)
	}
	it, ok = click(520, 221)
	if !ok || it.kind != intentHistory {
		t.Fatalf("History > Show History click = (%+v, %v), want intentHistory", it, ok)
	}

	// 3. Text Size, and Settings (above Save)
	click(774, 54)
	it, ok = click(700, 266)
	if !ok || it.kind != intentTextSize {
		t.Fatalf("Text Size click = (%+v, %v), want intentTextSize", it, ok)
	}
	click(774, 54)
	it, ok = click(700, 302)
	if !ok || it.kind != intentSettings {
		t.Fatalf("Settings click = (%+v, %v), want intentSettings", it, ok)
	}

	// 4. Save > Save as Text (below separator inside Save submenu)
	// Save submenu top = 215 (+113):
	//   PDF:  [216, 252)
	//   PNG:  [252, 288)
	//   sep:  [288, 297)
	//   Text: [297, 333) center=315
	click(774, 54)
	if _, ok := click(700, 347); ok {
		t.Fatalf("clicking Save parent should not emit an intent")
	}
	if !tb.open || tb.openSub == nil || tb.openSub.label != uiText.Save {
		t.Fatalf("expected Save submenu to be open; open=%v openSub=%v", tb.open, tb.openSub)
	}
	it, ok = click(520, 428)
	if !ok || it.kind != intentSaveText {
		t.Fatalf("Save > Save as Text click = (%+v, %v), want intentSaveText", it, ok)
	}
}

func TestPollKeysDoesNotBlockToolbar(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	if err := os.WriteFile(page, []byte("<!doctype html><html><body><p>hello</p></body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(page, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	if lp.cleanup != nil {
		t.Cleanup(lp.cleanup)
	}

	st := &browserState{
		toolbar: newToolbar(),
		page:    lp,
	}
	sh := text.NewShaper()
	var router input.Router

	render := func() (toolbarIntent, bool) {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(800, 600)),
			Source:      router.Source(),
		}
		it, ok := st.toolbar.poll(gtx)
		textM, selectM := editorMaterials(gtx.Ops)
		st.toolbar.layout(gtx, sh, textM, selectM, true, false, false)
		st.pollKeys(gtx, 800, 600)
		st.toolbar.layoutMenu(gtx, sh)
		router.Frame(gtx.Ops)
		return it, ok
	}

	click := func(x, y float32) (toolbarIntent, bool) {
		router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)},
		)
		return render()
	}

	// Initial frame registers both the toolbar and pollKeys.
	render()

	// Back button at x=26, y=22 must still receive clicks.
	if it, ok := click(26, 22); !ok || it.kind != intentBack {
		t.Fatalf("back button click = (%+v, %v), want intentBack", it, ok)
	}
	// Settle one frame (as the real frame loop does) so all toolbar targets re-register filters.
	render()

	// URL field at x=110, y=22 must still focus and accept input.
	click(110, 22)
	render()
	router.Queue(
		key.EditEvent{Range: key.Range{Start: -1, End: -1}, Text: "example.com"},
		key.Event{Name: key.NameReturn, State: key.Press},
	)
	if it, ok := render(); !ok || it.kind != intentGo || it.loc != "https://example.com" {
		t.Fatalf("URL editor submit = (%+v, %v), want intentGo https://example.com", it, ok)
	}
	render()

	// Menu button at x=774, y=22 must still open the popup menu.
	click(774, 22)
	if !st.toolbar.open {
		t.Fatalf("menu should open when clicking hamburger button after pollKeys")
	}
}
