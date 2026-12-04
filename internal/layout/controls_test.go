package layout

import (
	"math"
	"strings"
	"testing"
)

// allControls collects the Controls of every page.
func allControls(pages []*Page) []Control {
	var out []Control
	for _, p := range pages {
		out = append(out, p.Controls...)
	}
	return out
}

func TestControlsTextAndCheckbox(t *testing.T) {
	pages := run(t, `<p><input type="text" name="a"> <input type="checkbox" name="b"></p>`)
	cs := pages[0].Controls
	if len(cs) != 2 {
		t.Fatalf("Controls = %d, want 2", len(cs))
	}
	if cs[0].Kind != "text" || cs[1].Kind != "checkbox" {
		t.Errorf("Kinds = %q, %q", cs[0].Kind, cs[1].Kind)
	}
	if cs[0].Node.Attr["name"] != "a" || cs[1].Node.Attr["name"] != "b" {
		t.Errorf("nodes = %q, %q", cs[0].Node.Attr["name"], cs[1].Node.Attr["name"])
	}
	// Each control's rectangle matches its white drawn frame.
	var whites []RectItem
	for _, r := range allRects(pages) {
		if r.Fill != nil && r.Fill.R == 1 && r.Fill.G == 1 && r.Fill.B == 1 {
			whites = append(whites, r)
		}
	}
	if len(whites) != 2 {
		t.Fatalf("white rects = %d, want 2", len(whites))
	}
	for i, c := range cs {
		r := whites[i]
		if math.Abs(c.X-r.X) > 0.01 || math.Abs(c.Y-r.Y) > 0.01 || math.Abs(c.W-r.W) > 0.01 || math.Abs(c.H-r.H) > 0.01 {
			t.Errorf("control %d = (%g,%g,%g,%g), rect = (%g,%g,%g,%g)", i, c.X, c.Y, c.W, c.H, r.X, r.Y, r.W, r.H)
		}
	}
}

func TestControlsRawTypeKind(t *testing.T) {
	pages := run(t, `<input type="EMAIL"><input><input type="Password">`)
	var kinds []string
	for _, c := range allControls(pages) {
		kinds = append(kinds, c.Kind)
	}
	if got := strings.Join(kinds, ","); got != "email,text,password" {
		t.Errorf("Kinds = %s", got)
	}
}

func TestControlsOnSecondPage(t *testing.T) {
	// Enough paragraphs to overflow the first page. A single oversized
	// block would not do: it cannot split, so it stays on page 1.
	src := strings.Repeat("<p>行</p>", 70) + `<p><input type="text" name="late"></p>`
	pages := run(t, src)
	if len(pages) < 2 {
		t.Fatalf("pages = %d, want >= 2", len(pages))
	}
	if len(pages[0].Controls) != 0 {
		t.Errorf("page 1 Controls = %d, want 0", len(pages[0].Controls))
	}
	var found *Control
	var on int
	for pi, pg := range pages {
		for i := range pg.Controls {
			if pg.Controls[i].Node.Attr["name"] == "late" {
				found, on = &pg.Controls[i], pi
			}
		}
	}
	if found == nil {
		t.Fatal("control not found on any page")
	}
	if on == 0 {
		t.Fatal("control is on page 1, want a later page")
	}
	if found.Y < 0 || found.Y+found.H > pages[on].Height {
		t.Errorf("Y = %g, H = %g not within page height %g", found.Y, found.H, pages[on].Height)
	}
}

func TestControlsHidden(t *testing.T) {
	plain := run(t, `<p>x</p>`)
	pages := run(t, `<form><input type="hidden" name="secret" value="1"><p>x</p></form>`)
	cs := pages[0].Controls
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	if c.Kind != "hidden" || c.W != 0 || c.H != 0 || c.Node.Attr["name"] != "secret" {
		t.Errorf("hidden control = %+v", c)
	}
	if len(pages[0].Items) != len(plain[0].Items) {
		t.Errorf("Items = %d, want %d", len(pages[0].Items), len(plain[0].Items))
	}
}

// ctrlNames lists the name attributes of the page's Controls in order.
func ctrlNames(p *Page) string {
	var names []string
	for _, c := range p.Controls {
		names = append(names, c.Node.Attr["name"])
	}
	return strings.Join(names, ",")
}

func TestControlsHiddenInterleaved(t *testing.T) {
	pages := run(t, `<input type="hidden" name="h1"><input name="a"><input type="hidden" name="h2">`)
	if got := ctrlNames(pages[0]); got != "h1,a,h2" {
		t.Errorf("order = %s, want h1,a,h2", got)
	}
}

func TestControlsHiddenInNoneAncestor(t *testing.T) {
	pages := run(t, `<div style="display:none"><input type="hidden" name="x"></div><p>t</p>`)
	if got := ctrlNames(pages[0]); got != "x" {
		t.Errorf("Controls = %q, want x", got)
	}
}

func TestControlsHiddenOnly(t *testing.T) {
	pages := run(t, `<input type="hidden" name="only">`)
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
	cs := pages[0].Controls
	if len(cs) != 1 || cs[0].Kind != "hidden" || cs[0].Node.Attr["name"] != "only" {
		t.Errorf("Controls = %+v", cs)
	}
}

func TestControlsDocumentOrder(t *testing.T) {
	pages := run(t, `<p><input name="n1"></p><p><input type="radio" name="n2"></p><p><input type="submit" name="n3"></p>`)
	var names []string
	for _, c := range allControls(pages) {
		names = append(names, c.Node.Attr["name"])
	}
	if got := strings.Join(names, ","); got != "n1,n2,n3" {
		t.Errorf("order = %s", got)
	}
}

func TestControlsSelectTextareaButton(t *testing.T) {
	pages := run(t, `<select><option>a</option></select><textarea>t</textarea><button>go</button>`)
	var kinds []string
	for _, c := range allControls(pages) {
		kinds = append(kinds, c.Kind)
	}
	if got := strings.Join(kinds, ","); got != "select,textarea,button" {
		t.Errorf("Kinds = %s", got)
	}
}

func TestControlFontSize(t *testing.T) {
	pages := run(t, `<input type="text" style="font-size:20pt">`)
	if len(pages) != 1 || len(pages[0].Controls) != 1 {
		t.Fatalf("pages/controls = %d/%d", len(pages), len(pages[0].Controls))
	}
	if got := pages[0].Controls[0].FontSize; !nearF(got, 20) {
		t.Errorf("FontSize = %v, want 20", got)
	}
}

// TestControlBaselineMatchesStaticText checks that the Baseline carried
// by a Control is exactly where the static renderer draws the control's
// text: Control.Y + Baseline must equal the label TextItem's baseline.
func TestControlBaselineMatchesStaticText(t *testing.T) {
	for _, src := range []string{
		`<input type="text" value="Bob" style="font-size:20pt">`,
		`<input type="text" value="Bob" style="font-size:20pt;height:40px">`,
		`<textarea style="font-size:20pt">Bob</textarea>`,
	} {
		pages := run(t, src)
		cs := pages[0].Controls
		if len(cs) != 1 {
			t.Fatalf("%s: Controls = %d, want 1", src, len(cs))
		}
		c := cs[0]
		if c.Baseline <= 0 {
			t.Fatalf("%s: Baseline = %v, want > 0", src, c.Baseline)
		}
		var bob *TextItem
		for i, ti := range textItems(pages) {
			if ti.Text == "Bob" {
				bob = &textItems(pages)[i]
			}
		}
		if bob == nil {
			t.Fatalf("%s: no Bob text item", src)
		}
		if !nearF(c.Y+c.Baseline, bob.Y) {
			t.Errorf("%s: Y+Baseline = %v + %v = %v, want drawn baseline %v",
				src, c.Y, c.Baseline, c.Y+c.Baseline, bob.Y)
		}
	}
	// Controls without text carry no baseline.
	pages := run(t, `<input type="checkbox" name="b">`)
	if got := pages[0].Controls[0].Baseline; got != 0 {
		t.Errorf("checkbox Baseline = %v, want 0", got)
	}
}

func TestBlockLevelFormControls(t *testing.T) {
	// Stacked form layout (e.g. PureCSS .pure-form-stacked): both label
	// and input have display:block. The inputs must stay form controls
	// with their intrinsic field height rather than collapsing to empty
	// block boxes.
	html := `<style>
		label, input[type=text], input[type=password], select, button { display: block; }
	</style>
	<form>
		<input type="hidden" name="tok" value="x" style="display:block">
		<label>Email:<input type="text" name="email" value="a@b"></label>
		<label>Pass:<input type="password" name="pw"></label>
		<select name="s"><option>opt</option></select>
		<button type="submit">Go</button>
	</form>`
	pages := run(t, html)
	cs := allControls(pages)
	var kinds []string
	var byName = map[string]Control{}
	for _, c := range cs {
		kinds = append(kinds, c.Kind)
		if name := c.Node.Attr["name"]; name != "" {
			byName[name] = c
		}
	}
	if got := strings.Join(kinds, ","); got != "hidden,text,password,select,button" {
		t.Fatalf("Kinds = %s, want hidden,text,password,select,button", got)
	}
	inlinePages := run(t, `<input type="text">`)
	wantH := inlinePages[0].Controls[0].H
	for _, name := range []string{"email", "pw"} {
		c := byName[name]
		if !nearF(c.H, wantH) {
			t.Errorf("%s H = %v, want %v", name, c.H, wantH)
		}
		if c.W <= 0 {
			t.Errorf("%s W = %v, want > 0", name, c.W)
		}
	}
	// Each stacked input sits below its label text, and password below email.
	var emailLabelY float64
	for _, ti := range textItems(pages) {
		if ti.Text == "Email:" {
			emailLabelY = ti.Y
		}
	}
	if emailLabelY == 0 {
		t.Fatal("Email: label text not found")
	}
	if byName["email"].Y < emailLabelY {
		t.Errorf("email Y = %v, want >= Email: baseline %v", byName["email"].Y, emailLabelY)
	}
	if byName["pw"].Y <= byName["email"].Y+byName["email"].H {
		t.Errorf("pw Y = %v, want below email bottom %v", byName["pw"].Y, byName["email"].Y+byName["email"].H)
	}
}

func TestBlockLevelInputInsideInlineLabel(t *testing.T) {
	// Even when the wrapping <label> stays inline, a display:block input
	// inside it must break onto its own line and register as a Control.
	pages := run(t, `<label>Name:<input type="text" name="n" style="display:block"></label>`)
	cs := allControls(pages)
	if len(cs) != 1 || cs[0].Kind != "text" {
		t.Fatalf("Controls = %+v, want 1 text control", cs)
	}
	var labelY float64
	for _, ti := range textItems(pages) {
		if ti.Text == "Name:" {
			labelY = ti.Y
		}
	}
	if labelY == 0 {
		t.Fatal("Name: label text not found")
	}
	if cs[0].Y < labelY {
		t.Errorf("input Y = %v, want >= Name: baseline %v", cs[0].Y, labelY)
	}
}

func TestControlPreservesTransparentTextColor(t *testing.T) {
	pages := run(t, `<input value="overlay" style="color:#0000"><div style="display:flex"><input value="overlay" style="color:#0000"></div>`)
	controls := allControls(pages)
	if len(controls) != 2 {
		t.Fatalf("got %d controls, want 2", len(controls))
	}
	for _, control := range controls {
		if control.TextColor.Alpha() != 0 {
			t.Errorf("control text alpha = %v, want 0", control.TextColor.Alpha())
		}
	}
}
