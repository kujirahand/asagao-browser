package giobackend

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"unicode"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/raster"
	"github.com/kujirahand/asagao-browser/internal/render"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// Export renders the current DOM on A4 pages (or extracts plain text for
// "txt"). PDF and txt return one file and PNG returns one file per page,
// in document order.
func (r *Renderer) Export(p *Parsed, format string) ([][]byte, error) {
	if format == "txt" {
		var files [][]byte
		p.Session.Sync(func() {
			files = [][]byte{[]byte(extractPlainText(p.Doc))}
		})
		return files, nil
	}
	fonts, err := r.fontSet()
	if err != nil {
		return nil, err
	}
	var files [][]byte
	p.Session.Sync(func() {
		files, err = exportPage(p, fonts, format)
	})
	return files, err
}

// LayoutPages lays out p's current DOM as one continuous page (the same
// layout the viewer shows) and returns the laid-out pages, for callers that
// want the drawing items themselves rather than an encoded file.
//
// The layout reads the DOM, so call it inside p.Session.Sync: that keeps a
// script job from changing the tree while it is being read.
func (r *Renderer) LayoutPages(p *Parsed) ([]*layout.Page, error) {
	fonts, err := r.fontSet()
	if err != nil {
		return nil, err
	}
	pages, _, err := layoutPage(p.Doc, p.BaseDir, fonts, true)
	return pages, err
}

// LayoutBoxes lays out p's current DOM as one continuous page and returns
// every element's border box (points, page coordinates), for callers that
// want element geometry rather than drawing items. Like LayoutPages, call it
// inside p.Session.Sync.
func (r *Renderer) LayoutBoxes(p *Parsed) (map[*dom.Node]layout.BoxGeometry, error) {
	fonts, err := r.fontSet()
	if err != nil {
		return nil, err
	}
	boxes := make(map[*dom.Node]layout.BoxGeometry)
	if _, _, err := layoutPageWithBoxes(p.Doc, p.BaseDir, fonts, true, p.Viewport(), boxes, p.framePage()); err != nil {
		return nil, err
	}
	return boxes, nil
}

// LayoutPagesBanded is LayoutPages with the continuous page split
// into bands of at most maxHeight points (see layoutPageBanded), for
// raster output whose per-page bitmap is size-limited (Issue #356).
// Like LayoutPages, call it inside p.Session.Sync.
func (r *Renderer) LayoutPagesBanded(p *Parsed, maxHeight float64) ([]*layout.Page, error) {
	fonts, err := r.fontSet()
	if err != nil {
		return nil, err
	}
	pages, _, err := layoutPageBanded(p.Doc, p.BaseDir, fonts, true, Viewport{}, nil, maxHeight, p.framePage())
	return pages, err
}

// Fonts returns the renderer's font set, loading it on first use. Callers
// that draw the pages from LayoutPages (png, svg) need the same set.
func (r *Renderer) Fonts() (*text.FontSet, error) { return r.fontSet() }

func exportPage(p *Parsed, fonts *text.FontSet, format string) ([][]byte, error) {
	pages, _, err := layoutPage(p.Doc, p.BaseDir, fonts, false)
	if err != nil {
		return nil, err
	}
	switch format {
	case "pdf":
		var buf bytes.Buffer
		opt := render.Options{Title: p.Doc.Title, Author: p.Doc.Author, Subject: p.Doc.Subject, Keywords: p.Doc.Keywords}
		if err := render.RenderDocument(pages, fonts, p.BaseDir, false, &buf, opt); err != nil {
			return nil, err
		}
		return [][]byte{buf.Bytes()}, nil
	case "png":
		var files [][]byte
		err := raster.RenderEach(pages, fonts, p.BaseDir, false, 2, func(img *image.NRGBA) error {
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				return err
			}
			files = append(files, buf.Bytes())
			return nil
		})
		if err != nil {
			return nil, err
		}
		return files, nil
	default:
		return nil, fmt.Errorf("unknown export format %q", format)
	}
}

func isPlainTextBlock(tag string) bool {
	switch tag {
	case "address", "article", "aside", "blockquote", "dd", "details", "dialog",
		"div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form",
		"h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup", "hr", "li",
		"main", "nav", "ol", "p", "pre", "section", "summary", "table",
		"tbody", "tfoot", "thead", "tr", "ul":
		return true
	}
	return false
}

// extractPlainText converts doc's body DOM into readable plain text.
func extractPlainText(doc *dom.Document) string {
	if doc == nil || doc.Body == nil {
		return ""
	}
	var b strings.Builder
	atLineStart := true
	pendingSpace := false

	writeNewline := func() {
		pendingSpace = false
		if b.Len() == 0 {
			return
		}
		if !atLineStart {
			b.WriteByte('\n')
			atLineStart = true
		}
	}

	var walk func(n *dom.Node, inPre bool)
	walk = func(n *dom.Node, inPre bool) {
		if n == nil {
			return
		}
		if n.IsText() {
			if inPre {
				if pendingSpace && !atLineStart {
					b.WriteByte(' ')
					pendingSpace = false
				}
				b.WriteString(n.Text)
				if n.Text != "" {
					atLineStart = strings.HasSuffix(n.Text, "\n")
				}
				return
			}
			for _, r := range n.Text {
				if unicode.IsSpace(r) {
					if !atLineStart {
						pendingSpace = true
					}
					continue
				}
				if pendingSpace {
					b.WriteByte(' ')
					pendingSpace = false
				}
				b.WriteRune(r)
				atLineStart = false
			}
			return
		}
		if _, hidden := n.Attr["hidden"]; hidden {
			return
		}
		switch n.Tag {
		case "script", "style", "head", "title", "template":
			return
		case "br":
			pendingSpace = false
			b.WriteByte('\n')
			atLineStart = true
			return
		}
		block := isPlainTextBlock(n.Tag)
		if block {
			writeNewline()
		}
		childPre := inPre || n.Tag == "pre"
		for _, c := range n.Children {
			walk(c, childPre)
		}
		if n.Tag == "td" || n.Tag == "th" {
			if !atLineStart {
				pendingSpace = false
				b.WriteByte('\t')
			}
		} else if block {
			writeNewline()
		}
	}

	walk(doc.Body, false)
	lines := strings.Split(b.String(), "\n")
	out := make([]string, 0, len(lines))
	blankRun := 0
	for _, line := range lines {
		trimmed := strings.TrimRight(line, " \t\r")
		if trimmed == "" {
			if len(out) == 0 || blankRun >= 1 {
				continue
			}
			blankRun++
			out = append(out, "")
			continue
		}
		blankRun = 0
		out = append(out, trimmed)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}
