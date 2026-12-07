package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func TestReplacedByEditor(t *testing.T) {
	input, sel := &dom.Node{Tag: "input"}, &dom.Node{Tag: "select"}
	editors := editorNodes([]layout.Control{
		{Node: input, Kind: "text", X: 0, Y: 0, W: 100, H: 20},
		{Node: sel, Kind: "select", X: 0, Y: 30, W: 100, H: 20},
	})
	if len(editors) != 2 || !editors[input] || !editors[sel] {
		t.Fatalf("editorNodes = %v, want the input and the select", editors)
	}
	cases := []struct {
		name string
		it   layout.TextItem
		want bool
	}{
		{"editor label", layout.TextItem{Text: "hi", X: 5, Y: 10, Control: input}, true},
		{"plain text at the same position", layout.TextItem{Text: "hi", X: 5, Y: 10}, false},
		{"select label", layout.TextItem{Text: "One", X: 5, Y: 40, Control: sel}, true},
		{"plain text over the select", layout.TextItem{Text: "One", X: 5, Y: 40}, false},
	}
	for _, c := range cases {
		if got := replacedByEditor(editors, c.it); got != c.want {
			t.Errorf("%s: replacedByEditor = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestIsCheckMark(t *testing.T) {
	cb := &dom.Node{Tag: "input", Attr: map[string]string{"type": "checkbox"}}
	radio := &dom.Node{Tag: "input", Attr: map[string]string{"type": " Radio "}}
	text := &dom.Node{Tag: "input", Attr: map[string]string{"type": "text"}}
	cases := []struct {
		name string
		it   layout.RectItem
		want bool
	}{
		{"checkbox mark", layout.RectItem{W: 6, H: 6, Control: cb}, true},
		{"radio mark", layout.RectItem{W: 5, H: 5, Control: radio}, true},
		{"ordinary rect", layout.RectItem{W: 6, H: 6}, false},
		{"frame of a control", layout.RectItem{W: 10, H: 10}, false},
		{"other control", layout.RectItem{W: 6, H: 6, Control: text}, false},
	}
	for _, c := range cases {
		if got := isCheckMark(c.it); got != c.want {
			t.Errorf("%s: isCheckMark = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEditorBacked(t *testing.T) {
	cases := map[string]bool{
		"textarea": true, "text": true, "search": true, "password": true,
		"email": true, "url": true, "tel": true, "number": true,
		"unknown-type": true,
		"checkbox":     false, "radio": false, "submit": false, "reset": false,
		"button": false, "image": false, "select": false, "hidden": false,
		"file": false, "date": false, "month": false, "week": false,
		"time": false, "datetime-local": false, "range": false, "color": false,
	}
	for kind, want := range cases {
		if got := EditorBacked(kind); got != want {
			t.Errorf("EditorBacked(%q) = %v, want %v", kind, got, want)
		}
	}
}

func TestPageControls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "form.html")
	html := `<html><body><form>
<input type="text" name="q" value="hello">
<input type="checkbox" name="c">
<textarea name="t">abc</textarea>
</form></body></html>`
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(path)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LoadHTML unavailable (fonts?): %v", err)
		}
		t.Fatalf("LoadHTML: %v", err)
	}
	var kinds []string
	for _, p := range doc.Pages {
		for _, c := range p.Controls {
			kinds = append(kinds, c.Kind)
		}
	}
	want := []string{"text", "checkbox", "textarea"}
	if len(kinds) != len(want) {
		t.Fatalf("Controls kinds = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("Controls kinds = %v, want %v", kinds, want)
			break
		}
	}
}

func TestTextItemEmptyOutlineDoesNotBreakOps(t *testing.T) {
	fonts, err := defaultRenderer.fontSet()
	if err != nil {
		t.Skipf("fonts unavailable: %v", err)
	}
	b := &builder{
		fonts:  fonts,
		glyphs: map[glyphKey][]text.Segment{},
	}
	var ops op.Ops
	// 空白のみのテキスト（アウトラインが空）を描いた後に別のパスを描いても panic しないこと
	b.textItem(&ops, layout.TextItem{Text: "   ", X: 10, Y: 20, Size: 12})
	b.textItem(&ops, layout.TextItem{Text: "hello", X: 10, Y: 40, Size: 12})
}

func TestTextItemMixedOutlineAndEmoji(t *testing.T) {
	fonts, err := defaultRenderer.fontSet()
	if err != nil {
		t.Skipf("fonts unavailable: %v", err)
	}
	b := &builder{
		fonts:    fonts,
		glyphs:   map[glyphKey][]text.Segment{},
		emojiOps: map[*text.EmojiGlyph]paint.ImageOp{},
	}
	if fonts.Emoji().Glyph('🔍') == nil {
		t.Skip("no sbix bitmap for magnifying glass")
	}
	var ops op.Ops
	b.textItem(&ops, layout.TextItem{Text: "A🔍B", X: 10, Y: 20, Size: 16})
	if len(b.emojiOps) != 1 {
		t.Fatal("expected a bitmap alongside the text outlines")
	}
}

func TestPageDrawLazyBands(t *testing.T) {
	dir := t.TempDir()
	long := "<!DOCTYPE html><html><body>" + strings.Repeat("<p>line of text here</p>", 120) + "</body></html>"
	p := filepath.Join(dir, "long.html")
	if err := os.WriteFile(p, []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(p)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LoadHTML unavailable (fonts?): %v", err)
		}
		t.Fatal(err)
	}
	page := doc.Pages[0]
	if len(page.bands) != 0 {
		t.Fatalf("bands recorded eagerly = %d, want 0", len(page.bands))
	}

	var ops op.Ops
	page.Draw(&ops, 0, 2*bandHeight)
	if len(page.bands) != 2 || page.bands[0] == nil || page.bands[1] == nil {
		t.Fatalf("bands after Draw(0, 2*bandHeight) = %v, want only bands 0 and 1", page.bands)
	}
	b0 := page.bands[0]
	page.Draw(&ops, 0, 2*bandHeight)
	if page.bands[0] != b0 {
		t.Fatal("band 0 was re-recorded instead of reused from cache")
	}

	page.Draw(&ops, 3.5*bandHeight, 4.5*bandHeight)
	if page.bands[2] != nil {
		t.Fatal("band 2 should not be recorded when drawing [3.5*bandHeight, 4.5*bandHeight]")
	}
	if page.bands[3] == nil || page.bands[4] == nil {
		t.Fatalf("bands 3 and 4 should be recorded for [3.5*bandHeight, 4.5*bandHeight], got %v", page.bands)
	}

	// Out-of-bounds ranges should be no-ops.
	before := len(page.bands)
	page.Draw(&ops, -200, 0)
	page.Draw(&ops, page.Height, page.Height+500)
	if len(page.bands) != before {
		t.Fatalf("out-of-bounds Draw recorded new bands: %d -> %d", before, len(page.bands))
	}
}

func TestPageDrawClipCulling(t *testing.T) {
	b := &builder{
		glyphs:   map[glyphKey][]text.Segment{},
		images:   map[string]paint.ImageOp{},
		emojiOps: map[*text.EmojiGlyph]paint.ImageOp{},
		svgSrc:   map[string]svgSource{},
	}
	page := &Page{
		Width:   600,
		Height:  4 * bandHeight,
		builder: b,
		bands:   map[int]*pageBand{},
		items: []layout.Item{
			// Clip completely above band 2 with nested clip.
			layout.ClipItem{X: 0, Y: 10, W: 100, H: 100},
			layout.ClipItem{X: 10, Y: 20, W: 50, H: 50},
			layout.RectItem{X: 10, Y: 20, W: 50, H: 50},
			layout.ClipItem{End: true},
			layout.ClipItem{End: true},
			// Clip overlapping band 2 (starts just above it).
			layout.ClipItem{X: 0, Y: 2*bandHeight - 16, W: 200, H: 200},
			layout.LineItem{X1: 10, Y1: 0, X2: 10, Y2: 1000, LineWidth: 2, Style: "dashed"},
			layout.LineItem{X1: 20, Y1: 0, X2: 20, Y2: 1000, LineWidth: 2, Style: "dotted"},
			layout.ClipItem{End: true},
		},
	}
	var ops op.Ops
	// Draw exactly band 2's range ([2*bandHeight, 3*bandHeight]); the
	// first clip above ends before it and the second clip overlaps it.
	page.Draw(&ops, 2*bandHeight, 3*bandHeight)
	if len(page.bands) != 1 || page.bands[2] == nil {
		t.Fatalf("bands = %v, want only band 2", page.bands)
	}
	// The clip stack is local to each recording now (bands record in
	// parallel), so a leak can no longer be observed on the builder;
	// balance is structural: recordBand drains its stack before
	// returning.
}
