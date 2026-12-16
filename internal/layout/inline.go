package layout

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// Image dimension limits; larger images are treated as unreadable so a
// hostile file cannot exhaust memory. Keep in sync with internal/render.
const (
	maxImageDim    = 8192
	maxImagePixels = 33000000
)

// maxLayoutImageDecodePixels bounds the total pixels fully decoded in the
// layout stage in one conversion. Layout only fully decodes an image to
// validate it for warnings (see loadImage); without a total budget, a
// document referencing many large images could make that validation cost
// unbounded CPU and transient memory, even though the render stage caps
// its own total at maxTotalImagePixels. A variable so tests can lower it.
var maxLayoutImageDecodePixels = 100_000_000

// maxSVGFileBytes bounds how much of an SVG file layout reads to
// size it (renderers cap image files at 64 MiB the same way). A
// var so tests can shrink it.
var maxSVGFileBytes = 64 << 20

// tryDecodeBudget charges pixels against the shared full-decode budget
// (Options.imgDecode) and reports whether a full decode of that many
// pixels may proceed. When it returns false the caller skips the decode:
// the image's dimensions are already known to be usable, so a skip is not
// a decode failure (no "unusable image" warning), but the caller reports
// the skip itself so it is not silent.
// decodeOfProfiled is svgimg.DecodeOf with its time charged to the
// image sub phase of load profiling (Issue #627). When no recorder is
// active it is exactly svgimg.DecodeOf, with no clock read.
func decodeOfProfiled(data []byte) (image.Image, error) {
	rec := loadprofile.Active()
	if rec == nil {
		return svgimg.DecodeOf(data)
	}
	start := time.Now()
	img, err := svgimg.DecodeOf(data)
	rec.AddSub(loadprofile.PhaseImage, time.Since(start))
	return img, err
}

// decodeProfiled is image.Decode with its time charged the same way.
func decodeProfiled(r io.Reader) (image.Image, string, error) {
	rec := loadprofile.Active()
	if rec == nil {
		return image.Decode(r)
	}
	start := time.Now()
	img, format, err := image.Decode(r)
	rec.AddSub(loadprofile.PhaseImage, time.Since(start))
	return img, format, err
}

func (l *layouter) tryDecodeBudget(pixels int) bool {
	if l.opt.imgDecode == nil {
		l.opt.imgDecode = new(int)
	}
	if pixels > maxLayoutImageDecodePixels-*l.opt.imgDecode {
		return false
	}
	*l.opt.imgDecode += pixels
	return true
}

const (
	nbsp    = ' '
	objChar = '￼' // stands in for an inline image in a run
)

type segKind int

const (
	segText segKind = iota
	segBr           // forced line break
	segWbr          // zero-width optional line break
	segSoft         // end of paragraph only if one is open (block inside inline)
	segImg
	segCtrl   // form control drawn as an inline replaced element (seg.node)
	segRuby   // a <ruby> element (seg.ruby holds its base and annotation)
	segMarker // an inside list marker (shape or image)
	segBox    // atomic inline-level box, seg.node holds the element
)

// seg is a piece of inline content.
type seg struct {
	kind segKind
	text string // character data, or the src of an image
	st   *css.Style
	// bg is the background color of the innermost inline ancestor that has
	// one, or nil. background-color is not inherited by the cascade, so
	// collect tracks it separately for the inline background painting.
	bg *css.Color
	// bgGrad is the background gradient of the same inline ancestor
	// that provided bg (Issue #354), painted over the color by line();
	// bgSt is that ancestor's style, which carries the gradient's
	// geometry inputs. Both are nil when the ancestor sets no gradient.
	bgGrad   *css.Gradient
	bgSt     *css.Style
	bgNode   *dom.Node
	href     string
	linkNode *dom.Node
	id       string
	node     *dom.Node // the control for segCtrl
	label    *dom.Node // the <label> a segText sits in, or nil
	src      *dom.Node // the text node of a segText, or the element of a segImg
	// shift is the baseline shift from vertical-align on the element and
	// its ancestors, in points: positive raises the content.
	shift float64
	// valign is a vertical-align keyword that line() resolves
	// (top, bottom, middle, text-top or text-bottom) when the content
	// sits in such an inline box. Empty otherwise. vaAsc, vaDesc and
	// vaFs are the parent font's metrics at the element that set
	// valign, the reference for middle, text-top and text-bottom.
	valign string
	vaAsc  float64
	vaDesc float64
	vaFs   float64
	// ruby holds the base and annotation segments of a segRuby.
	ruby   *rubyParts
	marker *marker
}

// rubyParts is the collected content of one <ruby> element: a list of
// base/annotation segment pairs (Issue #185). A plain
// <ruby>base<rt>anno</ruby> yields one pair; <rb> segmentation,
// interleaved base/<rt> runs, and an <rbc>/<rtc> pair yield one pair
// per segment, each annotation centered over its own base segment.
// <rp> fallback parentheses are dropped (this engine renders ruby).
type rubyParts struct {
	pairs []rubyPair
}

// rubyPair is one base segment and the annotation belonging to it.
// Either side may be empty (a base without an annotation, or an
// annotation whose base segment is missing).
type rubyPair struct {
	base, anno []seg
}

// rubyBox is a measured ruby unit, laid out as one unbreakable cell:
// each segment's annotation sits above its base segment, both
// centered on the wider of the two, and the segments sit side by
// side sharing one annotation baseline.
type rubyBox struct {
	segs     []rubySegBox
	w        float64 // sum of the segment widths
	asc      float64 // base ascent + the annotation's line height
	desc     float64 // base descent
	baseAsc  float64 // ascent of the base text alone (max over segments)
	annoDesc float64 // descent of the annotation text alone (max over segments)
}

// rubySegBox is one measured base/annotation segment of a rubyBox.
type rubySegBox struct {
	base, anno []cellr
	baseW      float64
	annoW      float64
	w          float64 // max(baseW, annoW)
}

type imgBox struct {
	path string
	dir  string // directory path resolves against (the layouter's BaseDir)
	w, h float64

	fit    string     // object-fit keyword; "" or "fill" stretches to the box
	posX   css.Length // object-position
	posY   css.Length
	iw, ih float64 // intrinsic size in points; zero means unknown (treated as fill)
	fs     float64 // font size in points, for resolving posX/posY lengths
	rootFS float64 // root font size in points, for resolving rem in posX/posY lengths
}

// primAt builds the pImage prim for b with its top-left at (x, y).
func (b *imgBox) primAt(x, y float64, from *dom.Node) prim {
	return prim{kind: pImage, x: x, y: y, w: b.w, h: b.h, src: b.path, dir: b.dir, from: from,
		ofit: b.fit, oposX: b.posX, oposY: b.posY, oiw: b.iw, oih: b.ih, ofs: b.fs, orootFS: b.rootFS}
}

type imgInfo struct {
	w, h int
	ok   bool
}

type cellr struct {
	r          rune
	st         *css.Style
	img        *imgBox
	imgMetrics boxm
	ctrl       *ctrlBox
	ruby       *rubyBox
	abox       *atomicBox
	marker     *marker
	bg         *css.Color // inline background from seg, nil for none
	bgGrad     *css.Gradient
	bgSt       *css.Style
	bgNode     *dom.Node
	href       string
	linkNode   *dom.Node
	id         string
	label      *dom.Node // the <label> a text cell sits in, or nil
	src        *dom.Node // text node or image element the cell came from
	shift      float64   // baseline shift from vertical-align; positive raises
	valign     string    // keyword line() resolves (top, bottom, middle, text-top, text-bottom)
	vaAsc      float64   // parent ascent at the vertical-align element
	vaDesc     float64   // parent descent at the vertical-align element
	vaFs       float64   // parent font size at the vertical-align element
}

// labelOf returns the nearest <label> ancestor of n, or nil.
func labelOf(n *dom.Node) *dom.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Tag == "label" {
			return p
		}
	}
	return nil
}

// quoteDepth returns the number of <q> ancestors enclosing n.
func quoteDepth(n *dom.Node) int {
	d := 0
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Tag == "q" {
			d++
		}
	}
	return d
}

// quoteMarks returns the opening and closing quotation marks for a <q>
// element at the given nesting depth (0 for outermost). Matches the HTML
// UA default quotes ('\201c' '\201d' '\2018' '\2019'); deeper levels
// repeat the innermost pair per CSS Generated Content.
func quoteMarks(depth int) (open, close string) {
	if depth == 0 {
		return "\u201c", "\u201d"
	}
	return "\u2018", "\u2019"
}

type para struct {
	cells []cellr
	endSt *css.Style // style used for the height of an empty line
}

// collect appends the inline content of n to out.
func (l *layouter) collect(n *dom.Node, out *[]seg) {
	var pst *css.Style
	if n.Parent != nil {
		pst = l.styles.Style(n.Parent)
	}
	l.collectBg(n, out, nil, nil, nil, nil, "", nil, "", 0, "", 0, 0, 0, pst)
}

// collectBg is collect with the inline context in effect at n: the
// background color of the nearest inline ancestor that sets one, the
// link being built, the baseline shift from vertical-align on the
// element and its ancestors, the top/bottom alignment in effect, and
// the style of n's parent (the reference for middle, text-top and
// text-bottom). A block-level element's own background is painted by
// the block code, so it does not become the inline background of its
// children.
func (l *layouter) collectBg(n *dom.Node, out *[]seg, bg *css.Color, bgGrad *css.Gradient, bgSt *css.Style, bgNode *dom.Node, href string, linkNode *dom.Node, id string, shift float64, valign string, vaAsc, vaDesc, vaFs float64, pst *css.Style) {
	if n.IsText() {
		if l.pendingID != "" && strings.TrimSpace(n.Text) != "" {
			// An empty anchor such as <a id="x"></a> has no glyphs of its
			// own; its target is the next visible text.
			if id == "" {
				id = l.pendingID
			}
			l.pendingID = ""
		}
		*out = append(*out, seg{kind: segText, text: n.Text, st: l.styles.Style(n), bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: id, label: labelOf(n), src: n, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs})
		return
	}
	st := l.styles.Style(n)
	if st.Display == "none" || isFloated(n, st) {
		return // a floated box is laid out by placeFloat, not in the line
	}
	if st.Position == "absolute" || st.Position == "fixed" {
		return // out of flow: extractInlineAbsolutes defers it to its
		// containing block; it takes no space in the line
	}
	inlineLevel := !isBlockLevel(st.Display) || st.Display == "inline-flex"
	if inlineLevel {
		anchor := n.Attr["id"]
		if anchor == "" && n.Tag == "a" {
			anchor = n.Attr["name"]
		}
		if anchor != "" {
			id = anchor
			if len(l.styles.LayoutChildren(n)) == 0 && l.pendingID == "" {
				l.pendingID = anchor
			}
		}
	}
	if n.Tag == "a" {
		href = n.Attr["href"]
		linkNode = n
	}
	if inlineLevel {
		d, va := l.verticalAlign(st, pst)
		shift += d
		if va != "" {
			valign = va
			// Snapshot the parent font: middle, text-top and
			// text-bottom are resolved by line() against it, using
			// each cell's own box extent (so images and controls
			// align by their height, not by text metrics).
			ref := pst
			if ref == nil {
				ref = st
			}
			vaAsc, vaDesc = l.metrics(ref)
			vaFs = ref.FontSize.Value
		}
	}
	switch n.Tag {
	case "br":
		*out = append(*out, seg{kind: segBr, st: st})
		return
	case "wbr":
		*out = append(*out, seg{kind: segWbr, st: st})
		return
	case "ruby":
		if st.BackgroundGradient != nil {
			bg, bgGrad, bgSt, bgNode = st.BackgroundColor, st.BackgroundGradient, st, n
		} else if st.BackgroundColor != nil {
			bg, bgGrad, bgSt, bgNode = st.BackgroundColor, nil, nil, n
		}
		*out = append(*out, seg{kind: segRuby, st: st, bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: id, src: n, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs,
			ruby: l.collectRuby(n, st, bg, bgGrad, bgSt, bgNode, href, linkNode, id, 0)})
		return
	case "img", "canvas", "svg":
		block := isBlockLevel(st.Display)
		if block {
			*out = append(*out, seg{kind: segSoft, st: st})
		}
		*out = append(*out, seg{kind: segImg, text: n.Attr["src"], st: st, bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: id, src: n, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs})
		if block {
			*out = append(*out, seg{kind: segSoft, st: st})
		}
		return
	case "input", "select", "textarea", "button", "progress", "meter":
		if n.Tag == "input" && strings.ToLower(strings.TrimSpace(n.Attr["type"])) == "hidden" {
			return
		}
		block := isBlockLevel(st.Display)
		if block {
			*out = append(*out, seg{kind: segSoft, st: st})
		}
		*out = append(*out, seg{kind: segCtrl, node: n, st: st, bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: id, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs})
		if block {
			*out = append(*out, seg{kind: segSoft, st: st})
		}
		return
	case "iframe":
		// Only a block-level iframe is drawn (see flow); its fallback
		// content is never shown.
		return
	}
	if inlineBlockAtomic(n, st, l.styles) || inlineBlockMaskBox(n, st) ||
		inlineBlockContainerBox(n, st) || inlineBlockSizedBox(n, st) {
		*out = append(*out, seg{kind: segBox, node: n, st: st, bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: id, src: n, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs})
		return
	}
	if st.Display == "inline-flex" {
		*out = append(*out, seg{kind: segBox, node: n, st: st, bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: id, src: n, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs})
		return
	}
	block := isBlockLevel(st.Display)
	if block {
		*out = append(*out, seg{kind: segSoft, st: st})
	} else if st.BackgroundGradient != nil {
		// The innermost inline background wins as a whole: a gradient
		// replaces any inherited paint, over this element's own color.
		bg, bgGrad, bgSt, bgNode = st.BackgroundColor, st.BackgroundGradient, st, n
	} else if st.BackgroundColor != nil {
		bg, bgGrad, bgSt, bgNode = st.BackgroundColor, nil, nil, n
	}
	var closeQ string
	if n.Tag == "q" {
		var openQ string
		openQ, closeQ = quoteMarks(quoteDepth(n))
		qid := id
		if l.pendingID != "" {
			if qid == "" {
				qid = l.pendingID
			}
			l.pendingID = ""
		}
		*out = append(*out, seg{kind: segText, text: openQ, st: st, bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: qid, label: labelOf(n), src: n, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs})
	}
	for _, c := range l.styles.LayoutChildren(n) {
		l.collectBg(c, out, bg, bgGrad, bgSt, bgNode, href, linkNode, id, shift, valign, vaAsc, vaDesc, vaFs, st)
	}
	if closeQ != "" {
		*out = append(*out, seg{kind: segText, text: closeQ, st: st, bg: bg, bgGrad: bgGrad, bgSt: bgSt, bgNode: bgNode, href: href, linkNode: linkNode, id: id, label: labelOf(n), src: n, shift: shift, valign: valign, vaAsc: vaAsc, vaDesc: vaDesc, vaFs: vaFs})
	}
	if block {
		*out = append(*out, seg{kind: segSoft, st: st})
	}
}

// rubyChunk is one ordered run of base or annotation segments found
// while scanning a <ruby> element's children, before pairing. A chunk
// that came from an explicit <rb> or <rt> element is explicit: it
// takes part in pairing even when the element is empty, so an empty
// <rt> still consumes its base segment's annotation slot.
type rubyChunk struct {
	anno     bool
	explicit bool
	segs     []seg
}

// collectRuby gathers the base and annotation segments of a <ruby>
// element and pairs them into segments (Issue #185). Scanning rules:
//   - <rp> fallback content is dropped (this engine renders ruby).
//   - Each <rb> starts a new base segment; other base content
//     (including <rbc> content) continues the current base segment,
//     and base content after an annotation starts a new segment.
//   - Each <rt> starts a new annotation segment; <rt> inside <rtc>
//     does the same.
//
// Pairing rules: an annotation goes to the earliest segment that has
// a base and no annotation yet, so interleaved base/<rt> runs and an
// <rbc> followed by an <rtc> both pair in order. When there is only
// one segment, extra annotations join it (a group annotation split
// over several <rt> elements); with several segments, an annotation
// beyond the last base segment forms its own segment with an empty
// base.
func (l *layouter) collectRuby(n *dom.Node, st *css.Style, bg *css.Color, bgGrad *css.Gradient, bgSt *css.Style, bgNode *dom.Node, href string, linkNode *dom.Node, id string, shift float64) *rubyParts {
	var chunks []rubyChunk
	baseChunk := func(newSeg, explicit bool) *[]seg {
		if !newSeg && len(chunks) > 0 && !chunks[len(chunks)-1].anno {
			return &chunks[len(chunks)-1].segs
		}
		chunks = append(chunks, rubyChunk{explicit: explicit})
		return &chunks[len(chunks)-1].segs
	}
	annoChunk := func() *[]seg {
		// The segment list starts non-nil so that an empty <rt> still
		// marks its pair's annotation slot as taken when paired.
		chunks = append(chunks, rubyChunk{anno: true, explicit: true, segs: []seg{}})
		return &chunks[len(chunks)-1].segs
	}
	// top/bottom alignment is not carried into ruby parts (valign "").
	collect := func(node *dom.Node, out *[]seg) {
		l.collectBg(node, out, bg, bgGrad, bgSt, bgNode, href, linkNode, id, shift, "", 0, 0, 0, st)
	}
	for _, c := range l.styles.LayoutChildren(n) {
		switch c.Tag {
		case "rp":
			// Fallback parentheses: not rendered when ruby is supported.
		case "rt":
			collect(c, annoChunk())
		case "rtc":
			for _, g := range l.styles.LayoutChildren(c) {
				if g.Tag == "rt" {
					collect(g, annoChunk())
				}
			}
		case "rbc":
			for _, g := range l.styles.LayoutChildren(c) {
				if g.Tag == "rb" {
					collect(g, baseChunk(true, true))
				} else {
					collect(g, baseChunk(false, false))
				}
			}
		case "rb":
			collect(c, baseChunk(true, true))
		default:
			collect(c, baseChunk(false, false))
		}
	}
	parts := &rubyParts{}
	for _, ch := range chunks {
		// Whitespace-only runs (the formatting between elements) do
		// not form a segment of their own; rubyCells trims them away,
		// and keeping one would steal the pairing of the next
		// annotation. An explicit <rb>/<rt> element is exempt: even
		// empty, it consumes a pairing slot.
		if !ch.explicit && !rubySegsHaveContent(ch.segs) {
			continue
		}
		if !ch.anno {
			parts.pairs = append(parts.pairs, rubyPair{base: ch.segs})
			continue
		}
		placed := false
		for i := range parts.pairs {
			if parts.pairs[i].anno == nil {
				parts.pairs[i].anno = ch.segs
				placed = true
				break
			}
		}
		if placed {
			continue
		}
		if len(parts.pairs) == 1 {
			parts.pairs[0].anno = append(parts.pairs[0].anno, ch.segs...)
		} else {
			parts.pairs = append(parts.pairs, rubyPair{anno: ch.segs})
		}
	}
	if len(parts.pairs) == 0 {
		parts.pairs = []rubyPair{{}}
	}
	return parts
}

// rubySegsHaveContent reports whether a ruby segment's segments
// produce anything visible: a non-space rune, an image, a nested
// ruby, or a form control.
func rubySegsHaveContent(segs []seg) bool {
	for _, s := range segs {
		switch s.kind {
		case segText:
			for _, r := range s.text {
				if !isSpace(r) {
					return true
				}
			}
		case segImg, segRuby, segCtrl:
			return true
		}
	}
	return false
}

// imageReadCount counts loadImage load attempts on a cache miss: a data
// URI it tries to decode, or a file it tries to open. A cache hit does not
// increment it. It is atomic because Convert calls may run concurrently.
// Tests use it to check that a repeated background, including a thead
// painted on every page, is read once.
var imageReadCount atomic.Int64

// loadImage reads (and caches) the dimensions of an image file. The cache
// is per layouter and shared by <img> and background-image: data URIs are
// keyed by their string and files by their resolved path, so one document
// reads each image once here even when the same file is spelled in
// lexically different ways (a.png, ./a.png, sub/../a.png). When warnings
// are enabled the image is also fully decoded once to check it is usable;
// those decodes share the total budget maxLayoutImageDecodePixels, and a
// decode skipped for that budget is reported once per conversion (kind
// "image-decode-budget") so a skipped validation is never silent.
func (l *layouter) loadImage(src string) (string, *imgInfo) {
	if len(src) >= 5 && strings.EqualFold(src[:5], "data:") {
		if info, ok := l.imgs[src]; ok {
			return src, info
		}
	}
	if data, isData, err := datauri.Decode(src); isData {
		imageReadCount.Add(1)
		info := &imgInfo{}
		if err == nil {
			if w, h, ok := svgimg.ConfigOf(data); ok &&
				w <= maxImageDim && h <= maxImageDim &&
				w*h <= maxImagePixels {
				info = &imgInfo{w: w, h: h, ok: true}
			}
		}
		decodeFailed := !info.ok
		if info.ok && l.opt.Warn != nil {
			if l.tryDecodeBudget(info.w * info.h) {
				_, err := decodeOfProfiled(data)
				decodeFailed = err != nil
			} else {
				l.opt.Warn.Add("image-decode-budget", "budget", "image validation skipped: layout decode budget exhausted")
			}
		}
		l.imgs[src] = info
		if decodeFailed && l.opt.Warn != nil {
			key := src
			if i := strings.IndexByte(key, ','); i >= 0 {
				key = key[:i+1] + "..."
			}
			if len(key) > 80 {
				key = key[:80] + "..."
			}
			l.opt.Warn.Add("image-decode", key, "unusable image: "+key)
		}
		return src, info
	}
	if src == "" {
		return "", &imgInfo{}
	}
	if strings.Contains(src, "://") || filex.IsNetworkPath(src) {
		if _, ok := l.imgs[src]; !ok {
			l.imgs[src] = &imgInfo{}
			l.opt.Warn.Add("remote-resource", src, "ignored remote image: "+src)
		}
		return "", l.imgs[src]
	}
	// src stays as written in the return value: the renderer resolves it
	// against the same directory (ImageItem.Dir) with the same rules. The
	// cache, however, is keyed by the resolved path, so different spellings
	// of one file (a.png, ./a.png, sub/../a.png, or an absolute path) share
	// a single entry and the file is read and validated only once.
	resolved := src
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(l.opt.BaseDir, resolved)
	}
	key := filepath.Clean(resolved)
	if abs, err := filepath.Abs(resolved); err == nil {
		key = abs
	}
	if info, ok := l.imgs[key]; ok {
		return src, info
	}
	info := &imgInfo{}
	root := l.opt.RootDir
	if root == "" {
		root = l.opt.BaseDir
	}
	imageReadCount.Add(1)
	if f, err := filex.OpenUnder(root, resolved, l.opt.AllowExternalFiles); err == nil {
		// SVG sizing needs the document text, not a header sniff.
		// Read the start in chunks while it could still be an SVG
		// prolog (a long comment or DOCTYPE must not push the
		// <svg tag out of the sniff window); once it is known to
		// be an SVG, read the rest, bounded by maxSVGFileBytes.
		// Raster formats keep the streaming path below.
		var head []byte
		chunk := make([]byte, 4096)
		isSVG := false
		for {
			n, rerr := f.Read(chunk)
			if n > 0 {
				head = append(head, chunk[:n]...)
				if svgimg.IsSVG(head) {
					isSVG = true
					break
				}
				if !svgimg.CouldBeSVG(head) || len(head) >= maxSVGFileBytes {
					break
				}
			}
			if rerr != nil {
				break
			}
		}
		if isSVG {
			data := head
			if len(data) < maxSVGFileBytes {
				rest, _ := io.ReadAll(io.LimitReader(f, int64(maxSVGFileBytes-len(data))))
				data = append(data, rest...)
			}
			if w, h, ok := svgimg.ConfigOf(data); ok &&
				w <= maxImageDim && h <= maxImageDim &&
				w*h <= maxImagePixels {
				info = &imgInfo{w: w, h: h, ok: true}
			}
			if info.ok && l.opt.Warn != nil {
				if l.tryDecodeBudget(info.w * info.h) {
					if _, err := decodeOfProfiled(data); err != nil {
						l.opt.Warn.Add("image-decode", src, "unusable image: "+src)
					}
				} else {
					l.opt.Warn.Add("image-decode-budget", "budget", "image validation skipped: layout decode budget exhausted")
				}
			}
			f.Close()
			l.imgs[key] = info
			if !info.ok {
				l.opt.Warn.Add("image-decode", src, "unusable image: "+src)
			}
			return src, info
		}
		if _, err := f.Seek(0, 0); err == nil {
			if cfg, _, err := image.DecodeConfig(f); err == nil && cfg.Width > 0 && cfg.Height > 0 &&
				cfg.Width <= maxImageDim && cfg.Height <= maxImageDim &&
				cfg.Width*cfg.Height <= maxImagePixels {
				info = &imgInfo{w: cfg.Width, h: cfg.Height, ok: true}
			}
			if info.ok && l.opt.Warn != nil {
				if l.tryDecodeBudget(info.w * info.h) {
					if _, err := f.Seek(0, 0); err != nil {
						l.opt.Warn.Add("image-decode", src, "unusable image: "+src)
					} else if _, _, err := decodeProfiled(f); err != nil {
						l.opt.Warn.Add("image-decode", src, "unusable image: "+src)
					}
				} else {
					l.opt.Warn.Add("image-decode-budget", "budget", "image validation skipped: layout decode budget exhausted")
				}
			}
		}
		f.Close()
	}
	l.imgs[key] = info
	if !info.ok {
		l.opt.Warn.Add("image-decode", src, "unusable image: "+src)
	}
	return src, info
}

// imageBox sizes an <img>; it returns nil if the image cannot be used.
// The intrinsic size is the pixel size × 0.75. A positive width, height, or
// both overrides that: one side keeps the aspect ratio, and both sides are
// used as given (the image is stretched unless object-fit says otherwise;
// paginate resolves object-fit and object-position). A
// percentage height is ignored because the parent height is indefinite, and
// a non-positive length is treated as unspecified.
func (l *layouter) imageBox(st *css.Style, src string, cw float64) *imgBox {
	path, info := l.loadImage(src)
	if !info.ok {
		return nil
	}
	return l.sizeImage(st, path, info.w, info.h, cw)
}

// nodeImageBox sizes the replaced element n: an <img> (src is its src
// attribute) or a <canvas>. A canvas has an intrinsic size from its width
// and height attributes (default 300 x 150 pixels) and shows the bitmap
// that scripts published in dom.CanvasBitmapAttr, if any.
func (l *layouter) nodeImageBox(st *css.Style, n *dom.Node, src string, cw float64) *imgBox {
	if n != nil && n.Tag == "svg" {
		src = l.inlineSVGSource(n)
	}
	if n == nil || n.Tag != "canvas" {
		b := l.imageBox(st, src, cw)
		if b != nil || n == nil || n.Tag != "img" {
			return b
		}
		// A browser still renders the box of an image that failed to load,
		// sized from the width and height attributes (which also carry the
		// aspect ratio). Only the pair is enough: a single attribute gives
		// no ratio, so the image keeps no box, as before. Two cases stay
		// boxless: a percentage width or height sizes the image from its
		// container instead, which an inline image cannot resolve against
		// an inline parent; and an inline image's box would take part in
		// line layout, where the surrounding line-height handling for a
		// replaced-only line is not settled yet, so the fallback covers
		// block-level images only.
		if pct := func(l *css.Length) bool { return l != nil && l.HasPercent() }; pct(st.Width) || pct(st.Height) {
			return nil
		}
		if !isBlockLevel(st.Display) {
			return nil
		}
		iw, ok1 := pixelAttr(n.Attr["width"])
		ih, ok2 := pixelAttr(n.Attr["height"])
		if !ok1 || !ok2 {
			return nil
		}
		return l.sizeImage(st, transparentPNG, iw, ih, cw)
	}
	iw, ih := dom.CanvasSize(n)
	if iw <= 0 || ih <= 0 {
		// A zero-sized canvas has no box to draw into.
		return nil
	}
	path := transparentPNG
	if bmp := n.Attr[dom.CanvasBitmapAttr]; bmp != "" {
		if p, info := l.loadImage(bmp); info.ok {
			path = p
		}
	}
	return l.sizeImage(st, path, iw, ih, cw)
}

// sizeImage applies the width and height rules of imageBox to an image
// whose intrinsic size is iw x ih pixels.
func (l *layouter) sizeImage(st *css.Style, path string, iw, ih int, cw float64) *imgBox {
	w, h := float64(iw)*0.75, float64(ih)*0.75
	fs := st.FontSize.Value
	// Percentage sizes are cyclic during intrinsic measurement and behave
	// as auto (CSS Sizing), so percentages resolve only in real layout.
	allowPct := l.measureDepth == 0
	nw, haveW := usedLength(l.vp, st.Width, fs, st.RemBase(), cw, allowPct)
	cbH, cbOK := l.cbDefHeight()
	nh, haveH := usedLength(l.vp, st.Height, fs, st.RemBase(), cbH, cbOK && allowPct)
	switch {
	case haveW && haveH:
		w, h = nw, nh
	case haveW:
		w = nw
		h = nw * float64(ih) / float64(iw)
	case haveH:
		h = nh
		w = nh * float64(iw) / float64(ih)
	}
	// min-width / max-width / min-height / max-height (Issue #438), as for
	// form controls (Issue #637): the max is applied first and the min
	// wins. A percentage width limit is ignored during intrinsic
	// measurement (the percentage is cyclic there), and a percentage
	// height limit while the containing block's height is indefinite, the
	// same conditions usedLength applies to width and height. A width
	// limit that changes the size rescales a height not pinned by CSS so
	// the aspect ratio is kept, and symmetrically for a height limit; when
	// both are pinned each is clamped on its own and the image stretches.
	limit := func(v *css.Length, base float64, pctOK bool) (float64, bool) {
		if v == nil || (v.HasPercent() && !pctOK) {
			return 0, false
		}
		return max(0, v.ResolveVP(l.vp, fs, st.RemBase(), base)), true
	}
	clampW := func(v float64, isMax bool) {
		nw := max(w, v)
		if isMax {
			nw = min(w, v)
		}
		if nw != w && !haveH && w > 0 {
			h *= nw / w
		}
		w = nw
	}
	clampH := func(v float64, isMax bool) {
		nh := max(h, v)
		if isMax {
			nh = min(h, v)
		}
		if nh != h && !haveW && h > 0 {
			w *= nh / h
		}
		h = nh
	}
	if v, ok := limit(st.MaxWidth, cw, allowPct); ok {
		clampW(v, true)
	}
	if v, ok := limit(st.MinWidth, cw, allowPct); ok {
		clampW(v, false)
	}
	if v, ok := limit(st.MaxHeight, cbH, cbOK && allowPct); ok {
		clampH(v, true)
	}
	if v, ok := limit(st.MinHeight, cbH, cbOK && allowPct); ok {
		clampH(v, false)
	}
	return &imgBox{path: path, dir: l.opt.BaseDir, w: w, h: h,
		fit: st.ObjectFit, posX: st.ObjectPosX, posY: st.ObjectPosY,
		iw: float64(iw) * 0.75, ih: float64(ih) * 0.75, fs: fs, rootFS: st.RemBase()}
}

// pixelAttr parses an HTML dimension attribute that is a plain positive
// integer number of pixels. Percentages, fractions, signs and zero are
// rejected.
func pixelAttr(s string) (int, bool) {
	s = strings.TrimSpace(s)
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// usedLength resolves l when it is a usable size. Percentages are usable
// only when allowPercent is set: width refers to the containing block, and
// height does not.
func usedLength(vp css.Viewport, l *css.Length, fontSize, rootFS, percentBase float64, allowPercent bool) (float64, bool) {
	if l == nil || (l.HasPercent() && !allowPercent) {
		return 0, false
	}
	v := l.ResolveVP(vp, fontSize, rootFS, percentBase)
	if v <= 0 {
		return 0, false
	}
	return v, true
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' }

func hasContent(cells []cellr) bool {
	for _, c := range cells {
		if c.r != ' ' && c.r != text.ZeroWidthBreak {
			return true
		}
	}
	return false
}

// paragraphs normalizes whitespace and splits segs into paragraphs at <br>.
// A <br> always ends a paragraph (even an empty one); a trailing paragraph
// is kept only if it has visible content.
func (l *layouter) paragraphs(segs []seg, cw float64) (outParas []para) {
	loadprofile.Count("layout.paragraphs")
	// Text sub-phase timing at paragraph granularity (Issue #658):
	// per-rune clock reads in Advance inflated profiled runs, but the
	// subtotal must still cover the layout text path, whose sink is
	// this function.
	defer loadprofile.EnterTextTiming()()
	// Charge the budget per rune: this loop is the text-layout sink, and a
	// hostile document can make it run over the same large text again and
	// again through nested tables.
	textLen := 0
	for _, s := range segs {
		if s.kind == segText {
			textLen += utf8.RuneCountInString(s.text)
		}
	}
	l.charge(textLen)
	if l.err != nil {
		return nil
	}
	// Pre-size both outputs: the paragraph list cannot exceed the
	// segment count by much, and the first paragraph's cells are
	// bounded by the block's rune count (later paragraphs reuse the
	// previous paragraph's length as the capacity hint). Without this
	// every paragraph pays several rounds of slice growth.
	out := make([]para, 0, len(segs)+1)
	cur := make([]cellr, 0, textLen)
	var last *css.Style
	for _, s := range segs {
		last = s.st
		switch s.kind {
		case segText:
			for _, r := range s.text {
				if isSpace(r) {
					prev := len(cur) - 1
					for prev >= 0 && cur[prev].r == text.ZeroWidthBreak {
						prev--
					}
					if prev >= 0 && cur[prev].r != ' ' {
						cur = append(cur, cellr{r: ' ', st: s.st, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, label: s.label, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
					}
					continue
				}
				cur = append(cur, cellr{r: r, st: s.st, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, label: s.label, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		case segRuby:
			if box := l.rubyBoxOf(s.ruby); box != nil {
				cur = append(cur, cellr{r: objChar, st: s.st, ruby: box, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		case segWbr:
			if len(cur) > 0 && cur[len(cur)-1].r != text.ZeroWidthBreak && cur[len(cur)-1].r != ' ' {
				cur = append(cur, cellr{r: text.ZeroWidthBreak, st: s.st})
			}
		case segBr:
			out = append(out, para{cells: cur, endSt: s.st})
			cur = make([]cellr, 0, len(cur))
		case segSoft:
			if hasContent(cur) {
				out = append(out, para{cells: cur, endSt: s.st})
			}
			cur = make([]cellr, 0, len(cur))
		case segImg:
			bm := l.boxMetrics(s.st, cw)
			if box := l.nodeImageBox(l.contentSized(s.st, bm, cw), s.src, s.text, cw); box != nil {
				cur = append(cur, cellr{r: objChar, st: s.st, img: box, imgMetrics: bm, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		case segMarker:
			if s.marker != nil {
				cur = append(cur, cellr{r: objChar, st: s.st, marker: s.marker})
			}
		case segBox:
			if ab := l.atomicBoxOf(s.node, s.st, cw); ab != nil {
				cur = append(cur, cellr{r: objChar, st: s.st, abox: ab, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, src: s.node, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		case segCtrl:
			if box := l.controlBox(s.node, s.st, cw); box != nil {
				cur = append(cur, cellr{r: objChar, st: s.st, ctrl: box, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		}
	}
	if hasContent(cur) {
		out = append(out, para{cells: cur, endSt: last})
	}
	return out
}

// rubyCells converts ruby base or annotation segments to cells.
// Whitespace is collapsed and trimmed: a ruby unit is measured and
// drawn as one piece, so edge spaces would only offset the centering.
// A nested ruby becomes a cell holding its own rubyBox, so its
// annotation is drawn too (Issue #185); form controls are dropped.
func (l *layouter) rubyCells(segs []seg) []cellr {
	var out []cellr
	for _, s := range segs {
		switch s.kind {
		case segText:
			for _, r := range s.text {
				if isSpace(r) {
					if len(out) > 0 && out[len(out)-1].r != ' ' {
						out = append(out, cellr{r: ' ', st: s.st, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, label: s.label, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
					}
					continue
				}
				out = append(out, cellr{r: r, st: s.st, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, label: s.label, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		case segRuby:
			if box := l.rubyBoxOf(s.ruby); box != nil {
				out = append(out, cellr{r: objChar, st: s.st, ruby: box, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		case segBr, segSoft:
			// A ruby unit cannot break; a forced break degrades to a space.
			if len(out) > 0 && out[len(out)-1].r != ' ' {
				out = append(out, cellr{r: ' ', st: s.st, src: s.src})
			}
		case segImg:
			bm := l.boxMetrics(s.st, 0)
			if box := l.nodeImageBox(l.contentSized(s.st, bm, 0), s.src, s.text, 0); box != nil {
				out = append(out, cellr{r: objChar, st: s.st, img: box, imgMetrics: bm, bg: s.bg, bgGrad: s.bgGrad, bgSt: s.bgSt, bgNode: s.bgNode, href: s.href, linkNode: s.linkNode, id: s.id, src: s.src, shift: s.shift, valign: s.valign, vaAsc: s.vaAsc, vaDesc: s.vaDesc, vaFs: s.vaFs})
			}
		}
	}
	for len(out) > 0 && out[len(out)-1].r == ' ' {
		out = out[:len(out)-1]
	}
	return out
}

// rubyBoxOf measures the base and annotation cells of one ruby unit,
// segment by segment. The unit's ascent reserves room for the tallest
// base and annotation across all segments, so every segment's
// annotation shares one baseline.
func (l *layouter) rubyBoxOf(p *rubyParts) *rubyBox {
	if p == nil {
		return nil
	}
	box := &rubyBox{}
	var annoAsc float64
	any := false
	for _, pair := range p.pairs {
		sg := rubySegBox{base: l.rubyCells(pair.base), anno: l.rubyCells(pair.anno)}
		if len(sg.base) == 0 && len(sg.anno) == 0 {
			continue
		}
		any = true
		for _, c := range sg.base {
			sg.baseW += l.advance(c)
			a, d := l.cellExtent(&c)
			box.baseAsc = max(box.baseAsc, a+max(0, c.shift))
			box.desc = max(box.desc, d+max(0, -c.shift))
		}
		for _, c := range sg.anno {
			sg.annoW += l.advance(c)
			a, d := l.cellExtent(&c)
			annoAsc = max(annoAsc, a+max(0, c.shift))
			box.annoDesc = max(box.annoDesc, d+max(0, -c.shift))
		}
		sg.w = max(sg.baseW, sg.annoW)
		box.w += sg.w
		box.segs = append(box.segs, sg)
	}
	if !any {
		return nil
	}
	box.asc = box.baseAsc + annoAsc + box.annoDesc
	return box
}

// runeOf maps a non-breaking space to a plain space for measuring and drawing.
func runeOf(r rune) rune {
	if r == nbsp {
		return ' '
	}
	return r
}

func (l *layouter) advance(c cellr) float64 {
	if c.r == text.ZeroWidthBreak {
		return 0
	}
	if c.ruby != nil {
		return c.ruby.w
	}
	if c.img != nil {
		return c.img.w + c.imgMetrics.hExtra() + c.imgMetrics.m[css.Left] + c.imgMetrics.m[css.Right]
	}
	if c.ctrl != nil {
		return c.ctrl.ml + c.ctrl.w + c.ctrl.mr
	}
	if c.abox != nil {
		return c.abox.ml + c.abox.w + c.abox.mr
	}
	if c.marker != nil {
		return c.marker.w
	}
	r := runeOf(c.r)
	face := l.faceForRune(c.st, r)
	if l.opt.ColorEmoji {
		if text.IsEmojiJoiner(r) {
			return 0
		}
		if em := l.fonts.EmojiFor(face, r); em != nil {
			return em.Advance(r, c.st.FontSize.Value)
		}
	}
	return face.Advance(r, c.st.FontSize.Value)
}

// inline lays out an inline run as line boxes inside the block style bst.
func (l *layouter) inline(segs []seg, bst *css.Style, x, y, cw float64) float64 {
	if l.opt.Boxes != nil {
		savedSeen, savedLast := l.fragSeen, l.fragLast
		l.fragSeen, l.fragLast = map[*dom.Node]bool{}, map[*dom.Node]fragEnd{}
		defer func() {
			l.closeInlineBoxes()
			l.fragSeen, l.fragLast = savedSeen, savedLast
		}()
	}
	var lastY float64
	laid := false
	// text-indent shifts the first line of the first paragraph only
	// (Issue #832); percentages refer to the containing block width.
	indent := 0.0
	if bst.TextIndent != nil {
		indent = l.resolveLen(bst, bst.TextIndent, cw)
	}
	firstPara := true
	for _, p := range l.paragraphs(segs, cw) {
		indented := firstPara && indent != 0
		firstPara = false
		rs := make([]rune, len(p.cells))
		adv := make([]float64, len(p.cells))
		for i, c := range p.cells {
			rs[i], adv[i] = c.r, l.advance(c)
		}
		if len(l.floats) == 0 || y >= l.floatsBottom() {
			rest := 0
			if indented && len(rs) > 0 && indent >= cw {
				// An indent at or beyond the line width leaves the
				// first line empty; the text starts on the next line
				// at the full width (Issue #832).
				lastY, laid = y, true
				y = l.line(p.cells[0:0], adv[0:0], p.endSt, bst, x, y, cw)
			} else if indented && len(rs) > 0 {
				// Break the indented first line against the reduced
				// width, then the remaining lines at the full width.
				end, next, _ := text.BreakNext(rs, adv, cw-indent)
				lastY, laid = y, true
				y = l.line(p.cells[0:end], adv[0:end], p.endSt, bst, x+indent, y, cw-indent)
				if next >= len(rs) {
					continue
				}
				rest = next
			}
			spans := text.BreakSpans(rs[rest:], adv[rest:], cw)
			if len(spans) == 0 {
				if rest > 0 {
					continue
				}
				spans = [][2]int{{0, 0}}
			}
			for _, sp := range spans {
				lastY, laid = y, true
				y = l.line(p.cells[rest+sp[0]:rest+sp[1]], adv[rest+sp[0]:rest+sp[1]], p.endSt, bst, x, y, cw)
			}
			continue
		}
		// Floats narrow the lines beside them, so break one line at a time
		// against the width left at its y.
		start := 0
		for first := true; first || start < len(rs); first = false {
			l.step()
			if l.err != nil {
				return y
			}
			asc, desc := l.metrics(bst)
			lh := asc + desc
			lx, w := x, cw
			var end, next int
			for tries := 0; ; tries++ {
				var rx float64
				lx, rx = l.floatEdges(y, y+lh, x, x+cw)
				w = rx - lx
				if indented && first {
					if w-indent <= 0 {
						// The indent swallows the whole line beside
						// the float: the first line stays empty and
						// the text starts below it at the width the
						// float leaves (Issue #832).
						lastY, laid = y, true
						y = l.line(p.cells[0:0], adv[0:0], p.endSt, bst, lx, y, w)
						first = false
						continue
					}
					lx, w = lx+indent, w-indent
				}
				if start >= len(rs) {
					break
				}
				var fit bool
				end, next, fit = text.BreakNext(rs[start:], adv[start:], w)
				if fit || tries > len(l.floats) {
					break
				}
				// The first word does not fit beside the float: move below it.
				ny := l.nextFloatBottom(y, y+lh)
				if ny <= y {
					break
				}
				y = ny
			}
			from, to := start, start+end
			lastY, laid = y, true
			y = l.line(p.cells[from:to], adv[from:to], p.endSt, bst, lx, y, w)
			start += next
		}
	}
	// An empty element at the end of the run (<span id="x"></span>) found no
	// later text in this run, so its target is the last line laid out.
	if l.pendingID != "" {
		if !laid {
			// No line at all (<a id="top"></a> before a block): the target
			// is the flow position where the run would have started.
			lastY = y
		}
		l.emit(prim{kind: pTarget, x: x, y: lastY, w: lastY, id: l.pendingID})
		l.pendingID = ""
	}
	return y
}

// contentSized returns st with its size limits converted to content-box
// lengths, so that box-sizing: border-box keeps an inline image's padding
// and border inside the specified size. Percentages that cannot resolve
// yet are left alone.
func (l *layouter) contentSized(st *css.Style, bm boxm, cw float64) *css.Style {
	hx := bm.hExtra()
	vx := bm.b[css.Top] + bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Bottom]
	if !st.BorderBox || (hx == 0 && vx == 0) {
		return st
	}
	fs := st.FontSize.Value
	cbH, cbOK := l.cbDefHeight()
	allowPct := l.measureDepth == 0
	content := func(v *css.Length, base float64, pctOK bool, extra float64) *css.Length {
		if v == nil || (v.HasPercent() && !pctOK) {
			return v
		}
		// A zero length means auto to sizeImage, so keep a sliver.
		return &css.Length{Value: max(v.ResolveVP(l.vp, fs, st.RemBase(), base)-extra, 0.01), Unit: css.UnitPT}
	}
	out := *st
	out.Width = content(st.Width, cw, allowPct, hx)
	out.MinWidth = content(st.MinWidth, cw, allowPct, hx)
	out.MaxWidth = content(st.MaxWidth, cw, allowPct, hx)
	out.Height = content(st.Height, cbH, cbOK && allowPct, vx)
	out.MinHeight = content(st.MinHeight, cbH, cbOK && allowPct, vx)
	out.MaxHeight = content(st.MaxHeight, cbH, cbOK && allowPct, vx)
	return &out
}

// emitInlineImage paints the CSS box around the replaced content.
func (l *layouter) emitInlineImage(c cellr, x, baseline float64) {
	bm := c.imgMetrics
	w := c.img.w + bm.hExtra()
	h := c.img.h + bm.b[css.Top] + bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Bottom]
	x += bm.m[css.Left]
	y := baseline - bm.m[css.Bottom] - h
	rx, ry := boxRadii(l.vp, c.st, w, h)
	l.emitBackground(c.src, c.st, x, y, w, h, bm, rx, ry)
	l.emit(c.img.primAt(x+bm.b[css.Left]+bm.p[css.Left], y+bm.b[css.Top]+bm.p[css.Top], c.src))
	l.drawBorders(c.src, c.st, bm, x, y, w, h, rx, ry)
}

// cellExtent returns the ascent and descent of c's own box measured from
// its baseline, before any baseline shift.
func (l *layouter) cellExtent(c *cellr) (asc, desc float64) {
	switch {
	case c.ruby != nil:
		return c.ruby.asc, c.ruby.desc
	case c.img != nil:
		bm := c.imgMetrics
		return c.img.h + bm.b[css.Top] + bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Bottom] + bm.m[css.Top] + bm.m[css.Bottom], 0
	case c.ctrl != nil:
		return c.ctrl.mt + c.ctrl.h, c.ctrl.mb
	case c.abox != nil:
		return c.abox.mt + c.abox.base, c.abox.mb + (c.abox.h - c.abox.base)
	case c.marker != nil:
		if c.marker.img != nil {
			return c.marker.img.h, 0
		}
		return l.metrics(c.st)
	}
	return l.metrics(c.st)
}

// verticalAlign returns the baseline shift (points, positive raises)
// that the element's vertical-align adds relative to its parent, and
// "top" or "bottom" when the element is aligned to the line box instead
// (resolved later by line()). pst is the parent's style, the reference
// for middle, text-top and text-bottom; it may be nil.
func (l *layouter) verticalAlign(st, pst *css.Style) (float64, string) {
	fs := st.FontSize.Value
	if st.VerticalAlignLen != nil {
		a, d := l.metrics(st)
		// A percentage is relative to the element's own line-height.
		return st.VerticalAlignLen.ResolveVP(l.vp, fs, st.RemBase(), a+d), ""
	}
	switch st.VerticalAlign {
	case "sub":
		return -0.2 * fs, ""
	case "super":
		return 0.35 * fs, ""
	case "middle", "text-top", "text-bottom", "top", "bottom":
		// Resolved by line() from the cell's own box extent and the
		// parent snapshot taken in collectBg.
		return 0, st.VerticalAlign
	}
	return 0, ""
}

// line emits one line box at y and returns the y below it.
func (l *layouter) line(cells []cellr, adv []float64, emptySt, bst *css.Style, x, y, cw float64) float64 {
	// Break hints affect wrapping only, never metrics, drawing, or hit testing.
	filtered := make([]cellr, 0, len(cells))
	widths := make([]float64, 0, len(adv))
	for i, c := range cells {
		if c.r != text.ZeroWidthBreak {
			filtered = append(filtered, c)
			widths = append(widths, adv[i])
		}
	}
	cells, adv = filtered, widths
	asc, desc := l.metrics(bst)
	if len(cells) == 0 && emptySt != nil {
		a, d := l.metrics(emptySt)
		asc, desc = max(asc, a), max(desc, d)
	}
	// vertical-align: middle, text-top and text-bottom are resolved
	// now, from each cell's own box extent and the parent font snapshot
	// taken at collect time: an image or control aligns by its height,
	// a text cell by its font metrics, a ruby cell by its whole box.
	for i := range cells {
		c := &cells[i]
		ca, cd := l.cellExtent(c)
		switch c.valign {
		case "middle":
			// The box's midpoint goes half an x-height above the
			// parent's baseline. The font API has no x-height, so it
			// is approximated as half the parent's font size.
			c.shift += 0.25*c.vaFs - (ca-cd)/2
		case "text-top":
			c.shift += c.vaAsc - ca
		case "text-bottom":
			c.shift += cd - c.vaDesc
		}
	}
	var width float64
	for i := range cells {
		c := &cells[i]
		width += adv[i]
		// A top/bottom cell is first counted as an ordinary cell on the
		// baseline; the line box is then used to place it (below). This
		// is an approximation of the CSS line box algorithm.
		if c.valign == "top" || c.valign == "bottom" {
			c.shift = 0
		}
		ca, cd := l.cellExtent(c)
		asc, desc = max(asc, ca+c.shift), max(desc, cd-c.shift)
	}
	// vertical-align: top/bottom: move the box's top (bottom) edge to the
	// top (bottom) of the line box.
	for i := range cells {
		c := &cells[i]
		switch c.valign {
		case "top":
			ca, _ := l.cellExtent(c)
			c.shift = asc - ca
		case "bottom":
			_, cd := l.cellExtent(c)
			c.shift = cd - desc
		}
	}
	baseline := y + asc
	x0 := x
	switch bst.TextAlign {
	case "right":
		x0 = x + cw - width
	case "center":
		x0 = x + (cw-width)/2
	}
	x0 = max(x0, x)
	if l.fragSeen != nil {
		l.emitInlineBoxes(cells, adv, x0, baseline, cw)
	}

	// Inline backgrounds go first so they sit behind the text. The color
	// comes from the cell's inline ancestor (see seg.bg), not from the
	// text node's own style: background-color is not inherited.
	bx := x0
	for i := 0; i < len(cells); {
		bg := cells[i].bg
		grad, gst, gnode := cells[i].bgGrad, cells[i].bgSt, cells[i].bgNode
		if bg == nil && grad == nil {
			bx += adv[i]
			i++
			continue
		}
		// The rectangle hugs the run's own inline box (its font metrics
		// and line height), not the whole line box: a small <code> run
		// beside larger text keeps a small background.
		var w, rAsc, rDesc float64
		j := i
		for j < len(cells) && cells[j].bgGrad == grad && cells[j].bgNode == gnode && sameBgColor(cells[j].bg, bg) {
			w += adv[j]
			sh := cells[j].shift
			if cells[j].ruby != nil {
				rAsc = max(rAsc, cells[j].ruby.asc+max(0, sh))
				rDesc = max(rDesc, cells[j].ruby.desc+max(0, -sh))
			} else if cells[j].img != nil {
				a, _ := l.cellExtent(&cells[j])
				rAsc = max(rAsc, a+sh)
				rDesc = max(rDesc, max(0, -sh))
			} else if cells[j].ctrl != nil {
				rAsc = max(rAsc, cells[j].ctrl.mt+cells[j].ctrl.h+sh)
				rDesc = max(rDesc, cells[j].ctrl.mb+max(0, -sh))
			} else if cells[j].abox != nil {
				a, d := l.cellExtent(&cells[j])
				rAsc, rDesc = max(rAsc, a+max(0, sh)), max(rDesc, d+max(0, -sh))
			} else {
				a, d := l.metrics(cells[j].st)
				rAsc, rDesc = max(rAsc, a+max(0, sh)), max(rDesc, d+max(0, -sh))
			}
			j++
		}
		if bg != nil {
			l.emit(prim{kind: pFill, x: bx, y: baseline - rAsc, w: w, h: rAsc + rDesc, color: *bg, from: gnode})
		}
		if grad != nil {
			// A gradient background on an inline element paints over
			// the run's box, the way a block's gradient paints over
			// its padding box (Issue #354).
			if gp, ok := gradPrim(l.vp, gst, bx, baseline-rAsc, w, rAsc+rDesc, boxm{}, [4]float64{}, [4]float64{}); ok {
				gp.from = gnode
				l.emit(gp)
			}
		}
		bx += w
		i = j
	}

	// Record the first visible position of inline IDs.
	ax := x0
	for i, c := range cells {
		if c.id != "" && (i == 0 || cells[i-1].id != c.id) {
			l.emit(prim{kind: pTarget, x: ax, y: y, w: y, id: c.id})
		}
		ax += adv[i]
	}

	// Record contiguous linked cells separately on each laid-out line.
	lx := x0
	for i := 0; i < len(cells); {
		href := cells[i].href
		linkNode := cells[i].linkNode
		j, width := i, 0.0
		for j < len(cells) && cells[j].href == href && cells[j].linkNode == linkNode {
			width += adv[j]
			j++
		}
		if href != "" && width > 0 {
			l.emit(prim{kind: pLink, x: lx, y: y, w: width, h: asc + desc, text: href, node: linkNode})
		}
		lx += width
		i = j
	}
	// Record contiguous label text the same way, for click activation.
	lx = x0
	for i := 0; i < len(cells); {
		label := cells[i].label
		j, width := i, 0.0
		for j < len(cells) && cells[j].label == label {
			width += adv[j]
			j++
		}
		if label != nil && width > 0 {
			l.emit(prim{kind: pLabel, x: lx, y: y, w: width, h: asc + desc, node: label})
		}
		lx += width
		i = j
	}

	if len(l.markers) > 0 {
		ms := l.markers
		l.markers = nil
		for _, m := range ms {
			l.emitOutsideMarker(m, baseline)
		}
	}

	cx := x0
	for i := 0; i < len(cells); {
		c := cells[i]
		if c.ruby != nil {
			rb := c.ruby
			l.emitRubyBox(rb, cx, baseline-c.shift)
			l.emitRubyMeta(rb, cx, y, asc+desc)
			cx += adv[i]
			i++
			continue
		}
		if c.img != nil {
			l.emitInlineImage(c, cx, baseline-c.shift)
			cx += adv[i]
			i++
			continue
		}
		if c.ctrl != nil {
			ctrlX := cx + c.ctrl.ml
			ctrlY := baseline - c.shift - c.ctrl.h
			l.emitControl(c.ctrl, ctrlX, ctrlY)
			l.emit(prim{kind: pControl, node: c.ctrl.node, text: c.ctrl.kindName, x: ctrlX, y: ctrlY, w: c.ctrl.w, h: c.ctrl.h, fs: c.ctrl.st.FontSize.Value, base: c.ctrl.base, color: c.ctrl.st.Color})
			cx += adv[i]
			i++
			continue
		}
		if c.abox != nil {
			borderTop := baseline - c.shift - c.abox.base
			l.emitAtomic(c.abox, cx, borderTop, cw)
			cx += adv[i]
			i++
			continue
		}
		if c.marker != nil {
			l.emitInsideMarker(c.marker, cx, baseline-c.shift)
			cx += adv[i]
			i++
			continue
		}
		var sb strings.Builder
		var w float64
		j := i
		face := l.faceForRune(c.st, runeOf(c.r))
		for j < len(cells) && cells[j].img == nil && cells[j].ctrl == nil && cells[j].ruby == nil && cells[j].abox == nil && cells[j].marker == nil && cells[j].st == c.st {
			r := runeOf(cells[j].r)
			if j > i && l.faceForRune(c.st, r) != face {
				break
			}
			sb.WriteRune(r)
			w += adv[j]
			j++
		}
		s := sb.String()
		ul := strings.Contains(c.st.TextDecoration, "underline")
		strike := strings.Contains(c.st.TextDecoration, "line-through")
		if ul || strike || strings.TrimSpace(s) != "" {
			l.emit(prim{kind: pText, x: cx, y: baseline - c.shift, text: s, size: c.st.FontSize.Value,
				bold: c.st.Bold(), italic: c.st.Italic(), face: face, color: c.st.Color, underline: ul, strike: strike, from: c.src})
		}
		cx += w
		i = j
	}
	l.addUnit(y, y+asc+desc)
	return y + asc + desc
}

// emitCellMeta emits the link, label, and fragment-target prims for
// the cells of a ruby base or annotation run whose first cell starts
// at x, mirroring what line does for ordinary cells. y and h are
// the line box.
func (l *layouter) emitCellMeta(cells []cellr, x, y, h float64) {
	ax := x
	for i, c := range cells {
		if c.id != "" && (i == 0 || cells[i-1].id != c.id) {
			l.emit(prim{kind: pTarget, x: ax, y: y, w: y, id: c.id})
		}
		ax += l.advance(c)
	}
	lx := x
	for i := 0; i < len(cells); {
		href, linkNode := cells[i].href, cells[i].linkNode
		j, width := i, 0.0
		for j < len(cells) && cells[j].href == href && cells[j].linkNode == linkNode {
			width += l.advance(cells[j])
			j++
		}
		if href != "" && width > 0 {
			l.emit(prim{kind: pLink, x: lx, y: y, w: width, h: h, text: href, node: linkNode})
		}
		lx += width
		i = j
	}
	lx = x
	for i := 0; i < len(cells); {
		label := cells[i].label
		j, width := i, 0.0
		for j < len(cells) && cells[j].label == label {
			width += l.advance(cells[j])
			j++
		}
		if label != nil && width > 0 {
			l.emit(prim{kind: pLabel, x: lx, y: y, w: width, h: h, node: label})
		}
		lx += width
		i = j
	}
	// A nested ruby cell's own segments carry their links, labels,
	// and targets one level down.
	nx := x
	for _, c := range cells {
		if c.ruby != nil {
			l.emitRubyMeta(c.ruby, nx, y, h)
		}
		nx += l.advance(c)
	}
}

// emitRubyBox draws every segment of a ruby unit whose base baseline
// is baseline: each segment's base on the baseline and its annotation
// centered above its own base segment, all annotations sharing the
// unit's annotation baseline.
func (l *layouter) emitRubyBox(rb *rubyBox, x, baseline float64) {
	sx := x
	for _, sg := range rb.segs {
		l.emitTextRun(sg.base, sx+(sg.w-sg.baseW)/2, baseline)
		if len(sg.anno) > 0 {
			l.emitTextRun(sg.anno, sx+(sg.w-sg.annoW)/2, baseline-rb.baseAsc-rb.annoDesc)
		}
		sx += sg.w
	}
}

// emitRubyMeta emits the link, label, and fragment-target prims of
// every segment of a ruby unit starting at x. y and h are the line box.
func (l *layouter) emitRubyMeta(rb *rubyBox, x, y, h float64) {
	sx := x
	for _, sg := range rb.segs {
		l.emitCellMeta(sg.base, sx+(sg.w-sg.baseW)/2, y, h)
		if len(sg.anno) > 0 {
			l.emitCellMeta(sg.anno, sx+(sg.w-sg.annoW)/2, y, h)
		}
		sx += sg.w
	}
}

// paintRunBg paints the inline backgrounds of a run of cells (a
// ruby base or annotation) behind where its text will be drawn,
// honoring each cell's baseline shift.
func (l *layouter) paintRunBg(cells []cellr, x, baseline float64) {
	bx := x
	for i := 0; i < len(cells); {
		bg := cells[i].bg
		if bg == nil {
			bx += l.advance(cells[i])
			i++
			continue
		}
		var w, rAsc, rDesc float64
		j := i
		for j < len(cells) && cells[j].bg != nil && *cells[j].bg == *bg {
			w += l.advance(cells[j])
			sh := cells[j].shift
			if cells[j].img != nil {
				a, _ := l.cellExtent(&cells[j])
				rAsc = max(rAsc, a+sh)
				rDesc = max(rDesc, max(0, -sh))
			} else if cells[j].ruby != nil {
				rAsc = max(rAsc, cells[j].ruby.asc+max(0, sh))
				rDesc = max(rDesc, cells[j].ruby.desc+max(0, -sh))
			} else {
				a, d := l.metrics(cells[j].st)
				rAsc, rDesc = max(rAsc, a+max(0, sh)), max(rDesc, d+max(0, -sh))
			}
			j++
		}
		l.emit(prim{kind: pFill, x: bx, y: baseline - rAsc, w: w, h: rAsc + rDesc, color: *bg, from: cells[i].bgNode})
		bx += w
		i = j
	}
}

// emitTextRun emits the cells of a ruby base or annotation as text
// prims on the given baseline, starting at x. Runs are grouped by
// style and face exactly as in line.
func (l *layouter) emitTextRun(cells []cellr, x, baseline float64) {
	l.paintRunBg(cells, x, baseline)
	cx := x
	for i := 0; i < len(cells); {
		c := cells[i]
		if c.ruby != nil {
			l.emitRubyBox(c.ruby, cx, baseline-c.shift)
			cx += l.advance(c)
			i++
			continue
		}
		if c.img != nil {
			l.emitInlineImage(c, cx, baseline-c.shift)
			cx += l.advance(c)
			i++
			continue
		}
		var sb strings.Builder
		var w float64
		j := i
		face := l.faceForRune(c.st, runeOf(c.r))
		for j < len(cells) && cells[j].img == nil && cells[j].ruby == nil && cells[j].st == c.st {
			r := runeOf(cells[j].r)
			if j > i && l.faceForRune(c.st, r) != face {
				break
			}
			sb.WriteRune(r)
			w += l.advance(cells[j])
			j++
		}
		s := sb.String()
		ul := strings.Contains(c.st.TextDecoration, "underline")
		strike := strings.Contains(c.st.TextDecoration, "line-through")
		if ul || strike || strings.TrimSpace(s) != "" {
			l.emit(prim{kind: pText, x: cx, y: baseline - c.shift, text: s, size: c.st.FontSize.Value,
				bold: c.st.Bold(), italic: c.st.Italic(), face: face, color: c.st.Color, underline: ul, strike: strike, from: c.src})
		}
		cx += w
		i = j
	}
}

// wide approximates text.isWide: characters that may break on either side.
func wide(r rune) bool { return r >= 0x2E80 }

// inlineWidths returns the min-content (longest unbreakable word) and
// max-content (longest unwrapped paragraph) widths of an inline run.
func (l *layouter) inlineWidths(segs []seg, cw float64) (mn, mx float64) {
	l.measureDepth++
	defer func() { l.measureDepth-- }()
	for _, p := range l.paragraphs(segs, cw) {
		var total, word float64
		for _, c := range p.cells {
			a := l.advance(c)
			total += a
			switch {
			case c.r == ' ' || c.r == text.ZeroWidthBreak:
				mn, word = max(mn, word), 0
			case wide(c.r) && c.img == nil && c.ctrl == nil:
				mn, word = max(mn, word, a), 0
			default:
				word += a
			}
		}
		mn, mx = max(mn, word), max(mx, total)
	}
	return mn, mx
}

// maxContentWidthsMemo bounds layouter.cwMemo; once full, new results are
// computed but no longer stored. 65536 entries cost a few MiB at most, and
// the keys reference nodes and styles the layouter already keeps alive.
const maxContentWidthsMemo = 65536

// cwKey identifies one contentWidths result: the walk depends only on the
// node, its style and the containing width (plus state that is fixed for
// the layouter's lifetime), never on measureDepth at entry. The DOM is
// not mutated while a layouter lives — layout only reads it, and the one
// restructuring pass (promoteBlockInInline) runs before the layouter is
// created — so a result stays valid for the layouter's whole lifetime.
type cwKey struct {
	n  *dom.Node
	st *css.Style
	cw float64
}

type cwVal struct{ mn, mx float64 }

// contentWidths estimates the min- and max-content widths of n's content box.
// It is the one place that measures an element's own content for a width, and
// doubles as the gate for inline-size containment. Every caller—shrink-to-fit,
// flex basis and automatic minimum, grid track contributions, floats, abspos,
// width keywords, and ancestor intrinsic measurement—must get the contained
// answer, so callers must not use this function to measure anything other than
// the element's own content.
//
// Results are memoized per layouter (Issue #658): the same node is measured
// again and again by scratch layouts, flex basis passes and the real pass. A
// contained element returns its contain-intrinsic width (or 0) before the
// memo is consulted, so no memo entry is made for it and an ancestor's
// memoized result never depends on the container's descendants' styles.
// This makes stage 2a's ResolveContainer re-styling deterministic.
func (l *layouter) contentWidths(n *dom.Node, st *css.Style, cw float64) (mn, mx float64) {
	loadprofile.Count("layout.contentWidths")
	l.step()
	if l.err != nil {
		return 0, 0
	}
	if l.inlineSizeContained(n, st) {
		loadprofile.Count("layout.inlineSizeContained")
		if w, ok := l.containIntrinsicWidth(st, cw); ok {
			return w, w
		}
		if w, ok := l.containedGridWidth(st, cw); ok {
			return w, w
		}
		return 0, 0
	}
	key := cwKey{n, st, cw}
	if v, ok := l.cwMemo[key]; ok {
		loadprofile.Count("layout.contentWidthsHit")
		return v.mn, v.mx
	}
	mn, mx = l.contentWidthsWalk(n, st, cw)
	// A result computed after l.err was set is a partial one: don't fix it.
	if l.err == nil && len(l.cwMemo) < maxContentWidthsMemo {
		if l.cwMemo == nil {
			l.cwMemo = make(map[cwKey]cwVal)
		}
		l.cwMemo[key] = cwVal{mn, mx}
	}
	return mn, mx
}

func (l *layouter) contentWidthsWalk(n *dom.Node, st *css.Style, cw float64) (mn, mx float64) {
	l.measureDepth++
	defer func() { l.measureDepth-- }()
	// A replaced element or form control sizes by its own intrinsic
	// box, not by its children: a button's label or a select's options
	// are the control's content, not separate content (Issue #288).
	// A button whose block-level children flow is the exception: its
	// width comes from those children (Issue #593, buttonFlowBox).
	if isReplacedItem(n.Tag) && !l.buttonFlows(n) {
		if w, _, ok := l.replacedSize(n, st, cw); ok {
			return w, w
		}
		return 0, 0
	}
	// A named grid's intrinsic size is the sum of its column
	// contributions, not the widest child: the generic walk below
	// takes the maximum over the children, which drops every column
	// but one and measures a grid nested in a flex item too narrow
	// (Issue #441: Primer's button content is a three-column grid,
	// and its icon column vanished from the button's basis).
	if st.Display == "grid" && st.NamedGrid != nil && len(st.NamedGrid.Columns) > 0 {
		return l.namedGridWidths(n, st, cw)
	}
	// A column-flow grid lays its items out side by side, so its
	// columns add up like a named grid's (Issue #438).
	if st.Display == "grid" && strings.HasPrefix(st.GridAutoFlow, "column") && st.NamedGrid == nil && st.GridColumns.Repeat == "" {
		return l.gridColumnFlowWidths(n, st, cw)
	}
	// How child contributions combine into this container's intrinsic
	// widths depends on its layout mode (Issue #829). A table-row and a
	// nowrap row flex container put every child on one line, so both
	// widths sum. A wrapping row flex container can give each item its
	// own line, so its min-content width is the widest item's, while
	// its max-content width (one line, nothing wrapped) still sums. A
	// column flex container stacks its items, so its inline size is
	// the cross size: the widest item's width for both. Anything else
	// (a plain block container) also folds children into the maximum.
	// direct reports whether every child is an independent item (a
	// flex item or a table cell): such children ignore float, and a
	// text run between them does not end a float row.
	direct := st.Display == "table-row" || isFlexDisplay(st.Display)
	sumMin, sumMax := false, false
	switch {
	case st.Display == "table-row":
		sumMin, sumMax = true, true
	case isFlexDisplay(st.Display):
		if st.FlexDirection == "row" || st.FlexDirection == "row-reverse" {
			sumMax = true
			sumMin = st.FlexWrap == "nowrap"
		}
	}
	var run []*dom.Node
	add := func(a, b float64) {
		if sumMin {
			mn += a
		} else {
			mn = max(mn, a)
		}
		if sumMax {
			mx += b
		} else {
			mx = max(mx, b)
		}
	}
	// Consecutive floats sit side by side on one line, so their widths
	// sum (min-content: the widest one) instead of folding into the
	// maximum like block children (Issue #613). A clear, a block child
	// or a run of real text ends the line. A flex or table-row container
	// treats every child as its own item and ignores float, so it
	// skips this.
	var fRowMin, fRowMax float64
	fRow, fLeft, fRight := false, false, false
	flushFloatRow := func() {
		if fRow {
			add(fRowMin, fRowMax)
		}
		fRowMin, fRowMax, fRow, fLeft, fRight = 0, 0, false, false, false
	}
	addFloat := func(a, b float64, side string) {
		if direct {
			add(a, b)
			return
		}
		fRowMin, fRowMax, fRow = max(fRowMin, a), fRowMax+b, true
		if side == "left" {
			fLeft = true
		} else {
			fRight = true
		}
	}
	runFlush := func() {
		if len(run) == 0 {
			return
		}
		if !direct && !l.isWhitespaceRun(run) {
			flushFloatRow()
		}
		var segs []seg
		for _, c := range run {
			l.collect(c, &segs)
		}
		run = run[:0]
		add(l.inlineWidths(segs, cw))
	}
	flush := func() {
		runFlush()
		flushFloatRow()
	}
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			run = append(run, c)
			continue
		}
		cs := l.styles.Style(c)
		if cs.Display == "none" {
			continue
		}
		// Out-of-flow boxes do not contribute to the parent's
		// intrinsic size (Issue #547).
		if cs.Position == "absolute" || cs.Position == "fixed" {
			continue
		}
		floated := isFloated(c, cs)
		// clear only reaches the floats on its own side.
		if floated && !direct && (cs.Clear == "both" && fRow ||
			cs.Clear == "left" && fLeft || cs.Clear == "right" && fRight) {
			flushFloatRow()
		}
		if floated && (c.Tag == "img" || c.Tag == "canvas" || c.Tag == "svg") {
			runFlush()
			if img := l.nodeImageBox(cs, c, c.Attr["src"], cw); img != nil {
				bm := l.boxMetrics(cs, cw)
				w := img.w + bm.m[css.Left] + bm.m[css.Right]
				addFloat(w, w, cs.Float)
			}
			continue
		}
		if isReplacedItem(c.Tag) && isBlockLevel(cs.Display) && !isFloated(c, cs) {
			flush()
			run = append(run, c)
			flush()
			continue
		}
		// Every element child of a flex container is a flex item, so it is
		// measured on its own (explicit width as its basis) rather than
		// merged into an inline run, where an empty inline-block measures 0.
		if !isBlockLevel(cs.Display) && !isFloated(c, cs) && !isFlexDisplay(st.Display) {
			run = append(run, c)
			continue
		}
		if floated {
			runFlush()
		} else {
			flush()
		}
		a, b := l.contentWidths(c, cs, cw)
		bm := l.boxMetrics(cs, cw)
		if c.Tag == "iframe" {
			// The box is as wide as it is drawn (see iframe).
			w, _ := iframeSize(l.vp, cs, cw)
			a, b = w, w
		} else if cs.Width != nil && !cs.Width.HasPercent() {
			w := l.resolveBoxWidth(cs, cs.Width, bm, cw)
			a, b = w, w
		}
		// A nested button can be wider than its contents. Include its
		// definite constraints in the parent's intrinsic width.
		if cs.MaxWidth != nil && !cs.MaxWidth.HasPercent() {
			w := l.resolveBoxWidth(cs, cs.MaxWidth, bm, cw)
			a, b = min(a, w), min(b, w)
		}
		if cs.MinWidth != nil && !cs.MinWidth.HasPercent() {
			w := l.resolveBoxWidth(cs, cs.MinWidth, bm, cw)
			a, b = max(a, w), max(b, w)
		}
		if isFlexDisplay(st.Display) && (cs.Width == nil || cs.Width.HasPercent()) &&
			(st.FlexDirection == "column" || st.FlexDirection == "column-reverse" || cs.FlexShrink > 0) {
			// A flex item that is a scroll container contributes
			// its shrink floor, not its min-content width, to the
			// flex container's min-content size (CSS Flexbox 4.5):
			// the automatic minimum size is zero, or the explicit
			// min-width that replaces it, and the contents are
			// clipped rather than laid out wider. A definite width
			// is the item's contribution, as for any other child,
			// so it is left alone above. On the main axis of a row
			// container the floor is only reachable when the item
			// can shrink at all, so an item with flex-shrink: 0
			// keeps its contribution; in a column container the
			// width is the cross size, whose automatic minimum
			// does not depend on flex-shrink (Issue #829).
			if floor, ok := l.flexItemFloorWidth(c, cs, bm, cw); ok {
				a = floor
			}
		}
		e := bm.hExtra() + bm.m[css.Left] + bm.m[css.Right]
		if floated {
			addFloat(a+e, b+e, cs.Float)
		} else {
			add(a+e, b+e)
		}
	}
	flush()
	// A flex container's intrinsic size includes the gaps between its
	// items; without them a nested flex container measures short and
	// its content wraps (Issue #367). A percentage gap contributes
	// nothing to an intrinsic size, like a percentage width above.
	if isFlexDisplay(st.Display) && (st.FlexDirection == "row" || st.FlexDirection == "row-reverse") && !st.ColumnGap.HasPercent() {
		if count := l.flexItemCount(n); count > 1 {
			g := st.ColumnGap.ResolveVP(l.vp, st.FontSize.Value, st.RemBase(), cw)
			// The gaps sit between items on one line, so they count
			// towards the max-content width always and towards the
			// min-content width only when the items cannot wrap onto
			// separate lines (Issue #829).
			mx += g * float64(count-1)
			if st.FlexWrap == "nowrap" {
				mn += g * float64(count-1)
			}
		}
	}
	return mn, mx
}

// namedGridWidths returns the min- and max-content widths of a named
// grid container: the sum over its columns of each column's largest
// item contribution, plus the column gaps. Track contributions follow
// namedGridContent's sizing: a min-content track contributes the
// item's min-content width to both sizes, an auto or max-content
// track contributes min-content to the minimum and max-content to
// the maximum, and a flex track (including minmax(0, ...)) has a
// zero minimum but contributes the item's max-content width to the
// maximum, since an intrinsic size sizes flexible tracks to their
// content. An item spanning several columns contributes to their
// sum, its deficit shared equally between the columns it crosses.
// Placement is gridItemAreas, shared with the layout pass.
func (l *layouter) namedGridWidths(n *dom.Node, st *css.Style, cw float64) (mn, mx float64) {
	grid := st.NamedGrid
	var items []*flexItem
	var run []*dom.Node
	flush := func() {
		if len(run) == 0 {
			return
		}
		if !l.isWhitespaceRun(run) {
			var segs []seg
			for _, c := range run {
				l.collect(c, &segs)
			}
			a, b := l.inlineWidths(segs, cw)
			items = append(items, &flexItem{st: st, minW: a, maxW: b})
		}
		run = nil
	}
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			run = append(run, c)
			continue
		}
		cs := l.styles.Style(c)
		if cs.Display == "none" || cs.Position == "absolute" || cs.Position == "fixed" {
			continue
		}
		flush()
		bm := l.boxMetrics(cs, cw)
		a, b := l.contentWidths(c, cs, cw)
		if cs.Width != nil && !cs.Width.HasPercent() {
			if w, ok := l.cssWidth(cs, bm, cw); ok {
				a, b = w, w
			}
		}
		items = append(items, &flexItem{node: c, st: cs, bm: bm, minW: a, maxW: b})
	}
	flush()
	areas, columns := gridItemAreas(items, grid)
	// Implicit columns count as auto tracks, as in namedGridContent.
	tracks := gridColumnTracks(grid, columns)

	minimums := make([]float64, columns)
	widths := make([]float64, columns)
	for i, track := range tracks {
		if !track.Size.HasPercent() {
			w := max(track.Size.ResolveVP(l.vp, st.FontSize.Value, st.RemBase(), cw), 0)
			minimums[i], widths[i] = w, w
		}
	}
	for i, it := range items {
		area := areas[i]
		if area.ColEnd-area.Col != 1 || area.Col < 0 || area.Col >= columns {
			continue
		}
		extra := it.bm.hExtra() + it.bm.m[css.Left] + it.bm.m[css.Right]
		track := tracks[area.Col]
		switch {
		case track.MinContent:
			minimums[area.Col] = max(minimums[area.Col], it.minW+extra)
			widths[area.Col] = max(widths[area.Col], it.minW+extra)
		case track.Auto || track.MaxContent:
			minimums[area.Col] = max(minimums[area.Col], it.minW+extra)
			widths[area.Col] = max(widths[area.Col], it.maxW+extra)
		case track.Flex || track.ZeroMin:
			// The minimum stays the track's resolved size (zero
			// unless a definite minimum was parsed); the maximum
			// sizes the track to its content.
			widths[area.Col] = max(widths[area.Col], it.maxW+extra)
		}
	}
	// An item spanning several columns contributes to their sum:
	// any deficit against the columns it crosses is shared equally
	// between them. Without this, a grid whose only item spans the
	// full width (the Primer brand grid's shape) measured zero.
	var gap float64
	if columns > 1 && !st.ColumnGap.HasPercent() {
		gap = max(st.ColumnGap.ResolveVP(l.vp, st.FontSize.Value, st.RemBase(), cw), 0)
	}
	for i, it := range items {
		area := areas[i]
		if area.ColEnd-area.Col <= 1 || area.Col < 0 || area.Col >= columns {
			continue
		}
		end := min(area.ColEnd, columns)
		extra := it.bm.hExtra() + it.bm.m[css.Left] + it.bm.m[css.Right]
		spread := func(dst []float64, want float64) {
			have := gap * float64(end-area.Col-1)
			for c := area.Col; c < end; c++ {
				have += dst[c]
			}
			if want > have {
				add := (want - have) / float64(end-area.Col)
				for c := area.Col; c < end; c++ {
					dst[c] += add
				}
			}
		}
		spread(widths, it.maxW+extra)
		spread(minimums, it.minW+extra)
	}
	for i := range widths {
		mn += minimums[i]
		mx += widths[i]
	}
	mn += gap * float64(columns-1)
	mx += gap * float64(columns-1)
	return mn, mx
}

// gridColumnFlowWidths returns the min- and max-content widths of a
// grid with grid-auto-flow: column and no named template. Items are
// placed with columnFlowPlace, shared with columnFlowGridContent; each
// column contributes its widest single-column item, an item spanning
// several columns shares its deficit equally between them (as in
// namedGridWidths), the minimum is the widest column (a column-flow
// grid only lays out in one band here) and the maximum is the sum of
// the columns plus the column gaps.
func (l *layouter) gridColumnFlowWidths(n *dom.Node, st *css.Style, cw float64) (mn, mx float64) {
	var spans, starts, colSpans, colStarts []int
	var mins, maxs []float64
	var run []*dom.Node
	flush := func() {
		if len(run) == 0 {
			return
		}
		if !l.isWhitespaceRun(run) {
			var segs []seg
			for _, c := range run {
				l.collect(c, &segs)
			}
			a, b := l.inlineWidths(segs, cw)
			spans, starts = append(spans, 1), append(starts, -1)
			colSpans, colStarts = append(colSpans, 1), append(colStarts, -1)
			mins, maxs = append(mins, a), append(maxs, b)
		}
		run = nil
	}
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			run = append(run, c)
			continue
		}
		cs := l.styles.Style(c)
		if cs.Display == "none" || cs.Position == "absolute" || cs.Position == "fixed" {
			continue
		}
		flush()
		bm := l.boxMetrics(cs, cw)
		a, b := l.contentWidths(c, cs, cw)
		if cs.Width != nil && !cs.Width.HasPercent() {
			if w, ok := l.cssWidth(cs, bm, cw); ok {
				a, b = w, w
			}
		}
		extra := bm.hExtra() + bm.m[css.Left] + bm.m[css.Right]
		span, start := gridRowSpanStart(cs.GridRow)
		spans, starts = append(spans, span), append(starts, start)
		cspan, cstart := gridColSpanStart(cs.GridColumn)
		colSpans, colStarts = append(colSpans, cspan), append(colStarts, cstart)
		mins, maxs = append(mins, a+extra), append(maxs, b+extra)
	}
	flush()
	if len(spans) == 0 {
		return 0, 0
	}
	dense := strings.Contains(st.GridAutoFlow, "dense")
	cols, _, ncols, _ := columnFlowPlace(spans, starts, colSpans, colStarts, dense)
	var gap float64
	if ncols > 1 && !st.ColumnGap.HasPercent() {
		gap = max(st.ColumnGap.ResolveVP(l.vp, st.FontSize.Value, st.RemBase(), cw), 0)
	}
	colMn := make([]float64, ncols)
	colMx := make([]float64, ncols)
	for i, col := range cols {
		if colSpans[i] == 1 {
			colMn[col] = max(colMn[col], mins[i])
			colMx[col] = max(colMx[col], maxs[i])
		}
	}
	for i, col := range cols {
		if colSpans[i] == 1 {
			continue
		}
		end := col + colSpans[i]
		spread := func(dst []float64, want float64) {
			have := gap * float64(colSpans[i]-1)
			for c := col; c < end; c++ {
				have += dst[c]
			}
			if want > have {
				add := (want - have) / float64(colSpans[i])
				for c := col; c < end; c++ {
					dst[c] += add
				}
			}
		}
		spread(colMx, maxs[i])
		spread(colMn, mins[i])
	}
	for col := range colMx {
		mn = max(mn, colMn[col])
		mx += colMx[col]
	}
	mx += gap * float64(ncols-1)
	return mn, mx
}

// flexItemCount returns how many flex items n's children form, with
// the same segmentation flexItems uses: every element child is one
// item, and a run of text between elements is one anonymous item
// unless it is whitespace only.
func (l *layouter) flexItemCount(n *dom.Node) int {
	count := 0
	var run []*dom.Node
	flush := func() {
		if len(run) > 0 && !l.isWhitespaceRun(run) {
			count++
		}
		run = nil
	}
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			run = append(run, c)
			continue
		}
		cs := l.styles.Style(c)
		if cs.Display == "none" {
			continue
		}
		if c.Tag == "input" && strings.EqualFold(strings.TrimSpace(c.Attr["type"]), "hidden") {
			continue
		}
		if cs.Position == "absolute" || cs.Position == "fixed" {
			continue
		}
		flush()
		count++
	}
	flush()
	return count
}

// sameBgColor reports whether two inline background colors are the
// same paint (both unset, or equal values).
func sameBgColor(a, b *css.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// fragEnd is the latest fragment of an inline element: its index in
// l.prims and the right padding+border to add if it turns out to be the
// element's last fragment.
type fragEnd struct {
	idx   int
	right float64
}

// inlineFrag is the border-box rectangle one line contributes to an
// inline element.
type inlineFrag struct {
	n              *dom.Node
	left, right    float64
	top, bottom    float64
	padL, padR     float64 // left / right padding+border
	hExtra, vExtra float64 // horizontal / vertical padding+border totals
}

// emitInlineBoxes records, for geometry queries only, the border box of
// every inline element that has content on this line (Issue #529). A
// fragment spans its cells horizontally; vertically it is the element's
// own font content area (not its line-height, as in browsers) around
// the cell's baseline, widened by the element's top/bottom padding and
// border. The left padding+border goes on the element's first fragment
// and the right on its last, so a wrapped element does not stick out
// past the line edges. The engine reserves no space for inline padding
// or border, so the box can overlap its neighbors.
func (l *layouter) emitInlineBoxes(cells []cellr, adv []float64, x0, baseline, cw float64) {
	var frags []inlineFrag
	cx := x0
	for i := 0; i < len(cells); {
		c := &cells[i]
		var start *dom.Node
		switch {
		case c.marker != nil:
		case c.ctrl != nil:
			if c.ctrl.node != nil {
				start = c.ctrl.node.Parent
			}
		case c.src == nil:
		case c.src.IsText() || c.img != nil || c.ruby != nil:
			start = c.src.Parent
		default: // the quotation marks of a <q> belong to the <q> itself
			start = c.src
		}
		// A run of cells from the same source shares one ancestor walk.
		j, w := i, 0.0
		for j == i || (j < len(cells) && cells[j].src == c.src && cells[j].ctrl == c.ctrl && cells[j].marker == c.marker) {
			w += adv[j]
			j++
		}
		for a := start; a != nil; a = a.Parent {
			ast := l.styles.Style(a)
			if ast == nil || isBlockLevel(ast.Display) {
				break
			}
			bm := l.boxMetrics(ast, cw)
			face, fs := l.face(ast), ast.FontSize.Value
			top := baseline - c.shift - face.LineAscent(fs) - bm.p[css.Top] - bm.b[css.Top]
			bottom := baseline - c.shift + face.LineDescent(fs) + bm.p[css.Bottom] + bm.b[css.Bottom]
			found := false
			for k := len(frags) - 1; k >= 0; k-- {
				if f := &frags[k]; f.n == a {
					f.left, f.right = min(f.left, cx), max(f.right, cx+w)
					f.top, f.bottom = min(f.top, top), max(f.bottom, bottom)
					found = true
					break
				}
			}
			if !found {
				frags = append(frags, inlineFrag{n: a, left: cx, right: cx + w, top: top, bottom: bottom,
					padL:   bm.p[css.Left] + bm.b[css.Left],
					padR:   bm.p[css.Right] + bm.b[css.Right],
					hExtra: bm.hExtra(),
					vExtra: bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Top] + bm.b[css.Bottom]})
			}
		}
		cx += w
		i = j
	}
	for _, f := range frags {
		left := f.left
		if !l.fragSeen[f.n] {
			l.fragSeen[f.n] = true
			left -= f.padL
		}
		l.emit(prim{kind: pInlineBox, node: f.n, from: f.n, x: left, y: f.top, w: f.right - left, h: f.bottom - f.top, lw: f.hExtra, base: f.vExtra})
		l.fragLast[f.n] = fragEnd{idx: len(l.prims) - 1, right: f.padR}
	}
}

// closeInlineBoxes widens each inline element's last fragment by its
// right padding and border once the whole inline run has been laid out.
func (l *layouter) closeInlineBoxes() {
	for n, e := range l.fragLast {
		if e.idx < len(l.prims) && l.prims[e.idx].kind == pInlineBox && l.prims[e.idx].node == n {
			l.prims[e.idx].w += e.right
		}
	}
}
