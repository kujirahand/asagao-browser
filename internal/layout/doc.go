// Package layout builds the box tree, performs block and table layout, and paginates the result.
//
// Layout runs in a single continuous "flow" coordinate space (as if the page
// were infinitely tall) and records drawing primitives plus atomic units
// (lines, table rows). Pagination then picks page starts between units and
// maps each primitive to a page.
package layout

import (
	"math"
	"sort"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// Options configures page geometry. All values are in points.
type Options struct {
	// DynamicMask is the host resolver for external CSS masks.
	DynamicMask func(string) string
	// FramePage, when set, is consulted for an <iframe> before its
	// srcdoc or src file: the host returns the page of the frame's
	// live document (laid out from the tree it passes back through
	// LayoutFrameTree), or nil to fall back to the static sources.
	// It lets a browsing host draw the document a frame's scripts
	// actually produced, with that document's own form controls.
	FramePage FramePageFunc
	// NamedPage enables print page names and resolves their physical
	// dimensions and margins. An unrecognized name uses default geometry.
	NamedPage func(name string) (PageGeometry, error)

	// Boxes requests element geometry instead of paginated drawing output.
	Boxes map[*dom.Node]BoxGeometry
	// Continuous lays out the outer document on one page sized to its flow.
	// PageHeight remains the fallback for an empty document and for framesets.
	Continuous bool
	// MaxPageHeight, in continuous output only, splits the page into
	// horizontal bands of at most this height (points) instead of one
	// page of the full flow height. Zero means a single page. The
	// raster PNG paths set it so each band's bitmap stays within the
	// raster size limits (Issue #356); the viewer leaves it zero.
	MaxPageHeight float64
	// ColorEmoji enables bitmap emoji metrics for the screen renderer.
	ColorEmoji bool
	// NoRepeatThead disables repeated table headings on continuation pages.
	NoRepeatThead                                    bool
	Warn                                             *warn.Collector
	PageWidth, PageHeight                            float64
	MarginTop, MarginRight, MarginBottom, MarginLeft float64
	// BaseDir resolves relative image paths and inline stylesheet font sources.
	BaseDir string
	// RootDir confines every file a document reads during one conversion.
	// It stays the outermost document's BaseDir while nested frame
	// documents resolve their references against their own directory.
	// Empty means BaseDir; Layout fills it in.
	RootDir string
	// AllowExternalFiles lets document resources lie outside
	// RootDir; see filex.ReadUnder.
	AllowExternalFiles bool
	// Scale shrinks (<1) or enlarges (>1) the content; 0 or less means 1.
	// Layout runs on a virtual page of the real size divided by Scale.
	Scale float64
	// Zoom is the text zoom of the styles passed to Layout. Layout hands
	// it to the styles of nested frame documents, which it computes itself.
	Zoom css.TextZoom

	// depth is the frame nesting level; 0 for the outermost document.
	depth int
	// frames counts the frame documents laid out so far, shared by all
	// nested layouts of one conversion. Layout creates it when nil.
	frames *int
	// work counts layout work units, shared by all nested layouts of one
	// conversion like frames, so frame documents cannot each spend a full
	// budget. Layout creates it when nil.
	work *int
	// imgDecode counts the pixels fully decoded in the layout stage to
	// validate images for warnings, shared by all nested layouts of one
	// conversion like work, so frame documents cannot each spend a full
	// budget. Layout creates it when nil.
	imgDecode *int
	// fontFiles bounds document font loading across one layout and its frames.
	fontFiles *documentFontFiles
}

// FramePageFunc supplies the laid-out page of an <iframe>'s live
// document. w and h are the frame's content box in virtual units.
// A nil page (and nil error) means the host has no live document
// for the element and layout falls back to srcdoc and src.
type FramePageFunc func(el *dom.Node, fonts *text.FontSet, opt Options, w, h float64) (*Page, error)

// PageGeometry is the print page size and its four margins, in points.
type PageGeometry struct {
	Width, Height float64
	Margins       [4]float64
}

// BoxGeometry records continuous layout coordinates in points.
type BoxGeometry struct {
	X, Y, Width, Height       float64
	ClientWidth, ClientHeight float64
}

// addInlineFragment unions one line fragment of an inline element into
// boxes. The client size is the union minus the element's padding and
// border, as for blocks.
func addInlineFragment(boxes map[*dom.Node]BoxGeometry, p prim) {
	g, ok := boxes[p.node]
	if !ok {
		boxes[p.node] = BoxGeometry{p.x, p.y, p.w, p.h, max(0, p.w-p.lw), max(0, p.h-p.base)}
		return
	}
	x0, y0 := min(g.X, p.x), min(g.Y, p.y)
	x1, y1 := max(g.X+g.Width, p.x+p.w), max(g.Y+g.Height, p.y+p.h)
	w, h := x1-x0, y1-y0
	boxes[p.node] = BoxGeometry{x0, y0, w, h, max(0, w-p.lw), max(0, h-p.base)}
}

// addReplacedBox records the box of a control or image. A box already
// measured by block layout is kept, as it includes borders. Otherwise the
// drawn rectangle stands for both the border and the client box.
func addReplacedBox(boxes map[*dom.Node]BoxGeometry, n *dom.Node, p prim) {
	if _, ok := boxes[n]; !ok {
		boxes[n] = BoxGeometry{p.x, p.y, p.w, p.h, p.w, p.h}
	}
}

// PinKind selects how a pinned subtree follows the scroll position
// in a continuous (viewer) rendering.
type PinKind int

const (
	// PinFixed pins to the viewport: the subtree stays where the
	// initial containing block put it relative to the viewport.
	PinFixed PinKind = iota
	// PinSticky pins within its containing block: the subtree sticks
	// to an inset edge of the viewport while its containing block
	// scrolls past, clamped to that block.
	PinSticky
)

// Pin describes one pinned subtree (a position:fixed element, or a
// position:sticky element) of a continuous page, for renderers that
// scroll (Issue #284). Items, Links and Controls of the subtree
// carry the same *Pin in their Pin field; paginated output leaves
// every Pin nil (fixed content already repeats per page there).
// All coordinates are page coordinates in points.
//
// Only the outermost pinned ancestor governs a subtree: a pinned
// element nested inside another pinned subtree is listed in
// Page.Pins but its items carry the outer pin, so the subtree moves
// rigidly with it.
type Pin struct {
	Kind PinKind
	// Node is the pinned element.
	Node *dom.Node
	// X, Y, W, H is the pinned element's border box at its natural
	// (unscrolled) position.
	X, Y, W, H float64
	// VX, VY is the viewport position the subtree keeps while
	// scrolling (PinFixed only): its natural position at scroll 0,
	// in page coordinates.
	VX, VY float64
	// Top, Right, Bottom, Left are the sticky insets in points;
	// NaN means auto (PinSticky only).
	Top, Right, Bottom, Left float64
	// CBX, CBY, CBW, CBH is the containing block (the parent's
	// content box) a sticky element is clamped to (PinSticky only).
	CBX, CBY, CBW, CBH float64
	// ZIndex is the element's z-index; ZAuto says it was auto.
	ZIndex int
	ZAuto  bool
	// Seq is the pinned element's document order, for painting
	// pinned subtrees among themselves (positioned elements with
	// the same z-index paint in tree order).
	Seq int
}

// Offset returns the displacement (in points) that moves the pinned
// subtree from its natural position to its position when the
// viewport's top is at scrollY (page coordinates) and the viewport
// is viewH tall. Horizontal scrolling does not exist in the viewer,
// so dx is the fixed offset only.
func (p *Pin) Offset(scrollY, viewH float64) (dx, dy float64) {
	if p == nil {
		return 0, 0
	}
	switch p.Kind {
	case PinFixed:
		// The natural position sits at (scrollY + VY) in page
		// coordinates when the viewport top is scrollY.
		return p.VX - p.X, scrollY + p.VY - p.Y
	case PinSticky:
		// Only vertical sticking is computed: the viewer scrolls
		// vertically and fits the page to the window width, so the
		// Left/Right insets are recorded but not applied.
		if !math.IsNaN(p.Top) {
			dy = scrollY + p.Top - p.Y
			dy = min(max(dy, 0), max(p.CBY+p.CBH-(p.Y+p.H), 0))
		} else if !math.IsNaN(p.Bottom) {
			dy = scrollY + viewH - p.Bottom - (p.Y + p.H)
			dy = max(min(dy, 0), p.CBY-p.Y)
		}
		return 0, dy
	}
	return 0, 0
}

// Page is one laid-out page.
type Page struct {
	Width, Height float64
	// Name is the CSS print page name; empty means the unnamed page.
	Name          string
	documentFonts *documentFonts
	// Scale is the factor the renderer applies to all Items coordinates.
	Scale float64
	Items []Item
	Links []Link
	// Pins lists the pinned subtrees of a continuous page (see Pin);
	// empty in paginated output.
	Pins []*Pin
	// Labels are the text runs of <label> elements, each with the label as
	// Node and an empty Href. A viewer uses them to activate the labeled
	// control; they are not drawn.
	Labels []Link
	// Controls are the form controls of the page in document order. The
	// type=hidden inputs of the document are mixed in, in document order, on
	// the first page.
	Controls []Control
	Targets  []Target
}

// MarginFace resolves a print margin box through the same document-local
// font registrations and file limits as the page's body text.
func (p *Page) MarginFace(fonts *text.FontSet, st *css.Style) *text.Face {
	return p.documentFonts.face(fonts, st)
}

// Item is a drawing command.
type Item interface{ isItem() }

// ItemSource says where in the HTML source an Item came from. It is
// best-effort: items the layout cannot trace to an element carry none.
type ItemSource struct {
	// Line is the source line of the element's start tag; 0 if unknown.
	Line int
	// Tag is the element name and ID its id attribute (possibly empty).
	Tag, ID string
	// Path is the element path, such as /html/body/div[1]/p[2].
	Path string
	// CSS describes the winning CSS declaration for the item's primary
	// appearance property (e.g. "color from p.note (sheet 1 line 3)"), or "".
	CSS string
}

// TextItem draws Text with its baseline starting at (X, Y).
type TextItem struct {
	Unselectable bool
	Selection    css.SelectionStyle
	Text         string
	X, Y         float64
	Size         float64
	Bold         bool
	Italic       bool
	Face         *text.Face // resolved font; nil means the base face chosen by Bold and Italic
	Color        css.Color
	Underline    bool
	// LineThrough draws a strikethrough line across the text.
	LineThrough bool
	// Control is the form control this text is the label or content of;
	// nil for ordinary text. It is not used when drawing.
	Control *dom.Node
	// Pin is the pinned subtree this item belongs to (continuous
	// output only); nil for ordinary items. Not used when drawing.
	Pin *Pin
	// Source is the element the text came from; the zero value when unknown. It
	// is not used when drawing (likewise on every other item type).
	Source ItemSource
}

// RectItem draws a rectangle; Fill and Stroke are optional.
type RectItem struct {
	X, Y, W, H float64
	Fill       *css.Color
	Stroke     *css.Color
	LineWidth  float64
	// RadiusX and RadiusY are the corner radii (top-left, top-right,
	// bottom-right, bottom-left); all zero means a square rectangle.
	RadiusX, RadiusY [4]float64
	// Control is the checkbox or radio this rectangle is the check mark of;
	// nil for ordinary rectangles and for the control's frame. It is not
	// used when drawing.
	Control *dom.Node
	// Pin is the pinned subtree this item belongs to (continuous
	// output only); nil for ordinary items.
	Pin    *Pin
	Source ItemSource
}

// LineItem draws a straight line. Style is "" or "solid" for a solid line,
// or "dashed" or "dotted".
type LineItem struct {
	X1, Y1, X2, Y2, LineWidth float64
	Color                     css.Color
	Style                     string
	// Pin is the pinned subtree this item belongs to (continuous
	// output only); nil for ordinary items.
	Pin    *Pin
	Source ItemSource
}

// ImageItem draws the image at Src, a file path resolved against Dir or a
// data: URI.
type ImageItem struct {
	Src, Dir   string
	X, Y, W, H float64
	// ClipX, ClipY, ClipW and ClipH give the element's content box when
	// the drawn rect (X, Y, W, H) must be clipped to it: object-fit
	// computed a concrete size larger than the box (cover, or none with
	// a larger image), or positioned it partly outside. ClipW <= 0 means
	// no clipping. The clip rect moves with the item (translate and
	// shiftItem shift it too).
	ClipX, ClipY, ClipW, ClipH float64
	// Node is the element (<img>, <svg>, ...) the image was laid out for;
	// nil when unknown. It is not used when drawing: the viewer uses it to
	// find the items to update when a lazy image arrives.
	Node *dom.Node
	// Opacity is the alpha the image is drawn with, from the element's
	// effective opacity. The zero value means not set: opaque. Read it
	// with Alpha.
	Opacity float64
	// Pin is the pinned subtree this item belongs to (continuous
	// output only); nil for ordinary items.
	Pin    *Pin
	Source ItemSource
}

// Alpha returns the alpha in 0..1 the image is drawn with; 1 when Opacity
// is not set.
func (it ImageItem) Alpha() float64 { return itemAlpha(it.Opacity) }

// itemAlpha maps an Opacity field to an alpha: the zero value (not set)
// and anything out of range count as opaque, since a fully transparent
// element is never turned into an item.
func itemAlpha(o float64) float64 {
	if o <= 0 || o >= 1 {
		return 1
	}
	return o
}

// BackgroundImageItem paints Src (a file path resolved against Dir, or a
// data: URI) as a CSS background. The image is clipped to the border box
// (X, Y, W, H), with RadiusX and RadiusY matching the background-color fill
// (all zero is a rectangle). One tile of size TileW × TileH has its top-left
// at (OriginX, OriginY); RepeatX and RepeatY tile from there. The tile is
// positioned against the padding box, which may differ from the clip.
type BackgroundImageItem struct {
	Src, Dir         string
	X, Y, W, H       float64
	RadiusX, RadiusY [4]float64
	OriginX, OriginY float64
	TileW, TileH     float64
	RepeatX, RepeatY bool
	// Opacity is the alpha the image is drawn with; the zero value
	// means not set: opaque. Read it with Alpha.
	Opacity float64
	// Pin is the pinned subtree this item belongs to (continuous
	// output only); nil for ordinary items.
	Pin    *Pin
	Source ItemSource
}

// Alpha returns the alpha in 0..1 the image is drawn with; 1 when Opacity
// is not set.
func (it BackgroundImageItem) Alpha() float64 { return itemAlpha(it.Opacity) }

// GradientStopF is a resolved color stop: Pos is the fraction (0..1, not
// clamped to that range) along the gradient line.
type GradientStopF struct {
	Pos   float64
	Color css.Color
}

// GradientItem paints a CSS linear-gradient() background. It is clipped to the
// border box (X, Y, W, H), with RadiusX and RadiusY matching the
// background-color fill. The gradient itself spans the padding box
// (GradX, GradY, GradW, GradH), which may differ from the clip, especially
// when a box is split across pages. (VX, VY) is the unit direction of the
// gradient line in page coordinates (y down) and LineLen its length; a point
// p lies at fraction 0.5 + (p - center)·V / LineLen.
//
// Kind selects the geometry (css.GradLinear, css.GradRadial or
// css.GradConic; the zero value is linear). A radial gradient is centered
// at (GradX+CX, GradY+CY) with radii RX and RY (LineLen is RX), and the
// fraction is the distance in radii. A conic gradient is centered the same
// way, and the fraction is the clockwise angle from the top, offset by From
// (radians), as a fraction of the turn. Repeat repeats the stops over their
// own span (repeating-*-gradient()).
type GradientItem struct {
	X, Y, W, H       float64
	RadiusX, RadiusY [4]float64
	GradX, GradY     float64
	GradW, GradH     float64
	VX, VY, LineLen  float64
	Stops            []GradientStopF
	Source           ItemSource
	Kind             int
	CX, CY           float64 // center, relative to (GradX, GradY)
	RX, RY           float64
	From             float64
	Repeat           bool
	// Pin is the pinned subtree this item belongs to (continuous
	// output only); nil for ordinary items.
	Pin *Pin
}

// ClipItem starts a clip to the rectangle (X, Y, W, H), or with End set ends
// the innermost one. Frameset pages and pages with an iframe contain them,
// always in pairs.
//
// A ClipItem whose Opacity is in (0, 1) also starts an opacity group (CSS
// group opacity, Issue #695): the items up to its End are drawn into an
// offscreen layer that is then composited once with alpha Opacity, so
// overlapping descendants do not blend with each other. Such a group
// clips to a rectangle far larger than any page. The zero value of
// Opacity means no group.
type ClipItem struct {
	X, Y, W, H float64
	End        bool
	// Opacity is the group alpha; see the type comment.
	Opacity float64
	// Pin is the pinned subtree this item belongs to (continuous
	// output only); nil for ordinary items.
	Pin    *Pin
	Source ItemSource
}

// Group reports whether it starts an opacity group, and its alpha.
func (it ClipItem) Group() (alpha float64, ok bool) {
	if it.End || !(it.Opacity > 0 && it.Opacity < 1) {
		return 1, false
	}
	return it.Opacity, true
}

func (ClipItem) isItem()            {}
func (TextItem) isItem()            {}
func (RectItem) isItem()            {}
func (LineItem) isItem()            {}
func (ImageItem) isItem()           {}
func (BackgroundImageItem) isItem() {}
func (GradientItem) isItem()        {}

// Layout lays out doc using the computed styles and returns the pages.
func Layout(doc *dom.Document, styles *css.Computed, fonts *text.FontSet, opt Options) ([]*Page, error) {
	scale := opt.Scale
	if scale <= 0 {
		scale = 1
	}
	if opt.frames == nil {
		opt.frames = new(int)
	}
	if opt.work == nil {
		opt.work = new(int)
	}
	if opt.imgDecode == nil {
		opt.imgDecode = new(int)
	}
	if opt.fontFiles == nil {
		opt.fontFiles = &documentFontFiles{}
	}
	if opt.RootDir == "" {
		opt.RootDir = opt.BaseDir
	}

	var pages []*Page
	if doc.Frameset != nil {
		page, err := layoutFrameset(doc.Frameset, fonts, scaleOptions(opt, scale), scale)
		if err != nil {
			return nil, err
		}
		pages = []*Page{page}
	} else {
		promoteBlockInInline(doc.Body, styles)
		runs, fixed, err := printRuns(doc.Body, styles, opt)
		if err != nil {
			return nil, err
		}
		geometry := make(map[string]PageGeometry)
		documentFaces := newDocumentFonts(styles.FontFaces, opt)
		imgs := make(map[string]*imgInfo)
		for _, run := range runs {
			runOpt := opt
			if run.name != "" {
				g, ok := geometry[run.name]
				if !ok {
					var err error
					g, err = opt.NamedPage(run.name)
					if err != nil {
						return nil, err
					}
					geometry[run.name] = g
				}
				runOpt.PageWidth, runOpt.PageHeight = g.Width, g.Height
				runOpt.MarginTop, runOpt.MarginRight, runOpt.MarginBottom, runOpt.MarginLeft = g.Margins[css.Top], g.Margins[css.Right], g.Margins[css.Bottom], g.Margins[css.Left]
			}
			run.addFixedChildren(doc.Body, styles, fixed)
			result, err := layoutFlow(doc, styles, fonts, scaleOptions(runOpt, scale), run, imgs, documentFaces)
			if err != nil {
				return nil, err
			}
			for _, page := range result {
				page.Name = run.name
				page.documentFonts = documentFaces
			}
			pages = append(pages, result...)
		}
		addHidden(doc.Body, pages)
	}
	for _, p := range pages {
		p.Width *= scale
		p.Height *= scale
		p.Scale = scale
	}
	return pages, nil
}

func scaleOptions(opt Options, scale float64) Options {
	if scale != 1 {
		// Lay out on a virtual page so that scaling it back gives the real page.
		opt.PageWidth /= scale
		opt.PageHeight /= scale
		opt.MarginTop /= scale
		opt.MarginRight /= scale
		opt.MarginBottom /= scale
		opt.MarginLeft /= scale
	}
	return opt
}

func layoutFlow(doc *dom.Document, styles *css.Computed, fonts *text.FontSet, opt Options, run printRun, imgs map[string]*imgInfo, documentFaces *documentFonts) ([]*Page, error) {
	l := &layouter{styles: styles, fonts: fonts, opt: opt, printRun: run, documentFonts: documentFaces, imgs: imgs, vp: styles.Viewport(), docRoot: doc.Body}
	cw := opt.PageWidth - opt.MarginLeft - opt.MarginRight
	l.rootPosCtx() // the initial containing block for positioned elements
	// The initial containing block has a definite height (the
	// page's content box), so a percentage relative offset on
	// the body itself can resolve against it.
	rootCb := l.pushCbCtx()
	rootCb.h, rootCb.definite = opt.PageHeight-opt.MarginTop-opt.MarginBottom, true
	l.pushCbDef(rootCb.h, true)
	bottom := l.block(doc.Body, styles.Style(doc.Body), opt.MarginLeft, 0, cw)
	l.popCbDef()
	l.popCbCtx()
	l.applyRelPending(rootCb)
	if l.err != nil {
		return nil, l.err
	}
	bottom = max(bottom, l.floatsBottom())
	// Elements positioned against the initial containing block
	// (and all fixed elements) are laid out last, once the flow
	// height is known.
	l.flushPosCtx(l.rootPosCtx())
	if l.err != nil {
		return nil, l.err
	}
	if opt.Boxes != nil {
		// Inline elements get no pBox; their line fragments are unioned
		// here and added afterwards, never replacing a measured box.
		inl := map[*dom.Node]BoxGeometry{}
		for _, p := range l.prims {
			switch p.kind {
			case pInlineBox:
				addInlineFragment(inl, p)
			case pBox:
				opt.Boxes[p.node] = BoxGeometry{p.x, p.y, p.w, p.h, max(0, p.w-p.lw), max(0, p.h-p.base)}
			case pControl:
				addReplacedBox(opt.Boxes, p.node, p)
			case pImage:
				if p.from != nil && (p.from.Tag == "img" || p.from.Tag == "svg") {
					addReplacedBox(opt.Boxes, p.from, p)
				}
			}
		}
		for n, g := range inl {
			if _, ok := opt.Boxes[n]; !ok {
				opt.Boxes[n] = g
			}
		}
		return nil, nil
	}
	bottom = max(bottom, l.absExtent())
	l.dropInvisible()
	l.sortPrimsByPaintOrder()
	return l.paginate(bottom), nil
}

// addHidden adds the input type=hidden elements under root to pages[0].Controls
// and sorts the Controls of every page into document order. Hidden inputs are
// found by walking the tree, so ones the layout never reaches (inside a
// display:none ancestor) are included. It does nothing without pages.
func addHidden(root *dom.Node, pages []*Page) {
	if len(pages) == 0 {
		return
	}
	order := map[*dom.Node]int{}
	var hidden []*dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.IsText() {
			return
		}
		order[n] = len(order)
		if n.Tag == "input" && strings.ToLower(strings.TrimSpace(n.Attr["type"])) == "hidden" {
			hidden = append(hidden, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	for _, n := range hidden {
		pages[0].Controls = append(pages[0].Controls, Control{Node: n, Kind: "hidden"})
	}
	key := func(c Control) int {
		if v, ok := order[c.Node]; ok {
			return v
		}
		if c.anchor != nil {
			if v, ok := order[c.anchor]; ok {
				return v
			}
		}
		return len(order)
	}
	for _, p := range pages {
		sort.SliceStable(p.Controls, func(i, j int) bool {
			return key(p.Controls[i]) < key(p.Controls[j])
		})
	}
}

// Link is a clickable line fragment in page coordinates.
type Link struct {
	Href       string
	X, Y, W, H float64
	// Node is the element that carries the link (an <a> element).
	Node *dom.Node
	// Pin is the pinned subtree this link belongs to (continuous
	// output only); nil for ordinary links.
	Pin *Pin
}

// Control is one form control drawn on a page. Coordinates are in points
// within the page. Each page lists its Controls in document order. An input
// type=hidden has Kind "hidden" and no rectangle (a zero position and size);
// it is listed on the first page, mixed in by document order. A frame
// document's controls are listed too, in the containing page, with
// their coordinates translated into page coordinates and their nodes
// still belonging to the frame's tree (Issue #819); hidden inputs
// inside a frame are the exception and are not listed.
type Control struct {
	Node *dom.Node
	// anchor, for a control merged from a live frame's page, is the
	// iframe element in this document. The control's node is not in
	// this document's tree, so the anchor gives it a document-order
	// position when controls are sorted (see addHidden).
	anchor *dom.Node
	// Kind is the lower-cased type attribute of an input as written in the
	// document ("text" when it is absent, e.g. "email"), or "select",
	// "textarea" or "button" for those elements. An unknown Kind behaves as
	// a text field.
	Kind       string
	X, Y, W, H float64
	// FontSize is the control's font size in points, as used to draw it.
	// Zero for hidden controls, which are not drawn.
	FontSize float64
	// TextColor is the computed foreground color used by live editors.
	TextColor css.Color
	// Baseline is the offset in points from the control's top edge to the
	// baseline of its first line of text, as drawn by the static renderer.
	// Zero for controls that draw no text (and for hidden controls). The
	// viewer aligns its live editors to this baseline.
	Baseline float64
	// Pin is the pinned subtree this control belongs to (continuous
	// output only); nil for ordinary controls.
	Pin *Pin
}

// Target identifies an element or heading in page coordinates.
type Target struct {
	ID, Title string
	Level     int
	X, Y      float64
}
