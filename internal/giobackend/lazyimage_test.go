package giobackend

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"

	"gioui.org/op"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

func lazyTestPNG(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// lazyTestDoc lays out a page with one <img id="pic"> at the top followed
// by a tall spacer, so the page spans several bands.
func lazyTestDoc(t *testing.T, imgStyle string) (*Document, *dom.Node) {
	t.Helper()
	html := `<html><body style="margin:0"><img id="pic" src="` + lazyTestPNG(t) + `" style="` + imgStyle + `">` +
		`<div style="height:1000pt"></div></body></html>`
	p, err := ParseFile(writeHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	doc := layoutOrSkip(t, NewRenderer(), p)
	var pic *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "img" && n.Attr["id"] == "pic" {
			pic = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(p.Doc.Body)
	if pic == nil {
		t.Fatal("img not found")
	}
	return doc, pic
}

// lazyTestDocAttrs lays out a page with one <img id="pic"> carrying the
// given HTML attributes (without a style attribute), followed by a tall
// spacer so the page spans several bands.
func lazyTestDocAttrs(t *testing.T, imgAttrs string) (*Document, *dom.Node) {
	t.Helper()
	html := `<html><body style="margin:0"><img id="pic" ` + imgAttrs + ` src="` + lazyTestPNG(t) + `">` +
		`<div style="height:1000pt"></div></body></html>`
	p, err := ParseFile(writeHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })
	doc := layoutOrSkip(t, NewRenderer(), p)
	var pic *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "img" && n.Attr["id"] == "pic" {
			pic = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(p.Doc.Body)
	if pic == nil {
		t.Fatal("img not found")
	}
	return doc, pic
}

// imageSrcs returns the Src of every ImageItem of the document.
func imageSrcs(d *Document) []string {
	var srcs []string
	for _, page := range d.Pages {
		for _, it := range page.items {
			if img, ok := it.(layout.ImageItem); ok {
				srcs = append(srcs, img.Src)
			}
		}
	}
	return srcs
}

// backgroundImageSrcs returns the Src of every BackgroundImageItem of the document.
func backgroundImageSrcs(d *Document) []string {
	var srcs []string
	for _, page := range d.Pages {
		for _, it := range page.items {
			if bg, ok := it.(layout.BackgroundImageItem); ok {
				srcs = append(srcs, bg.Src)
			}
		}
	}
	return srcs
}

func TestApplyLoadedImageFixedSize(t *testing.T) {
	doc, pic := lazyTestDoc(t, "width:100pt;height:50pt")
	page := doc.Pages[0]
	if page.Height < 3*bandHeight {
		t.Fatalf("page height %v too short for the test", page.Height)
	}
	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	if page.bands[0] == nil || page.bands[2] == nil {
		t.Fatalf("bands not recorded: %v", page.bands)
	}
	before := len(page.bands)

	if !doc.ApplyLoadedImage(pic, "new.png") {
		t.Fatal("ApplyLoadedImage = false, want true")
	}
	if srcs := imageSrcs(doc); len(srcs) != 1 || srcs[0] != "new.png" {
		t.Errorf("Src = %v, want [new.png]", srcs)
	}
	if page.bands[0] != nil {
		t.Error("band 0 (holds the image) was kept")
	}
	if page.bands[2] == nil {
		t.Error("band 2 (no image) was dropped")
	}
	if len(page.bands) != before-1 {
		t.Errorf("%d bands left, want %d", len(page.bands), before-1)
	}
}

func TestApplyLoadedImageIneligible(t *testing.T) {
	cases := []struct {
		name  string
		style string
	}{
		{"width only", "width:100pt"},
		{"height only", "height:50pt"},
		{"percent width", "width:50%;height:50pt"},
		{"object-fit contain", "width:100pt;height:50pt;object-fit:contain"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, pic := lazyTestDoc(t, c.style)
			var ops op.Ops
			doc.Pages[0].Draw(&ops, 0, doc.Pages[0].Height)
			bands := len(doc.Pages[0].bands)
			orig := imageSrcs(doc)
			if doc.ApplyLoadedImage(pic, "new.png") {
				t.Fatal("ApplyLoadedImage = true, want false")
			}
			if got := imageSrcs(doc); len(got) != len(orig) || (len(got) > 0 && got[0] != orig[0]) {
				t.Errorf("Src changed: %v -> %v", orig, got)
			}
			if len(doc.Pages[0].bands) != bands {
				t.Error("bands were invalidated")
			}
		})
	}
}

func TestApplyLoadedImageUnknownNode(t *testing.T) {
	doc, _ := lazyTestDoc(t, "width:100pt;height:50pt")
	if doc.ApplyLoadedImage(&dom.Node{Tag: "img"}, "new.png") {
		t.Error("ApplyLoadedImage on an unknown node = true, want false")
	}
}

func TestApplyLoadedImageAttrOnly(t *testing.T) {
	doc, pic := lazyTestDocAttrs(t, `width="100" height="50"`)
	page := doc.Pages[0]
	if page.Height < 3*bandHeight {
		t.Fatalf("page height %v too short for the test", page.Height)
	}
	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	if page.bands[0] == nil || page.bands[2] == nil {
		t.Fatalf("bands not recorded: %v", page.bands)
	}
	before := len(page.bands)

	if !doc.ApplyLoadedImage(pic, "new.png") {
		t.Fatal("ApplyLoadedImage = false, want true")
	}
	if srcs := imageSrcs(doc); len(srcs) != 1 || srcs[0] != "new.png" {
		t.Errorf("Src = %v, want [new.png]", srcs)
	}
	if page.bands[0] != nil {
		t.Error("band 0 (holds the image) was kept")
	}
	if page.bands[2] == nil {
		t.Error("band 2 (no image) was dropped")
	}
	if len(page.bands) != before-1 {
		t.Errorf("%d bands left, want %d", len(page.bands), before-1)
	}
}

// lazyTestDocHTML parses and lays out html and returns the document and its
// <img id="pic"> node, following the same setup as lazyTestDoc.
func lazyTestDocHTML(t *testing.T, html string) (*Document, *dom.Node) {
	t.Helper()
	p, err := ParseFile(writeHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })
	doc := layoutOrSkip(t, NewRenderer(), p)
	var pic *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "img" && n.Attr["id"] == "pic" {
			pic = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(p.Doc.Body)
	if pic == nil {
		t.Fatal("img not found")
	}
	return doc, pic
}

func TestApplyLoadedImageKeepsBackground(t *testing.T) {
	bg := lazyTestPNG(t)
	// flex コンテナ直下の <img> は flexReplaced 経路で自身の background-image も
	// layout.BackgroundImageItem として生成される。
	html := `<html><body style="margin:0"><div style="display:flex">` +
		`<img id="pic" src="` + bg + `" style="width:100pt;height:50pt;background-image:url(` + bg + `)">` +
		`</div><div style="height:1000pt"></div></body></html>`
	doc, pic := lazyTestDocHTML(t, html)

	if srcs := imageSrcs(doc); len(srcs) != 1 || srcs[0] != bg {
		t.Fatalf("ImageItem Src before = %v, want [%s]", srcs, bg)
	}
	if srcs := backgroundImageSrcs(doc); len(srcs) != 1 || srcs[0] != bg {
		t.Fatalf("BackgroundImageItem Src before = %v, want [%s]", srcs, bg)
	}

	if !doc.ApplyLoadedImage(pic, "new.png") {
		t.Fatal("ApplyLoadedImage = false, want true")
	}
	if srcs := imageSrcs(doc); len(srcs) != 1 || srcs[0] != "new.png" {
		t.Errorf("ImageItem Src = %v, want [new.png]", srcs)
	}
	if srcs := backgroundImageSrcs(doc); len(srcs) != 1 || srcs[0] != bg {
		t.Errorf("BackgroundImageItem Src = %v, want [%s]", srcs, bg)
	}
}
