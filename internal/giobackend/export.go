package giobackend

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/kujirahand/html2pdf-go/internal/raster"
	"github.com/kujirahand/html2pdf-go/internal/render"
	"github.com/kujirahand/html2pdf-go/internal/text"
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
