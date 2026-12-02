package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/layout"
	"github.com/kujirahand/html2pdf-go/internal/text"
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
