package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func TestFrameTracks(t *testing.T) {
	tests := []struct {
		attr string
		want []float64
	}{
		{"", []float64{400}},
		{"50%,50%", []float64{200, 200}},
		{"100px,*", []float64{75, 325}},
		{"*,2*", []float64{400.0 / 3, 800.0 / 3}},
		{"25%,*,100px", []float64{100, 225, 75}},
	}
	for _, tt := range tests {
		got := frameTracks(tt.attr, 400)
		if len(got) != len(tt.want) {
			t.Errorf("frameTracks(%q) = %v, want %v", tt.attr, got, tt.want)
			continue
		}
		for i := range got {
			if !near(got[i], tt.want[i]) {
				t.Errorf("frameTracks(%q) = %v, want %v", tt.attr, got, tt.want)
				break
			}
		}
	}
}

func near(a, b float64) bool { return a-b < 1e-6 && b-a < 1e-6 }

func layoutFrameFiles(t *testing.T, files map[string]string, main string) []*Page {
	t.Helper()
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc, err := dom.Parse(strings.NewReader(files[main]))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := css.ResolveSheets(doc, dir, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	texts := make([]string, len(sheets))
	for i, sh := range sheets {
		texts[i] = sh.Text
	}
	pages, err := Layout(doc, css.ComputeStyles(doc, texts), fonts, Options{PageWidth: 400, PageHeight: 300, BaseDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func TestFrameset(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<frameset cols="50%,50%"><frame src="a.html"><frame src="b.html"></frameset>`,
		"a.html":     `<body><p>LEFTFRAME</p></body>`,
		"b.html":     `<body><p>RIGHTFRAME</p></body>`,
	}, "index.html")
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	var left, right *TextItem
	clips, ends := 0, 0
	for _, it := range pages[0].Items {
		switch it := it.(type) {
		case TextItem:
			if strings.Contains(it.Text, "LEFTFRAME") {
				cp := it
				left = &cp
			}
			if strings.Contains(it.Text, "RIGHTFRAME") {
				cp := it
				right = &cp
			}
		case ClipItem:
			if it.End {
				ends++
			} else {
				clips++
			}
		}
	}
	if left == nil || right == nil {
		t.Fatalf("frame texts missing: left=%v right=%v", left, right)
	}
	if left.X >= 200 || right.X < 200 {
		t.Errorf("frame texts misplaced: left.X=%v right.X=%v", left.X, right.X)
	}
	if clips != 2 || ends != 2 {
		t.Errorf("clips=%d ends=%d, want 2 and 2", clips, ends)
	}
}

func TestFramesetNested(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<frameset rows="50%,50%"><frame src="a.html">` +
			`<frameset cols="50%,50%"><frame src="b.html"><frame src="c.html"></frameset></frameset>`,
		"a.html": `<body><p>FRAMEA</p></body>`,
		"b.html": `<body><p>FRAMEB</p></body>`,
		"c.html": `<body><p>FRAMEC</p></body>`,
	}, "index.html")
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	a, b, c := findText(pages[0], "FRAMEA"), findText(pages[0], "FRAMEB"), findText(pages[0], "FRAMEC")
	if a == nil || b == nil || c == nil {
		t.Fatalf("frame texts missing: a=%v b=%v c=%v", a, b, c)
	}
	if a.Y >= 150 || b.Y < 150 || c.Y < 150 {
		t.Errorf("frame texts misplaced vertically: a.Y=%v b.Y=%v c.Y=%v", a.Y, b.Y, c.Y)
	}
	if b.X >= c.X {
		t.Errorf("b.X=%v should be left of c.X=%v", b.X, c.X)
	}
	if n := len(iframeClips(pages[0])); n != 3 {
		t.Errorf("clips=%d, want 3", n)
	}
	ends := 0
	for _, it := range pages[0].Items {
		if ci, ok := it.(ClipItem); ok && ci.End {
			ends++
		}
	}
	if ends != 3 {
		t.Errorf("ends=%d, want 3", ends)
	}
}

func TestFramesetMissingFrame(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, _ := dom.Parse(strings.NewReader(`<frameset><frame src="nope.html"></frameset>`))
	if _, err = Layout(doc, css.ComputeStyles(doc, nil), fonts, Options{PageWidth: 400, PageHeight: 300, BaseDir: t.TempDir()}); err != nil {
		t.Fatalf("missing frame document should leave the frame empty, got %v", err)
	}
}

// iframeClips returns the clip rectangles (not the End markers) of a page.
func iframeClips(p *Page) []ClipItem {
	var out []ClipItem
	for _, it := range p.Items {
		if c, ok := it.(ClipItem); ok && !c.End {
			out = append(out, c)
		}
	}
	return out
}

func findText(p *Page, s string) *TextItem {
	for _, it := range p.Items {
		if ti, ok := it.(TextItem); ok && strings.Contains(ti.Text, s) {
			return &ti
		}
	}
	return nil
}

func findTarget(p *Page, id string) *Target {
	for _, t := range p.Targets {
		if t.ID == id {
			return &t
		}
	}
	return nil
}

func TestEmptyElementIDStaysInItsBlock(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><p>First para text.<span id="x"></span></p><p>Second para</p></body>`,
	}, "index.html")
	first, second := findText(pages[0], "First"), findText(pages[0], "Second")
	if first == nil || second == nil {
		t.Fatalf("texts missing: first=%v second=%v", first, second)
	}
	tg := findTarget(pages[0], "x")
	if tg == nil {
		t.Fatal("target x missing")
	}
	// Target Y is the line top; text Y is the baseline, below it.
	if tg.Y > first.Y {
		t.Errorf("target y=%v should be on the first paragraph (text y=%v), not the second (y=%v)", tg.Y, first.Y, second.Y)
	}
}

func TestIframeLinksAndTargets(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><p><a href="#inner">jump</a></p>` +
			`<iframe width="200" height="100" srcdoc="<p>hello <a href='https://frame.example.org'>out</a></p><p id='inner'>target</p>"></iframe></body>`,
	}, "index.html")
	p := pages[0]
	var ext *Link
	for _, lk := range p.Links {
		if lk.Href == "https://frame.example.org" {
			lk := lk
			ext = &lk
		}
	}
	if ext == nil {
		t.Fatalf("no link for the frame's external href; links=%v", p.Links)
	}
	if ext.W <= 0 || ext.H <= 0 || ext.X < 0 || ext.X+ext.W > 200*0.75+1 {
		t.Errorf("frame link outside the frame box: %+v", *ext)
	}
	inner := findTarget(p, "inner")
	if inner == nil {
		t.Fatalf("target inside the frame missing; targets=%v", p.Targets)
	}
	if inner.Y <= ext.Y {
		t.Errorf("inner target y=%v should be below the first frame line y=%v", inner.Y, ext.Y)
	}
}

func TestIframeSrc(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><iframe src="a.html" width="200" height="100"></iframe></body>`,
		"a.html":     `<body><p>INSIDEFRAME</p></body>`,
	}, "index.html")
	clips := iframeClips(pages[0])
	// The body margin is 8px = 6pt; width and height are px * 0.75.
	if len(clips) != 1 || clips[0] != (ClipItem{X: 6, Y: 6, W: 150, H: 75}) {
		t.Fatalf("clips = %+v, want one at (6,6) 150x75", clips)
	}
	ti := findText(pages[0], "INSIDEFRAME")
	if ti == nil {
		t.Fatal("frame text missing")
	}
	if ti.X < 6 || ti.X > 156 || ti.Y < 6 || ti.Y > 81 {
		t.Errorf("frame text at (%v,%v), outside the box", ti.X, ti.Y)
	}
}

func TestIframeSizeAndBox(t *testing.T) {
	tests := []struct {
		name, html string
		want       ClipItem
	}{
		{"default", `<iframe srcdoc="x"></iframe>`, ClipItem{X: 6, Y: 6, W: 225, H: 112.5}},
		{"css over attr", `<iframe srcdoc="x" width="100" height="100" style="width:80px;height:40px"></iframe>`,
			ClipItem{X: 6, Y: 6, W: 60, H: 30}},
		{"percent width", `<iframe srcdoc="x" width="50%"></iframe>`, ClipItem{X: 6, Y: 6, W: 194, H: 112.5}},
		{"percent height is default", `<iframe srcdoc="x" height="50%"></iframe>`, ClipItem{X: 6, Y: 6, W: 225, H: 112.5}},
		// margin 10px = 7.5pt, border 2px = 1.5pt, padding 4px = 3pt.
		{"padding and border", `<iframe srcdoc="x" style="width:100px;height:50px;padding:4px;border:2px solid black;margin:10px"></iframe>`,
			ClipItem{X: 6 + 7.5 + 1.5 + 3, Y: 6 + 7.5 + 1.5 + 3, W: 75, H: 37.5}},
	}
	for _, tt := range tests {
		pages := layoutFrameFiles(t, map[string]string{"index.html": `<body>` + tt.html + `</body>`}, "index.html")
		clips := iframeClips(pages[0])
		if len(clips) != 1 || !near(clips[0].X, tt.want.X) || !near(clips[0].Y, tt.want.Y) ||
			!near(clips[0].W, tt.want.W) || !near(clips[0].H, tt.want.H) {
			t.Errorf("%s: clips = %+v, want %+v", tt.name, clips, tt.want)
		}
	}
}

func TestIframeSrcdoc(t *testing.T) {
	// srcdoc wins over src, so the missing file is never read.
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><iframe src="nope.html" srcdoc="<p>FROMSRCDOC</p>"></iframe></body>`,
	}, "index.html")
	if findText(pages[0], "FROMSRCDOC") == nil {
		t.Error("srcdoc text missing")
	}
	if len(iframeClips(pages[0])) != 1 {
		t.Error("srcdoc iframe not clipped")
	}
}

func TestIframeEmpty(t *testing.T) {
	// No src and a remote src draw nothing, but do not fail.
	for _, h := range []string{`<iframe></iframe>`, `<iframe src="http://example.com/"></iframe>`} {
		pages := layoutFrameFiles(t, map[string]string{"index.html": `<body>` + h + `</body>`}, "index.html")
		if n := len(iframeClips(pages[0])); n != 0 {
			t.Errorf("%s: %d clips, want 0", h, n)
		}
	}
}

func TestIframeInsideInlineDrawn(t *testing.T) {
	// The block-level iframe inside an inline span is a block in an
	// inline box: the span becomes a block container and the frame is
	// drawn, as in a browser. The fallback content is never shown.
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><p>before <span><iframe srcdoc="<p>INNERFRAME</p>">FALLBACK</iframe></span></p></body>`,
	}, "index.html")
	if n := len(iframeClips(pages[0])); n != 1 || findText(pages[0], "INNERFRAME") == nil || findText(pages[0], "FALLBACK") != nil {
		t.Errorf("iframe inside an inline element: %d clips, want 1 with the frame text and no fallback", n)
	}
}

func TestIframeMissingSrc(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, _ := dom.Parse(strings.NewReader(`<body><iframe src="nope.html"></iframe></body>`))
	if _, err = Layout(doc, css.ComputeStyles(doc, nil), fonts, Options{PageWidth: 400, PageHeight: 300, BaseDir: t.TempDir()}); err != nil {
		t.Fatalf("missing frame document should leave the frame empty, got %v", err)
	}
}

func TestIframeSelfReference(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	dir := t.TempDir()
	body := `<body><iframe src="self.html"></iframe></body>`
	if err := os.WriteFile(filepath.Join(dir, "self.html"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := dom.Parse(strings.NewReader(body))
	_, err = Layout(doc, css.ComputeStyles(doc, nil), fonts, Options{PageWidth: 400, PageHeight: 300, BaseDir: dir})
	if err == nil {
		t.Fatal("expected error for a self-referencing iframe")
	}
}

func TestFrameTracksOverflow(t *testing.T) {
	// Fixed tracks that do not fit shrink in proportion to fill the area.
	for _, tt := range []struct {
		attr  string
		total float64
		want  []float64
	}{
		{"400,400", 500, []float64{250, 250}},
		{"60%,60%", 400, []float64{200, 200}},
		{"60%,60%,*", 400, []float64{200, 200, 0}},
	} {
		got := frameTracks(tt.attr, tt.total)
		if len(got) != len(tt.want) {
			t.Errorf("frameTracks(%q) = %v, want %v", tt.attr, got, tt.want)
			continue
		}
		for i := range got {
			if !near(got[i], tt.want[i]) {
				t.Errorf("frameTracks(%q) = %v, want %v", tt.attr, got, tt.want)
				break
			}
		}
	}
}

func TestFrameURLsAreEmpty(t *testing.T) {
	// A URL-like src is not a file: the box stays empty and nothing fails.
	for _, h := range []string{
		`<iframe src="about:blank"></iframe>`,
		`<iframe src="data:text/html,<p>x</p>"></iframe>`,
		`<iframe src="//example.com/"></iframe>`,
		`<iframe src="https://example.com/"></iframe>`,
	} {
		pages := layoutFrameFiles(t, map[string]string{"index.html": `<body>` + h + `</body>`}, "index.html")
		if n := len(iframeClips(pages[0])); n != 0 {
			t.Errorf("%s: %d clips, want 0", h, n)
		}
	}
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<frameset cols="50%,50%"><frame src="about:blank"><frame src="data:text/html,<p>x</p>"></frameset>`,
	}, "index.html")
	if n := len(iframeClips(pages[0])); n != 0 {
		t.Errorf("frameset: %d clips, want 0", n)
	}
}

func TestFrameCountLimit(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	run := func(n int) error {
		doc, _ := dom.Parse(strings.NewReader(
			`<body>` + strings.Repeat(`<iframe srcdoc="x" width="10" height="10"></iframe>`, n) + `</body>`))
		_, err := Layout(doc, css.ComputeStyles(doc, nil), fonts, Options{PageWidth: 400, PageHeight: 300, BaseDir: t.TempDir()})
		return err
	}
	if err := run(maxFrames); err != nil {
		t.Fatalf("%d frames: %v", maxFrames, err)
	}
	if err := run(maxFrames + 1); err == nil {
		t.Fatalf("expected error for %d frames", maxFrames+1)
	}
}

func TestIframeInTableCellWidth(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><table><tr><td><iframe srcdoc="x"></iframe></td><td>TABLEB</td></tr></table></body>`,
	}, "index.html")
	b := findText(pages[0], "TABLEB")
	if b == nil {
		t.Fatal("cell text missing")
	}
	// The body margin is 6pt and the iframe's default width is 225pt, so the
	// second column starts at least 231pt in.
	if b.X < 6+225 {
		t.Errorf("second column starts at %v, want >= %v", b.X, 6+225)
	}
}

func TestIframeDirectChildOfParagraph(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><p><iframe srcdoc="<p>INPARAGRAPH</p>" width="200" height="50"></iframe></p></body>`,
	}, "index.html")
	if n := len(iframeClips(pages[0])); n != 1 {
		t.Fatalf("%d clips, want 1", n)
	}
	if findText(pages[0], "INPARAGRAPH") == nil {
		t.Error("frame text missing")
	}
}

func TestFrameMediaUsesScaledViewport(t *testing.T) {
	// The frame's media environment is its layout viewport: at
	// Scale 2 a 300px-wide frame offers 150 CSS px, so a
	// (min-width: 200px) rule must stop matching.
	src := `<body style="margin:0"><iframe width="300" height="100" srcdoc="<style>@media (min-width: 200px) { p { color: #f00 } }</style><p>hi</p>"></iframe></body>`
	colorAt := func(scale float64) css.Color {
		pages := runOpts(t, src, Options{Scale: scale})
		for _, it := range pages[0].Items {
			if ti, ok := it.(TextItem); ok && ti.Text == "hi" {
				return ti.Color
			}
		}
		t.Fatalf("no frame text at scale %v", scale)
		return css.Color{}
	}
	red, _ := css.ParseColor("#f00")
	if got := colorAt(1); got != red {
		t.Errorf("scale 1 frame text = %v, want red (media matches)", got)
	}
	if got := colorAt(2); got == red {
		t.Errorf("scale 2 frame text = red, want unstyled (media must not match the scaled viewport)")
	}
}

// A frame whose document is missing leaves that frame empty instead of
// failing the page.
func TestMissingFrameDocumentIsEmpty(t *testing.T) {
	n := &dom.Node{Tag: "iframe", Attr: map[string]string{"src": "nope.html?x=1"}}
	p, err := layoutFrame(n, nil, Options{BaseDir: t.TempDir()}, 1, 100, 100)
	if err != nil || p != nil {
		t.Fatalf("layoutFrame = %v, %v; want nil, nil", p, err)
	}
}

// A host FramePage hook supplies the frame's page: it wins over the
// srcdoc, and the frame page's form controls are re-emitted as
// controls of the outer page, offset into page coordinates.
func TestLayoutFramePageHookAndControls(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><iframe srcdoc="<p>snapshot</p>" width="200" height="160"></iframe></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := css.ResolveSheets(doc, ".", ".", false)
	if err != nil {
		t.Fatal(err)
	}
	texts0 := make([]string, len(sheets))
	for i, sh := range sheets {
		texts0[i] = sh.Text
	}
	styles := css.ComputeStyles(doc, texts0)
	called := false
	opt := Options{
		PageWidth: 400, PageHeight: 400, BaseDir: ".", RootDir: ".",
		FramePage: func(el *dom.Node, fonts *text.FontSet, opt Options, w, h float64) (*Page, error) {
			called = true
			fdoc, err := dom.Parse(strings.NewReader(
				`<html><body><p>livetext</p><textarea rows="2" cols="10">livevalue</textarea></body></html>`))
			if err != nil {
				return nil, err
			}
			return LayoutFrameTree(fdoc, ".", fonts, opt, 1, w, h)
		},
	}
	pages, err := Layout(doc, styles, fonts, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("FramePage hook was not consulted")
	}
	var texts []string
	for _, it := range pages[0].Items {
		if ti, ok := it.(TextItem); ok {
			texts = append(texts, ti.Text)
		}
	}
	joined := strings.Join(texts, " ")
	if !strings.Contains(joined, "livetext") {
		t.Errorf("live frame text missing: %q", joined)
	}
	if strings.Contains(joined, "snapshot") {
		t.Errorf("srcdoc snapshot drawn despite the hook: %q", joined)
	}
	found := false
	for _, c := range pages[0].Controls {
		if c.Kind == "textarea" {
			found = true
			if c.X <= 0 && c.Y <= 0 {
				t.Errorf("frame control not offset into page coordinates: %+v", c)
			}
		}
	}
	if !found {
		t.Errorf("frame textarea control missing from outer page: %+v", pages[0].Controls)
	}
}

// A static frame (srcdoc, no live hook) must not lend its controls
// to the containing page: their nodes belong to a parse the next
// layout discards (Issue #819).
func TestLayoutStaticFrameControlsNotImported(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><iframe srcdoc="<html><body><textarea rows='2' cols='10'>x</textarea><button>go</button></body></html>" width="200" height="160"></iframe></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := css.ResolveSheets(doc, ".", ".", false)
	if err != nil {
		t.Fatal(err)
	}
	texts0 := make([]string, len(sheets))
	for i, sh := range sheets {
		texts0[i] = sh.Text
	}
	styles := css.ComputeStyles(doc, texts0)
	pages, err := Layout(doc, styles, fonts, Options{PageWidth: 400, PageHeight: 400, BaseDir: ".", RootDir: "."})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pages[0].Controls {
		t.Errorf("static frame control imported: kind=%q", c.Kind)
	}
}

// A live frame's controls join the containing page at the iframe's
// document position, and only in the kinds a host can drive through
// the session (a checkbox stays static) (Issue #819).
func TestLayoutLiveFrameControlOrderAndKinds(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><input type="text" id="before"><iframe srcdoc="<p>snap</p>" width="200" height="160"></iframe><input type="text" id="after"></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := css.ResolveSheets(doc, ".", ".", false)
	if err != nil {
		t.Fatal(err)
	}
	texts0 := make([]string, len(sheets))
	for i, sh := range sheets {
		texts0[i] = sh.Text
	}
	styles := css.ComputeStyles(doc, texts0)
	opt := Options{
		PageWidth: 400, PageHeight: 400, BaseDir: ".", RootDir: ".",
		FramePage: func(el *dom.Node, fonts *text.FontSet, opt Options, w, h float64) (*Page, error) {
			fdoc, err := dom.Parse(strings.NewReader(
				`<html><body><textarea rows="2" cols="10">v</textarea><input type="checkbox"></body></html>`))
			if err != nil {
				return nil, err
			}
			return LayoutFrameTree(fdoc, ".", fonts, opt, 1, w, h)
		},
	}
	pages, err := Layout(doc, styles, fonts, opt)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, c := range pages[0].Controls {
		kinds = append(kinds, c.Kind)
	}
	// Document order: the top text input, the frame's textarea at
	// the iframe's position, then the second top input. The frame's
	// checkbox is not imported.
	want := []string{"text", "textarea", "text"}
	if len(kinds) != len(want) {
		t.Fatalf("controls = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("controls = %v, want %v", kinds, want)
		}
	}
}
