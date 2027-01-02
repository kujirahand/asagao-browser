package layout

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/text"
)

const (
	// maxFrameFileSize caps the size of a frame document file.
	maxFrameFileSize = 32 << 20
	// maxFrameDepth limits frameset nesting, which also stops a frame that
	// refers back to its own document.
	maxFrameDepth = 8
	// maxTracks limits the number of rows or columns of a frameset.
	maxTracks = 100
	// maxFrames limits the frame documents (frames, iframes and srcdocs) laid
	// out in one conversion.
	maxFrames = 1000
)

// layoutFrameset lays out a frameset document as one page. opt is already
// in virtual (unscaled) units; scale is the factor Layout divided it by.
func layoutFrameset(fs *dom.Node, fonts *text.FontSet, opt Options, scale float64) (*Page, error) {
	if opt.depth >= maxFrameDepth {
		return nil, fmt.Errorf("layout: frames nested more than %d levels deep", maxFrameDepth)
	}
	page := &Page{Width: opt.PageWidth, Height: opt.PageHeight}
	areaW := opt.PageWidth - opt.MarginLeft - opt.MarginRight
	areaH := opt.PageHeight - opt.MarginTop - opt.MarginBottom
	if err := layoutFramesetIn(page, fs, fonts, opt, scale, opt.MarginLeft, opt.MarginTop, areaW, areaH); err != nil {
		return nil, err
	}
	return page, nil
}

// layoutFramesetIn splits the w x h rectangle at (x, y) into the rows and
// cols of fs and appends the cells to page. A nested <frameset> takes one
// cell and is split again within it. opt.depth is the nesting level of fs.
func layoutFramesetIn(page *Page, fs *dom.Node, fonts *text.FontSet, opt Options, scale, x0, y0, w, h float64) error {
	if opt.depth >= maxFrameDepth {
		return fmt.Errorf("layout: frames nested more than %d levels deep", maxFrameDepth)
	}
	cols := frameTracks(fs.Attr["cols"], w)
	rows := frameTracks(fs.Attr["rows"], h)
	cells := frameCells(fs)

	y := y0
	for r, rh := range rows {
		x := x0
		for c, cw := range cols {
			if i := r*len(cols) + c; i < len(cells) && cw > 0 && rh > 0 {
				cell := cells[i]
				if cell.Tag == "frameset" {
					sub := opt
					sub.depth = opt.depth + 1
					if err := layoutFramesetIn(page, cell, fonts, sub, scale, x, y, cw, rh); err != nil {
						return err
					}
				} else {
					fp, err := layoutFrame(cell, fonts, opt, scale, cw, rh)
					if err != nil {
						return err
					}
					if fp != nil {
						page.Items = append(page.Items, ClipItem{X: x, Y: y, W: cw, H: rh})
						for _, it := range fp.Items {
							page.Items = append(page.Items, translate(it, x, y))
						}
						page.Items = append(page.Items, ClipItem{End: true})
						links, targets := frameNav(fp, x, y, cw, rh)
						page.Links = append(page.Links, links...)
						page.Targets = append(page.Targets, targets...)
						for _, c := range fp.Controls {
							if c.Kind == "hidden" {
								continue
							}
							c.X += x
							c.Y += y
							page.Controls = append(page.Controls, c)
						}
					}
				}
			}
			x += cw
		}
		y += rh
	}
	return nil
}

// layoutFrame lays out the document a frame refers to in a w x h cell (in
// virtual units) and returns its first page. It returns nil for an empty
// cell: no src, or a src that is a URL rather than a file path.
func layoutFrame(frame *dom.Node, fonts *text.FontSet, opt Options, scale, w, h float64) (*Page, error) {
	src := strings.TrimSpace(frame.Attr["src"])
	if src == "" || css.IsURL(src) || filex.IsNetworkPath(src) {
		return nil, nil
	}
	p := src
	if !filepath.IsAbs(p) {
		p = filepath.Join(opt.BaseDir, p)
	}
	root := opt.RootDir
	if root == "" {
		root = opt.BaseDir
	}
	data, err := filex.ReadUnder(root, p, maxFrameFileSize, opt.AllowExternalFiles)
	if err != nil {
		// A missing or unreadable frame document leaves that frame
		// empty; it must not fail the whole page.
		opt.Warn.Add("frame", src, "unreadable frame document: "+src)
		return nil, nil
	}
	return layoutFrameDoc(string(data), filepath.Dir(p), fonts, opt, scale, w, h)
}

// layoutFrameDoc lays out the HTML source of a frame document, whose
// relative references resolve against dir, in a w x h box and returns its
// first page (items, links and targets in frame coordinates).
func layoutFrameDoc(src, dir string, fonts *text.FontSet, opt Options, scale, w, h float64) (*Page, error) {
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		return nil, err
	}
	return LayoutFrameTree(doc, dir, fonts, opt, scale, w, h)
}

// LayoutFrameTree is layoutFrameDoc over an already parsed document:
// the tree is laid out as it stands, so a host that runs the frame's
// scripts itself (Options.FramePage) can have layout draw the live
// tree instead of a re-parse of its serialization.
func LayoutFrameTree(doc *dom.Document, dir string, fonts *text.FontSet, opt Options, scale, w, h float64) (*Page, error) {
	if opt.frames == nil {
		opt.frames = new(int)
	}
	if *opt.frames++; *opt.frames > maxFrames {
		return nil, fmt.Errorf("layout: more than %d frame documents", maxFrames)
	}
	css.WarnRemoteSheets(doc, opt.Warn)
	sheets, err := css.ResolveSheets(doc, dir, opt.RootDir, opt.AllowExternalFiles)
	if err != nil {
		return nil, err
	}
	mediaType := "print"
	if opt.Continuous {
		mediaType = "screen"
	}
	// The media size is the frame's layout viewport in CSS pixels:
	// Layout divides the page size by scale, so the media features
	// must be evaluated against the same scaled size.
	frameStyles := css.ComputeStylesOpts(doc, sheets, opt.Warn, css.ComputeOptions{
		Scripting: doc.ScriptingEnabled,
		Zoom:      opt.Zoom,
		Media: css.Media{
			Type: mediaType, Width: w / 0.75 / scale, Height: h / 0.75 / scale,
		}})
	pages, err := Layout(doc, frameStyles, fonts, Options{
		// Layout divides the page size by scale again, giving a virtual
		// page of exactly the cell size.
		Warn:       opt.Warn,
		PageWidth:  w * scale,
		PageHeight: h * scale,
		BaseDir:    dir,
		RootDir:    opt.RootDir,
		Scale:      scale,
		Zoom:       opt.Zoom,

		AllowExternalFiles: opt.AllowExternalFiles,
		ColorEmoji:         opt.ColorEmoji,
		FramePage:          opt.FramePage,
		depth:              opt.depth + 1,
		frames:             opt.frames,
		work:               opt.work,
		imgDecode:          opt.imgDecode,
		fontFiles:          opt.fontFiles,
	})
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return &Page{Items: []Item{}}, nil
	}
	return pages[0], nil
}

// frameNav translates the links and targets of frame page fp into the
// coordinates of the containing document, given the frame content box origin
// (x0, y0) and size w x h. Navigation outside the box is dropped, as the
// drawing there is clipped.
func frameNav(fp *Page, x0, y0, w, h float64) ([]Link, []Target) {
	var links []Link
	for _, lk := range fp.Links {
		ix0, iy0 := max(lk.X, 0), max(lk.Y, 0)
		ix1, iy1 := min(lk.X+lk.W, w), min(lk.Y+lk.H, h)
		if ix1 <= ix0 || iy1 <= iy0 {
			continue
		}
		links = append(links, Link{Href: lk.Href, X: x0 + ix0, Y: y0 + iy0, W: ix1 - ix0, H: iy1 - iy0, Node: lk.Node})
	}
	var targets []Target
	for _, t := range fp.Targets {
		if t.X < 0 || t.X > w || t.Y < 0 || t.Y > h {
			continue
		}
		t.X += x0
		t.Y += y0
		targets = append(targets, t)
	}
	return links, targets
}

// iframePage lays out the document an <iframe> shows in a w x h content box
// (in virtual units) and returns its first page. srcdoc takes precedence over
// src. It returns nil for an empty box: no src, or a src that is a URL rather
// than a file path. Frames share the nesting limit of framesets.
// The second result reports whether the page came from the live
// hook (Options.FramePage): only a live page's controls may join
// the containing page, since their nodes belong to a tree that
// outlives the layout. A static page (srcdoc, a file) is re-parsed
// by the next layout, so its controls would point at dead nodes.
func (l *layouter) iframePage(n *dom.Node, w, h float64) (*Page, bool, error) {
	if l.opt.depth >= maxFrameDepth {
		return nil, false, fmt.Errorf("layout: frames nested more than %d levels deep", maxFrameDepth)
	}
	scale := l.opt.Scale
	if scale <= 0 {
		scale = 1
	}
	if l.opt.FramePage != nil {
		// A host with a live document for this frame (its scripts
		// already ran there) wins over the static sources below.
		if fp, err := l.opt.FramePage(n, l.fonts, l.opt, w, h); err != nil || fp != nil {
			return fp, fp != nil, err
		}
	}
	if srcdoc, ok := n.Attr["srcdoc"]; ok {
		fp, err := layoutFrameDoc(srcdoc, l.opt.BaseDir, l.fonts, l.opt, scale, w, h)
		return fp, false, err
	}
	fp, err := layoutFrame(n, l.fonts, l.opt, scale, w, h)
	return fp, false, err
}

// frameCells returns the direct <frame> and <frameset> children of fs in
// document order. A nested frameset is one cell, not flattened.
func frameCells(fs *dom.Node) []*dom.Node {
	var out []*dom.Node
	for _, c := range fs.Children {
		if c.Tag == "frame" || c.Tag == "frameset" {
			out = append(out, c)
		}
	}
	return out
}

// frameTracks resolves a rows or cols attribute into track sizes that fill
// total. Each comma-separated token is pixels (scaled by 0.75), a percentage
// of total, or a relative length such as "*" or "2*" that shares what the
// other tokens leave. If the pixel and percentage tracks exceed total they
// all shrink in proportion to fill it and relative tracks get 0. A missing
// attribute means a single "100%" track.
func frameTracks(attr string, total float64) []float64 {
	if strings.TrimSpace(attr) == "" {
		attr = "100%"
	}
	toks := strings.Split(attr, ",")
	if len(toks) > maxTracks {
		toks = toks[:maxTracks]
	}
	sizes := make([]float64, len(toks))
	weights := make([]float64, len(toks))
	var used, wsum float64
	for i, t := range toks {
		t = strings.ToLower(strings.TrimSpace(t))
		switch {
		case strings.HasSuffix(t, "*"):
			wt := 1.0
			if v, ok := parseNumber(strings.TrimSuffix(t, "*")); ok && v > 0 {
				wt = v
			}
			weights[i] = wt
			wsum += wt
		case strings.HasSuffix(t, "%"):
			v, _ := parseNumber(strings.TrimSuffix(t, "%"))
			sizes[i] = total * v / 100
		default:
			v, _ := parseNumber(strings.TrimSuffix(t, "px"))
			sizes[i] = v * 0.75
		}
		sizes[i] = max(sizes[i], 0)
		used += sizes[i]
	}
	if used > total {
		for i := range sizes {
			sizes[i] = sizes[i] * total / used
		}
		return sizes
	}
	if wsum > 0 {
		rest := total - used
		for i, wt := range weights {
			if wt > 0 {
				sizes[i] = rest * wt / wsum
			}
		}
	}
	return sizes
}

// parseNumber parses a finite decimal number.
func parseNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// setItemPin returns the item with its Pin replaced. Frame content
// takes the frame element's own pin (see translate).
func setItemPin(it Item, pin *Pin) Item {
	switch it := it.(type) {
	case TextItem:
		it.Pin = pin
		return it
	case RectItem:
		it.Pin = pin
		return it
	case LineItem:
		it.Pin = pin
		return it
	case ImageItem:
		it.Pin = pin
		return it
	case BackgroundImageItem:
		it.Pin = pin
		return it
	case GradientItem:
		it.Pin = pin
		return it
	case ClipItem:
		it.Pin = pin
		return it
	}
	return it
}

// translate moves an item by (dx, dy). A frame's content scrolls
// with the frame, so any Pin of the frame document is dropped.
func translate(it Item, dx, dy float64) Item {
	switch it := it.(type) {
	case TextItem:
		it.Pin = nil
		it.X += dx
		it.Y += dy
		return it
	case RectItem:
		it.Pin = nil
		it.X += dx
		it.Y += dy
		return it
	case LineItem:
		it.Pin = nil
		it.X1 += dx
		it.X2 += dx
		it.Y1 += dy
		it.Y2 += dy
		return it
	case ImageItem:
		it.Pin = nil
		it.X += dx
		it.Y += dy
		it.ClipX += dx
		it.ClipY += dy
		return it
	case BackgroundImageItem:
		it.Pin = nil
		it.X += dx
		it.Y += dy
		it.OriginX += dx
		it.OriginY += dy
		return it
	case GradientItem:
		it.Pin = nil
		it.X += dx
		it.Y += dy
		it.GradX += dx
		it.GradY += dy
		return it
	case ClipItem:
		it.Pin = nil
		it.X += dx
		it.Y += dy
		return it
	}
	return it
}
