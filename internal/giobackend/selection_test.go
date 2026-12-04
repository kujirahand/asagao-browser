package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func TestPageTextSelection(t *testing.T) {
	face, err := text.ParseFace(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	const size = 16
	makeRun := func(value string, x, y float64) layout.TextItem {
		return layout.TextItem{Text: value, Face: face, X: x, Y: y, Size: size}
	}
	input := &dom.Node{Tag: "input"}
	editorValue := makeRun("editor value", 5, 42)
	editorValue.Control = input
	p, err := (&builder{fonts: &text.FontSet{}}).record(&layout.Page{
		Width: 200, Height: 120,
		Controls: []layout.Control{{Node: input, Kind: "text"}},
		Items: []layout.Item{
			makeRun("second", 5, 64), // paint order can differ from reading order
			makeRun("line", 100, 21),
			makeRun("Aé漢", 5, 20),
			editorValue,
			layout.ClipItem{X: 200, Y: 0, W: 20, H: 20},
			makeRun("clipped", 5, 10),
			layout.ClipItem{End: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	model := p.SelectableText()
	for _, point := range [][2]float64{{5, 42}, {6, 2}, {175, 20}} {
		if pos, ok := model.Hit(point[0], point[1], false); ok {
			t.Errorf("unexpected hit at %v: %+v", point, pos)
		}
	}
	aWidth := face.Advance('A', size)
	start, ok := model.Hit(5+aWidth*0.75, 20, false)
	if !ok || start != (TextPosition{Run: 0, Offset: 1}) {
		t.Fatalf("start = %+v, %v, want after A", start, ok)
	}
	end, ok := model.Hit(195, 68, true)
	if !ok || end != (TextPosition{Run: 2, Offset: 6}) {
		t.Fatalf("end = %+v, %v, want after second", end, ok)
	}
	for _, pair := range [][2]TextPosition{{start, end}, {end, start}} {
		if got := model.Copy(pair[0], pair[1]); got != "é漢 line\nsecond" {
			t.Errorf("copy = %q", got)
		}
	}
	if got := model.Copy(start, start); got != "" {
		t.Errorf("empty selection copied %q", got)
	}
	var highlights []TextRect
	model.Highlights(start, end, 0, 40, func(r TextRect) {
		highlights = append(highlights, r)
	})
	if len(highlights) != 2 || highlights[0].Left != 5+aWidth ||
		highlights[0].Right != 5+face.Measure("Aé漢", size) || highlights[1].Left != 100 {
		t.Errorf("visible highlights = %+v", highlights)
	}
}

func TestSelectionStylesAndClickRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selection.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
	<style>
	::selection { background-color: yellow }
	p::selection { color: red }
	b::selection { background-color: lime }
	span { user-select: none }
	span i { user-select: text }
	</style>
	<p>First word <b>bold</b></p><p><span>excluded <i>included</i></span></p>`), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(path)
	if err != nil {
		t.Fatal(err)
	}
	model := doc.Pages[0].SelectableText()
	first, last, ok := model.Bounds()
	if !ok || strings.Contains(model.Copy(first, last), "excluded") || !strings.Contains(model.Copy(first, last), "included") {
		t.Fatalf("user-select computed incorrectly: %q", model.Copy(first, last))
	}
	run := model.runs[0]
	x := (run.carets[0] + run.carets[1]) / 2
	start, end := model.ClickRange(first, x, false)
	if got := model.Copy(start, end); got != "First" {
		t.Errorf("double click selected %q", got)
	}
	start, end = model.ClickRange(first, x, true)
	if got := model.Copy(start, end); got != "First word bold" {
		t.Errorf("triple click selected %q", got)
	}
	colors := run.item.Selection
	if colors.Foreground == nil || colors.Foreground.R != 1 || colors.Foreground.G != 0 ||
		colors.Background == nil || colors.Background.R != 1 || colors.Background.G != 1 {
		t.Errorf("first run colors = %+v", colors)
	}
	selectedBold := false
	for _, r := range model.runs {
		if string(r.text) == "bold" {
			c := r.item.Selection
			selectedBold = c.Foreground != nil && c.Foreground.R == 1 && c.Background != nil && c.Background.R == 0 && c.Background.G == 1
		}
	}
	if !selectedBold {
		t.Error("bold run did not inherit the selected foreground and override the background")
	}
}

func TestUserSelectAutoUnderNoneStaysExcluded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selection-auto.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
	<style>
	div { user-select: none }
	div b { user-select: auto }
	</style>
	<p>kept</p><div>hidden <b>also hidden</b></div>`), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(path)
	if err != nil {
		t.Fatal(err)
	}
	model := doc.Pages[0].SelectableText()
	first, last, ok := model.Bounds()
	if !ok {
		t.Fatal("no selectable text")
	}
	if got := model.Copy(first, last); got != "kept" {
		t.Fatalf("user-select: auto under a none parent must stay excluded, copy = %q", got)
	}
}

func TestSuperscriptStaysOnTheSameLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selection-sup.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
	<p>area is x<sup>2</sup> plus y<sub>1</sub> end</p><p>next line</p>`), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(path)
	if err != nil {
		t.Fatal(err)
	}
	model := doc.Pages[0].SelectableText()
	first, last, ok := model.Bounds()
	if !ok {
		t.Fatal("no selectable text")
	}
	got := model.Copy(first, last)
	if strings.Contains(got, "x\n") || strings.Contains(got, "2\nplus") || strings.Contains(got, "y\n") {
		t.Fatalf("super/sub runs split the line: %q", got)
	}
	if !strings.Contains(got, "x2 plus y1 end\nnext line") {
		t.Fatalf("copy = %q, want the first line intact and a line break before the second", got)
	}
}
