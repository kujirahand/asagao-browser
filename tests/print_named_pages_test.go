package tests

import (
	"bytes"
	"os"
	"path/filepath"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"strconv"
	"testing"

	html2pdf "github.com/kujirahand/asagao-browser"
)

func TestPrintNamedPageRunsAndMarginBoxes(t *testing.T) {
	skipWithoutFonts(t)
	src := []byte(`<style>
  body,section,p { margin: 0 }
  @page { size: 360pt 240pt; margin: 30pt; @top-center { content: "Base " counter(page) "/" counter(pages); color: #ff0000; } }
  @page narrow { size: 140pt 150pt; margin-left: 20pt; @top-center { content: "Narrow " counter(page) "/" counter(pages); } }
  .narrow { page: narrow }
  .line { width: 50%; height: 10pt; background-color: blue }
  .fixed { position: fixed; top: 0; right: 0; }
 </style>
 <p class="fixed">Fixed</p>
 <section><div class="line"></div><p>FIRST</p></section>
 <section class="narrow"><div class="line"></div><p>SECOND</p></section>
 <section class="narrow"><p>THIRD</p></section>
 <section><p>FOURTH</p></section>`)
	var pdf bytes.Buffer
	if err := html2pdf.Convert(src, &pdf, nil); err != nil {
		t.Fatal(err)
	}
	boxes := mediaBoxLibrary.FindAllSubmatch(pdf.Bytes(), -1)
	if len(boxes) != 3 {
		t.Fatalf("got %d PDF pages, want 3", len(boxes))
	}
	for i, want := range [][2]float64{{360, 240}, {140, 150}, {360, 240}} {
		for j, v := range want {
			if actual, _ := strconv.ParseFloat(string(boxes[i][j+1]), 64); actual != v {
				t.Fatalf("PDF page %d: %s", i, boxes[i][0])
			}
		}
	}
	svg, err := html2pdf.ConvertSVG(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(svg) != 3 {
		t.Fatalf("got %d SVG pages, want 3", len(svg))
	}
	for i, expected := range [][]string{
		{">Base 1/3</text>", ">FIRST</text>", `width="150"`, ">Fixed</text>"},
		{">Narrow 2/3</text>", ">SECOND</text>", ">THIRD</text>", `width="45"`, ">Fixed</text>"},
		{">Base 3/3</text>", ">FOURTH</text>", ">Fixed</text>"},
	} {
		for _, v := range expected {
			if !bytes.Contains(svg[i], []byte(v)) {
				t.Errorf("SVG page %d missing %q:\n%s", i+1, v, svg[i])
			}
		}
		if n := bytes.Count(svg[i], []byte(">Fixed</text>")); n != 1 {
			t.Errorf("fixed repeated %d times on page %d", n, i+1)
		}
		if !bytes.Contains(svg[i], []byte(`fill="#ff0000"`)) {
			t.Errorf("inherited author color missing on page %d", i+1)
		}
	}
	for _, body := range []string{"FIRST", "SECOND", "THIRD", "FOURTH"} {
		all := bytes.Join(svg, nil)
		if n := bytes.Count(all, []byte(">"+body+"</text>")); n != 1 {
			t.Errorf("%s occurs %d times", body, n)
		}
	}
}

func TestPrintNamedFirstPageAndExplicitHeader(t *testing.T) {
	skipWithoutFonts(t)
	src := []byte(`<style>
  @page { margin: 25pt; @bottom-center {content:"Bottom" } }
  @page cover { size: 144pt 192pt; @top-center {content:"CSS Header"} }
  section {page: cover}
 </style>
 <input type="hidden" value="x">
 <section>Cover</section>`)
	pages, err := html2pdf.ConvertSVG(src, &html2pdf.Options{Header: "Explicit"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("unexpected blank page: %d pages", len(pages))
	}
	for _, want := range []string{`width="144"`, `height="192"`, ">Cover</text>", ">Explicit</text>", ">Bottom</text>"} {
		if !bytes.Contains(pages[0], []byte(want)) {
			t.Errorf("missing %s from:\n%s", want, pages[0])
		}
	}
	if bytes.Contains(pages[0], []byte("CSS Header")) {
		t.Fatal("overlapping CSS and explicit headers")
	}
}

func TestPrintNamedPageFragmentsNestedNormalFlow(t *testing.T) {
	skipWithoutFonts(t)
	src := []byte(`<style>
  body, p { margin:0 }
  @page { size: 190pt 130pt; margin: 20pt }
  @page book { size: 200pt 250pt; margin: 20pt; @top-center { content: "Book " counter(page) } }
  @page insert { size: 100pt 130pt; margin: 15pt; @top-center { content: "Insert " counter(page) } }
  html { page:book }
  article { page:auto; border:2pt solid #e00000; padding:4pt }
  article::before { content:"PREFIX"; display:block }
  article::after { content:"SUFFIX"; display:block }
  section { page:inherit }
  p.insert { page:insert }
  span { page:insert }
 </style><main><article id="body-article"><section>
 <p>START <span>inline</span></p><p class="insert">INSERT</p><p>END</p>
 </section></article></main>`)
	pages, err := html2pdf.ConvertSVG(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(pages))
	}
	for i, wants := range [][]string{
		{`width="200"`, ">Book 1</text>", "START", "inline", ">PREFIX</text>"},
		{`width="100"`, ">Insert 2</text>", ">INSERT</text>"},
		{`width="200"`, ">Book 3</text>", ">END</text>", ">SUFFIX</text>"},
	} {
		for _, want := range wants {
			if !bytes.Contains(pages[i], []byte(want)) {
				t.Errorf("page %d missing %q:\n%s", i+1, want, pages[i])
			}
		}
	}
	for _, generated := range []string{"PREFIX", "SUFFIX"} {
		if n := bytes.Count(bytes.Join(pages, nil), []byte(">"+generated+"</text>")); n != 1 {
			t.Errorf("generated %s appears %d times", generated, n)
		}
	}

	// The sides of the article continue, but the middle page should
	// not draw either of the outside top/bottom borders again.
	if n := bytes.Count(pages[1], []byte(`stroke="#e00000"`)); n != 2 {
		t.Errorf("nested article continuation should have only 2 side borders (got %d):\n%s", n, pages[1])
	}
}

func TestPrintMarginBoxesUseDocumentFonts(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.ttf")
	face := filepath.Join(dir, "margin.ttf")
	if err := os.WriteFile(base, goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(face, gomono.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	var used string
	opts := &html2pdf.Options{BaseDir: dir, FontFile: base, OnFontUse: func(f html2pdf.FontUse) {
		if f.Family == "printheader" {
			used = f.Path
		}
	}}
	src := []byte(`<style>
  @font-face {font-family:PrintHeader;src:url(margin.ttf)}
  @page {margin:24pt; @top-center {content:"Margin";font-family:PrintHeader}}
 </style><p>Body</p>`)
	pages, err := html2pdf.ConvertSVG(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || !bytes.Contains(pages[0], []byte(">Margin</text>")) || used != face {
		t.Fatalf("document margin face = %q, want %q", used, face)
	}
}
