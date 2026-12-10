// Package render draws laid-out pages through the pdf package.
package render

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"path/filepath"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/pdf"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// Image dimension limits; larger images are skipped. Keep in sync with
// internal/layout.
const (
	maxImageDim    = 8192
	maxImagePixels = 33000000
)

// maxImageFileSize caps the size of an image file.
const maxImageFileSize = 64 << 20

// maxTotalImagePixels bounds the decoded pixels of all images in one PDF:
// each image is retained until the PDF is written. A variable so tests can
// lower it.
var maxTotalImagePixels = 100_000_000

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

type renderer struct {
	w *pdf.Writer
	// groupKinds records, for each open ClipItem of the current page,
	// whether it is an opacity group (true) or a clip.
	groupKinds []bool
	fonts      *text.FontSet
	// rootDir confines image files to the outermost document's directory
	// tree; see filex.ReadUnder.
	rootDir string
	// allowExternal lets image files lie outside rootDir.
	allowExternal bool
	// totalPixels is the pixel count of the images added so far.
	totalPixels int
	pdfFont     map[*text.Face]*pdf.Font
	images      map[string]*pdf.Image
	// failed caches image load errors by the same key as images, so a
	// document referencing one unusable image many times cannot make the
	// renderer read and decode it again for every occurrence.
	failed map[string]error
}

// Render writes pages to w as a PDF document. Image files are resolved
// against the directory each ImageItem names (the directory of the document
// that referenced them) and confined to rootDir, the outermost document's
// directory, unless allowExternal is set.
func Render(pages []*layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, w io.Writer) error {
	return RenderDocument(pages, fonts, rootDir, allowExternal, w, Options{})
}

// Options controls PDF document features.
type Options struct {
	Title, Author, Subject, Keywords string
	NoBookmarks                      bool
}

// RenderDocument renders a document with metadata.
func RenderDocument(pages []*layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, w io.Writer, opt Options) error {
	r := &renderer{
		w:             pdf.NewWriter(w),
		fonts:         fonts,
		rootDir:       rootDir,
		allowExternal: allowExternal,
		pdfFont:       map[*text.Face]*pdf.Font{},
		images:        map[string]*pdf.Image{},
	}
	r.w.SetInfo(pdf.Info{Title: opt.Title, Author: opt.Author, Subject: opt.Subject, Keywords: opt.Keywords, Creator: "html2pdf-go", Producer: "html2pdf-go"})
	pdfPages := make([]*pdf.Page, 0, len(pages))
	for _, p := range pages {
		pg := r.w.AddPage(p.Width, p.Height)
		pg.SetScale(p.Scale)
		pdfPages = append(pdfPages, pg)
		r.groupKinds = r.groupKinds[:0]
		for _, it := range p.Items {
			if err := r.item(pg, it); err != nil {
				return err
			}
		}
	}
	addNavigation(r.w, pages, pdfPages, opt.NoBookmarks)
	return r.w.Close()
}

// font returns the PDF font for face, creating it on first use.
func (r *renderer) font(face *text.Face) *pdf.Font {
	f, ok := r.pdfFont[face]
	if !ok {
		f = r.w.NewFont(face)
		r.pdfFont[face] = f
	}
	return f
}

func (r *renderer) item(pg *pdf.Page, it layout.Item) error {
	switch it := it.(type) {
	case layout.TextItem:
		face := it.Face
		if face == nil {
			face = r.fonts.BaseFace(it.Bold, it.Italic)
		}
		pg.SetFillColorAlpha(it.Color.R, it.Color.G, it.Color.B, it.Color.Alpha())
		pg.ShowText(r.font(face), it.Size, it.X, it.Y, it.Text)
		if it.Underline {
			width := face.Measure(it.Text, it.Size)
			thickness := max(it.Size/18, 0.5)
			y := it.Y + it.Size*0.12
			pg.SetStrokeColorAlpha(it.Color.R, it.Color.G, it.Color.B, it.Color.Alpha())
			pg.DrawLine(it.X, y, it.X+width, y, thickness)
		}
		if it.LineThrough {
			width := face.Measure(it.Text, it.Size)
			thickness := max(it.Size/18, 0.5)
			y := it.Y - it.Size*0.35
			pg.SetStrokeColorAlpha(it.Color.R, it.Color.G, it.Color.B, it.Color.Alpha())
			pg.DrawLine(it.X, y, it.X+width, y, thickness)
		}
	case layout.RectItem:
		if it.Fill != nil {
			pg.SetFillColorAlpha(it.Fill.R, it.Fill.G, it.Fill.B, it.Fill.Alpha())
		}
		if it.Stroke != nil {
			pg.SetStrokeColorAlpha(it.Stroke.R, it.Stroke.G, it.Stroke.B, it.Stroke.Alpha())
		}
		rounded := it.RadiusX != [4]float64{} && it.RadiusY != [4]float64{}
		switch {
		case rounded && it.Fill != nil && it.Stroke != nil:
			pg.FillStrokeRoundedRect(it.X, it.Y, it.W, it.H, it.LineWidth, it.RadiusX, it.RadiusY)
		case rounded && it.Fill != nil:
			pg.FillRoundedRect(it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY)
		case rounded && it.Stroke != nil:
			pg.StrokeRoundedRect(it.X, it.Y, it.W, it.H, it.LineWidth, it.RadiusX, it.RadiusY)
		case it.Fill != nil && it.Stroke != nil:
			pg.FillStrokeRect(it.X, it.Y, it.W, it.H, it.LineWidth)
		case it.Fill != nil:
			pg.FillRect(it.X, it.Y, it.W, it.H)
		case it.Stroke != nil:
			pg.StrokeRect(it.X, it.Y, it.W, it.H, it.LineWidth)
		}
	case layout.ClipItem:
		// Clip and group ends are told apart by the stack of starts.
		if it.End {
			if n := len(r.groupKinds); n > 0 {
				group := r.groupKinds[n-1]
				r.groupKinds = r.groupKinds[:n-1]
				if group {
					pg.EndGroup()
					break
				}
			}
			pg.Restore()
		} else if a, ok := it.Group(); ok {
			r.groupKinds = append(r.groupKinds, true)
			pg.BeginGroup(a)
		} else {
			r.groupKinds = append(r.groupKinds, false)
			pg.ClipRect(it.X, it.Y, it.W, it.H)
		}
	case layout.LineItem:
		pg.SetStrokeColorAlpha(it.Color.R, it.Color.G, it.Color.B, it.Color.Alpha())
		pg.DrawStyledLine(it.X1, it.Y1, it.X2, it.Y2, it.LineWidth, it.Style)
	case layout.ImageItem:
		// An unusable image is skipped, matching layout's handling of
		// unreadable images, rather than failing the whole render.
		if img, err := r.image(it.Src, it.Dir); err == nil {
			pg.SetImageOpacity(it.Alpha())
			defer pg.SetImageOpacity(1)
			if it.ClipW > 0 && it.ClipH > 0 {
				pg.ClipRect(it.ClipX, it.ClipY, it.ClipW, it.ClipH)
				pg.DrawImage(img, it.X, it.Y, it.W, it.H)
				pg.Restore()
			} else {
				pg.DrawImage(img, it.X, it.Y, it.W, it.H)
			}
		}
	case layout.BackgroundImageItem:
		if img, err := r.image(it.Src, it.Dir); err == nil {
			pg.SetImageOpacity(it.Alpha())
			defer pg.SetImageOpacity(1)
			pg.DrawBackground(img, it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY,
				it.OriginX, it.OriginY, it.TileW, it.TileH, it.RepeatX, it.RepeatY)
		}
	case layout.GradientItem:
		if img := r.gradientImage(it); img != nil {
			pg.ClipRoundedRect(it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY)
			pg.DrawImage(img, it.GradX, it.GradY, it.GradW, it.GradH)
			pg.Restore()
		}
	}
	return nil
}

// gradientImage rasterizes the gradient area (2px/pt, each side capped at
// 1024px) and registers it as a PDF image. A box split across pages yields
// one item per page with the same gradient area, so the image is cached by
// the area's geometry and stops (not by the per-page clip or offset).
func (r *renderer) gradientImage(it layout.GradientItem) *pdf.Image {
	key := fmt.Sprintf("\x00gradient\x00%v\x00%v\x00%v\x00%v\x00%v\x00%v", it.GradW, it.GradH, it.VX, it.VY, it.LineLen, it.Stops)
	if img, ok := r.images[key]; ok {
		return img
	}
	bm := it.Bitmap(2, 1024)
	if bm == nil {
		return nil
	}
	n := bm.Bounds().Dx() * bm.Bounds().Dy()
	if r.totalPixels+n > maxTotalImagePixels {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, bm); err != nil {
		return nil
	}
	img, err := r.w.AddPNGImage(buf.Bytes())
	if err != nil {
		return nil
	}
	r.totalPixels += n
	r.images[key] = img
	return img
}

// image loads src (a file path resolved against dir, or a data: URI) and
// registers it with the PDF writer. Both successes and failures are
// cached: each distinct image is loaded at most once per document.
func (r *renderer) image(src, dir string) (*pdf.Image, error) {
	// A data URI is the same image wherever it appears; a file depends on
	// the directory.
	key := src
	if len(src) < 5 || !strings.EqualFold(src[:5], "data:") {
		key = dir + "\x00" + src
	}
	if img, ok := r.images[key]; ok {
		return img, nil
	}
	if err, ok := r.failed[key]; ok {
		return nil, err
	}
	img, err := r.loadImage(src, dir, key)
	if err != nil {
		if r.failed == nil {
			r.failed = map[string]error{}
		}
		r.failed[key] = err
		return nil, err
	}
	return img, nil
}

func (r *renderer) loadImage(src, dir, key string) (*pdf.Image, error) {
	data, isData, err := datauri.Decode(src)
	label := src
	if isData {
		label = "data URI"
	} else {
		p := src
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		data, err = filex.ReadUnder(r.rootDir, p, maxImageFileSize, r.allowExternal)
	}
	if err != nil {
		return nil, fmt.Errorf("render: read image: %w", err)
	}
	cw, ch, cerr := svgimg.ConfigOfErr(data)
	if cerr != nil {
		return nil, fmt.Errorf("render: decode image %s: %w", label, cerr)
	}
	cfg := image.Config{Width: cw, Height: ch}
	if cfg.Width > maxImageDim || cfg.Height > maxImageDim ||
		cfg.Width*cfg.Height > maxImagePixels {
		return nil, fmt.Errorf("render: image %s too large (%dx%d)", label, cfg.Width, cfg.Height)
	}
	if r.totalPixels+cfg.Width*cfg.Height > maxTotalImagePixels {
		return nil, fmt.Errorf("render: image %s exceeds the total image budget of %d pixels", label, maxTotalImagePixels)
	}
	if !bytes.HasPrefix(data, pngSignature) {
		decoded, err := svgimg.DecodeOf(data)
		if err != nil {
			return nil, fmt.Errorf("render: decode image %s: %w", label, err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, decoded); err != nil {
			return nil, fmt.Errorf("render: re-encode image %s: %w", label, err)
		}
		data = buf.Bytes()
	}
	img, err := r.w.AddPNGImage(data)
	if err != nil {
		return nil, err
	}
	r.totalPixels += cfg.Width * cfg.Height
	r.images[key] = img
	return img, nil
}
