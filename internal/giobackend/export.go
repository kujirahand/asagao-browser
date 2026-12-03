package giobackend

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/raster"
	"github.com/kujirahand/asagao-browser/internal/render"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// Export renders the current DOM on A4 pages. PDF returns one file and
// PNG returns one file per page, in document order.
func (r *Renderer) Export(p *Parsed, format string) ([][]byte, error) {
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
