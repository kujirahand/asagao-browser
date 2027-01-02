package css

import (
	"math"
	"strconv"
	"strings"
	"sync"
)

// RootFontSize is the root font size in points (16px).
const RootFontSize = 12.0

// Side indexes for the [4] arrays in Style.
const (
	Top = iota
	Right
	Bottom
	Left
)

// Style is the computed style of a node. FontSize is always in points
// (UnitPT); other lengths are kept unresolved so layout can resolve them.
type Style struct {
	// Content is generated text; nil is the initial (no generated box) value.
	Content    *string
	UserSelect string // computed used value: auto, text or none
	Selection  SelectionStyle
	// vp is the viewport this style's document was computed against;
	// the cascade-internal resolutions (font-size, line-height) use
	// it. The zero value means DefaultViewport.
	vp Viewport
	// rootFS is the computed font-size (pt) of the document root element,
	// the base of rem units. Zero means not yet known (RootFontSize).
	rootFS  float64
	Display string
	// Position is "static", "relative", "absolute", "fixed" or
	// "sticky". Inset holds the top/right/bottom/left offsets indexed
	// by the Side constants; a nil entry means auto. Neither is
	// inherited.
	Position string
	// Appearance is "none" when the appearance property removes the
	// native styling of a form control; "" keeps the native look.
	// Other keywords are accepted but keep the native look too. Not
	// inherited.
	Appearance string
	// Visibility is "visible", "hidden" or "collapse". Inherited. A
	// hidden box keeps its place in the layout but is not painted.
	Visibility string
	// Opacity is the opacity property clamped to 0..1 (initial 1). Not
	// inherited; layout multiplies it down the ancestor chain.
	Opacity float64
	// Animated is true when the element names a CSS animation. Animations
	// do not run, so opacity:0 on such an element is usually the first
	// frame of a fade-in and must not hide it: its opacity is ignored.
	Animated bool
	// TransitionProps, TransitionDurations and TransitionDelays are the
	// transition-property list ("all" and "none" included as written)
	// and the transition-duration / transition-delay lists in seconds.
	// AnimationNames (case kept), AnimationDurations, AnimationDelays
	// (seconds) and AnimationIterations (math.Inf(1) for infinite) are
	// the animation longhand lists. Nothing is interpolated: scripting
	// only fires the transition and animation events (Issue #896). Not
	// inherited.
	TransitionProps     []string
	TransitionDurations []float64
	TransitionDelays    []float64
	AnimationNames      []string
	AnimationDurations  []float64
	AnimationDelays     []float64
	AnimationIterations []float64
	// OverflowX and OverflowY are "visible", "hidden", "clip",
	// "scroll" or "auto". Not inherited.
	OverflowX, OverflowY string
	EmptyClip            bool // clip: rect(...) with zero width or height
	// EmptyClipPath is set by a clip-path basic shape with no area
	// (rect(0 0 0 0), inset(50%), circle(0)): nothing of the box or
	// its descendants is painted. Not inherited.
	EmptyClipPath bool
	Inset         [4]*Length
	// ZIndex is the z-index of a positioned box. ZIndexAuto is true
	// when z-index computes to auto (the initial value), in which
	// case ZIndex is meaningless. Not inherited.
	ZIndex     int
	ZIndexAuto bool
	// Float is "none", "left" or "right"; Clear is "none", "left", "right"
	// or "both". Neither is inherited.
	Float string
	Clear string
	// ContainerType is the container-type: "" (normal, the initial
	// value), "inline-size" or "size". Not inherited. Layout makes an
	// element with either non-empty value the container that the container
	// query units (cqw, cqh, cqmin, cqmax) resolve against (Issue #662).
	ContainerType string
	// ContainerName is the container-name list: nil for none (the
	// initial value). Names are case-sensitive, so they are kept as
	// written. Not inherited. @container rules with a name only query a
	// container that carries it.
	ContainerName []string
	// Contain is the contain property as a bit set of the containXxx
	// constants below; 0 is the initial value (contain: none). Not
	// inherited. Only the size bits affect layout (through SizeContainment);
	// layout, style and paint are parsed and recorded but have no effect.
	Contain uint8
	// ContainIntrinsicW is contain-intrinsic-width; nil is none (the
	// initial value). Not inherited.
	ContainIntrinsicW *Length
	// ContainIntrinsicH is contain-intrinsic-height; nil is none. Not
	// inherited.
	ContainIntrinsicH *Length
	FontSize          Length
	FontWeight        int
	FontStyle         string
	FontFamily        []string // family names in order, unquoted
	Color             Color
	BackgroundColor   *Color
	// BoxShadows is the parsed box-shadow list; nil means none.
	// Not inherited.
	BoxShadows []BoxShadow
	// BackgroundImage is the first url() of background-image (a path or a
	// data: URI). Empty means none. Not inherited.
	BackgroundImage string
	// BackgroundGradient is the linear-gradient() of background-image, or
	// nil. It excludes BackgroundImage. Not inherited.
	BackgroundGradient *Gradient
	BackgroundRepeatX  bool // initial true (repeat)
	BackgroundRepeatY  bool
	// BackgroundPosX and BackgroundPosY are the CSS background-position.
	// A percentage aligns that fraction of the image with the same fraction
	// of the padding box; other units are offsets from the left and top.
	BackgroundPosX Length
	BackgroundPosY Length
	// BackgroundSize is BgSizeAuto, BgSizeCover, BgSizeContain or BgSizeLengths.
	BackgroundSize      int
	BackgroundSizeW     Length
	BackgroundSizeH     Length
	BackgroundSizeWAuto bool
	BackgroundSizeHAuto bool
	// BackgroundClip and BackgroundOrigin are BgBoxBorder (the clip
	// initial), BgBoxPadding (the origin initial) or BgBoxContent.
	// background-clip: text is not stored: it is rejected as invalid.
	BackgroundClip   int
	BackgroundOrigin int
	// ObjectFit is the object-fit keyword: "fill" (initial), "contain",
	// "cover", "none" or "scale-down". Not inherited.
	ObjectFit string
	// ObjectPosX and ObjectPosY are the object-position, resolved like
	// BackgroundPosX/Y: a percentage aligns that fraction of the image
	// with the same fraction of the box. The initial value is 50%.
	ObjectPosX Length
	ObjectPosY Length
	// SVG presentation properties (all inherited). A nil Fill or
	// Stroke means the property was not specified; the SVG defaults
	// (fill black, stroke none) then apply when the inline SVG is
	// serialized (Issue #823). StrokeWidth is likewise nil when
	// unspecified, the line keywords empty, and the opacities nil
	// (the initial value 1).
	Fill           *SVGPaint
	Stroke         *SVGPaint
	StrokeWidth    *Length
	StrokeLinecap  string // "butt", "round" or "square"
	StrokeLinejoin string // "miter", "round", "bevel", ...
	FillOpacity    *float64
	StrokeOpacity  *float64
	// MaskImage is the single url() of mask-image (Issue #352), or
	// empty. The Mask* fields mirror the Background* ones; the mask
	// positioning area is the border box. Not inherited.
	MaskImage     string
	MaskRepeatX   bool // initial true (repeat)
	MaskRepeatY   bool
	MaskPosX      Length
	MaskPosY      Length
	MaskSize      int
	MaskSizeW     Length
	MaskSizeH     Length
	MaskSizeWAuto bool
	MaskSizeHAuto bool
	TextAlign     string // left, right, center
	// TextIndent is text-indent (Issue #832); nil is 0. Inherited.
	TextIndent *Length
	// TransformTX and TransformTY are the translation of a
	// translate-only transform (Issue #832); nil is 0 on that axis.
	// TransformOK reports that the whole transform value consisted of
	// translate functions only and was parsed into them; any other
	// transform function leaves the transform unsupported. Not inherited.
	TransformTX, TransformTY *Length
	TransformOK              bool
	TextDecoration           string // none, underline, line-through, or both
	// LineHeight is a multiplier of the font size; LineHeightPt is an absolute
	// height. Both zero means the font's default line height.
	LineHeight   float64
	LineHeightPt float64
	// LineScale multiplies the used line height, whichever way it is
	// given ("normal" included); zero means 1. Only a text zoom sets it.
	LineScale float64
	Margin    [4]Length
	// MarginAuto marks sides declared as auto; their Length stays 0.
	// Only flex layout distributes free space into them for now.
	MarginAuto  [4]bool
	Padding     [4]Length
	BorderWidth [4]Length
	BorderColor [4]Color
	BorderStyle [4]string // "none", "solid", "dashed", "dotted" or "double"
	Width       *Length   // nil means auto
	// WidthKeyword is "max-content", "min-content" or "fit-content" when
	// width is an intrinsic sizing keyword (Width is then nil); "" otherwise.
	WidthKeyword string
	// MinWidth and MaxWidth constrain the used width; nil means auto
	// (min-width) or none (max-width). Not inherited.
	MinWidth *Length
	MaxWidth *Length
	// BorderBox is box-sizing: border-box: width, min-width and
	// max-width give the border-box width instead of the content-box
	// width. Not inherited.
	BorderBox bool
	Height    *Length // nil means auto; used by blocks, iframe, table cells, and images
	// MinHeight and MaxHeight constrain the used height of blocks; nil
	// means auto (min-height) or none (max-height). Not inherited.
	MinHeight *Length
	MaxHeight *Length
	// AspectRatio is the preferred width/height ratio from aspect-ratio;
	// 0 means no ratio (plain auto or unset). AspectRatioAuto is true
	// when the value carried the auto keyword. Not inherited.
	AspectRatio     float64
	AspectRatioAuto bool
	// Flex container and item properties. None are inherited. FlexBasis is
	// nil for auto (the item's width or content decides) and for content
	// (FlexBasisContent set: the content decides, ignoring width).
	// FlexShrink defaults to 1, FlexGrow to 0.
	GridColumns      GridColumns
	NamedGrid        *NamedGrid
	gridAreas        *NamedGrid
	gridTracks       []GridTrack
	gridRowTracks    []GridTrack
	GridArea         string
	GridColumn       GridLine // grid-column placement of a grid item
	GridRow          GridLine // grid-row placement of a grid item
	GridAutoFlow     string   // "" (row), "row dense", "column" or "column dense"
	FlexDirection    string   // row, row-reverse, column or column-reverse
	FlexWrap         string   // nowrap, wrap or wrap-reverse
	JustifyContent   string   // flex-start, flex-end, center, space-between, space-around or space-evenly
	AlignItems       string   // stretch, flex-start, flex-end, center or baseline
	AlignSelf        string   // auto, stretch, flex-start, flex-end, center or baseline
	FlexGrow         float64
	FlexShrink       float64
	FlexBasis        *Length
	FlexBasisContent bool
	RowGap           Length
	ColumnGap        Length
	// PageBreakBefore forces a page break before the box.
	// PageBreakAfter forces one after the box. PageBreakAfterAvoid keeps the
	// end of the box with the following content when the two fit on one page.
	// PageBreakInsideAvoid keeps the box whole when it fits in one page's
	// usable height; a taller box may still split.
	// PageName names the print page type (empty is auto).
	PageName             string
	PageBreakBefore      bool
	PageBreakAfter       bool
	PageBreakAfterAvoid  bool
	PageBreakInsideAvoid bool
	// BorderRadiusX and BorderRadiusY are the horizontal and vertical corner
	// radii, ordered top-left, top-right, bottom-right, bottom-left.
	BorderRadiusX [4]Length
	BorderRadiusY [4]Length

	// VerticalAlign is the vertical-align keyword (sub, super, text-top,
	// text-bottom, middle, top or bottom). It is empty for baseline and
	// when a length or percentage is set (VerticalAlignLen). Not inherited.
	VerticalAlign    string
	VerticalAlignLen *Length

	// List styling properties (all inherited). ListStyleType is a CSS
	// keyword ("disc", "decimal", "none", etc.) unless ListStyleString is
	// true, in which case it is a literal marker string. ListStylePosition
	// is "outside" or "inside". ListStyleImage is a url() path or data:
	// URI, or empty for none.
	ListStyleType     string
	ListStyleString   bool
	ListStylePosition string
	ListStyleImage    string

	borderColorSet [4]bool
	borderStyleSet [4]bool
	lhLen          *Length
	// customs holds the node's resolved custom properties (--name),
	// inherited from its parent and overridden by its own declarations.
	customs map[string]string
}

// BorderColorSet reports whether side i's border color was given
// explicitly, rather than defaulting to the element's color.
func (s *Style) BorderColorSet(i int) bool { return s.borderColorSet[i] }

// BorderStyleSet reports whether side i's border style was given
// explicitly, rather than being the initial "none".
func (s *Style) BorderStyleSet(i int) bool { return s.borderStyleSet[i] }

// Bold reports whether the font weight is bold.
func (s *Style) Bold() bool { return s.FontWeight >= 700 }

func (s *Style) Italic() bool { return s.FontStyle == "italic" || s.FontStyle == "oblique" }

func defaultStyle() *Style {
	s := &Style{
		Display:           "inline",
		Position:          "static",
		ZIndexAuto:        true,
		Float:             "none",
		Clear:             "none",
		FontSize:          Length{Value: RootFontSize, Unit: UnitPT},
		FontWeight:        400,
		FontStyle:         "normal",
		TextAlign:         "left",
		TextDecoration:    "none",
		FlexDirection:     "row",
		Visibility:        "visible",
		Opacity:           1,
		OverflowX:         "visible",
		OverflowY:         "visible",
		FlexWrap:          "nowrap",
		JustifyContent:    "flex-start",
		AlignItems:        "stretch",
		AlignSelf:         "auto",
		FlexShrink:        1,
		ListStyleType:     "disc",
		ListStylePosition: "outside",
		ObjectFit:         "fill",
	}
	s.resetBoxes()
	s.resetBackground()
	s.ObjectPosX = Length{Value: 50, Unit: UnitPercent}
	s.ObjectPosY = Length{Value: 50, Unit: UnitPercent}
	s.resetMask()
	return s
}

// resetBackground restores the background longhands to their initial values.
func (s *Style) resetBackground() {
	s.BackgroundColor = nil
	s.BackgroundImage = ""
	s.BackgroundGradient = nil
	s.BackgroundRepeatX = true
	s.BackgroundRepeatY = true
	s.BackgroundPosX = Length{Value: 0, Unit: UnitPercent}
	s.BackgroundPosY = Length{Value: 0, Unit: UnitPercent}
	s.BackgroundSize = BgSizeAuto
	s.BackgroundSizeW = Length{}
	s.BackgroundSizeH = Length{}
	s.BackgroundSizeWAuto = true
	s.BackgroundSizeHAuto = true
	s.BackgroundClip = BgBoxBorder
	s.BackgroundOrigin = BgBoxPadding
}

func (s *Style) resetBoxes() {
	for i := 0; i < 4; i++ {
		s.BorderWidth[i] = Length{Value: 3, Unit: UnitPX}
		s.BorderStyle[i] = "none"
	}
}

// inheritFrom returns a new style that carries inherited properties of p.
func inheritFrom(p *Style) *Style {
	s := defaultStyle()
	s.FontSize = p.FontSize
	s.rootFS = p.rootFS
	s.FontWeight = p.FontWeight
	s.FontStyle = p.FontStyle
	s.FontFamily = p.FontFamily
	s.Color = p.Color
	s.TextAlign = p.TextAlign
	s.TextIndent = p.TextIndent
	s.TextDecoration = p.TextDecoration
	s.Visibility = p.Visibility
	s.Selection = p.Selection
	if p.UserSelect == "none" {
		s.UserSelect = p.UserSelect
	}
	s.LineHeight = p.LineHeight
	s.LineHeightPt = p.LineHeightPt
	s.ListStyleType = p.ListStyleType
	s.ListStyleString = p.ListStyleString
	s.ListStylePosition = p.ListStylePosition
	s.ListStyleImage = p.ListStyleImage
	s.Fill = p.Fill
	s.Stroke = p.Stroke
	s.StrokeWidth = p.StrokeWidth
	s.StrokeLinecap = p.StrokeLinecap
	s.StrokeLinejoin = p.StrokeLinejoin
	s.FillOpacity = p.FillOpacity
	s.StrokeOpacity = p.StrokeOpacity
	s.customs = p.customs
	s.vp = p.vp
	return s
}

// parseFontFamily splits a comma-separated family list, trimming whitespace
// and surrounding quotes from each name.
func parseFontFamily(v string) []string {
	var out []string
	for _, f := range splitFamilyList(v) {
		f = strings.TrimSpace(f)
		if len(f) >= 2 && (f[0] == '"' || f[0] == '\'') && f[len(f)-1] == f[0] {
			f = strings.TrimSpace(unescapeString(f[1 : len(f)-1]))
		}
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// splitTokens splits on whitespace outside parentheses.
func splitTokens(v string) []string {
	var out []string
	depth, start := 0, -1
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		}
		space := depth == 0 && (c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f')
		if space {
			if start >= 0 {
				out = append(out, v[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, v[start:])
	}
	return out
}

// expand4 maps 1-4 values to top, right, bottom, left.
func expand4[T any](v []T) ([4]T, bool) {
	var o [4]T
	switch len(v) {
	case 1:
		o = [4]T{v[0], v[0], v[0], v[0]}
	case 2:
		o = [4]T{v[0], v[1], v[0], v[1]}
	case 3:
		o = [4]T{v[0], v[1], v[2], v[1]}
	case 4:
		o = [4]T{v[0], v[1], v[2], v[3]}
	default:
		return o, false
	}
	return o, true
}

// Box shorthands (margin/padding) repeat the same few values across a
// whole document, so successful parses are memoized in a small
// fixed-size table: bounded memory by construction, unlike an
// ever-growing map keyed by page-supplied strings.
const boxCacheSlots = 512

type boxCacheEntry struct {
	key string
	val [4]Length
	ok  bool
}

var (
	boxCacheMu sync.Mutex
	boxCache   [boxCacheSlots]boxCacheEntry
)

func boxCacheSlot(v string) uint64 {
	// FNV-1a, written out to avoid an allocation per lookup.
	h := uint64(14695981039346656037)
	for i := 0; i < len(v); i++ {
		h ^= uint64(v[i])
		h *= 1099511628211
	}
	return h % boxCacheSlots
}

func parseBoxLengths(v string) ([4]Length, bool) {
	slot := boxCacheSlot(v)
	boxCacheMu.Lock()
	e := boxCache[slot]
	boxCacheMu.Unlock()
	if e.ok && e.key == v {
		return e.val, true
	}
	res, ok := parseBoxLengthsRaw(v)
	// Only short values are cached, and the key is cloned: a value is
	// usually a substring of the whole stylesheet, and storing it
	// as-is would pin that entire backing string for the life of the
	// process (the same trap as the text measurement cache, PR #470).
	if ok && len(v) <= 64 {
		boxCacheMu.Lock()
		boxCache[slot] = boxCacheEntry{key: strings.Clone(v), val: res, ok: true}
		boxCacheMu.Unlock()
	}
	return res, ok
}

func parseBoxLengthsRaw(v string) ([4]Length, bool) {
	var ls []Length
	for _, t := range splitTokens(v) {
		if strings.EqualFold(t, "auto") {
			ls = append(ls, Length{})
			continue
		}
		l, ok := ParseLength(t)
		if !ok {
			return [4]Length{}, false
		}
		ls = append(ls, l)
	}
	return expand4(ls)
}

var sideNames = map[string]int{"top": Top, "right": Right, "bottom": Bottom, "left": Left}

var fontSizeKeywords = map[string]Length{
	"xx-small": {Value: 9, Unit: UnitPX}, "x-small": {Value: 10, Unit: UnitPX}, "small": {Value: 13, Unit: UnitPX}, "medium": {Value: 16, Unit: UnitPX},
	"large": {Value: 18, Unit: UnitPX}, "x-large": {Value: 24, Unit: UnitPX}, "xx-large": {Value: 32, Unit: UnitPX},
	"smaller": {Value: 0.8333, Unit: UnitEM}, "larger": {Value: 1.2, Unit: UnitEM},
}

func parseBorderStyle(t string) (string, bool) {
	switch strings.ToLower(t) {
	case "none", "hidden":
		return "none", true
	case "dashed", "dotted", "double":
		return strings.ToLower(t), true
	case "solid", "groove", "ridge", "inset", "outset":
		return "solid", true
	}
	return "", false
}

func parseBorderWidth(t string) (Length, bool) {
	switch strings.ToLower(t) {
	case "thin":
		return Length{Value: 1, Unit: UnitPX}, true
	case "medium":
		return Length{Value: 3, Unit: UnitPX}, true
	case "thick":
		return Length{Value: 5, Unit: UnitPX}, true
	}
	return ParseLength(t)
}

// setBorderSide applies a border shorthand value to side i.
func (s *Style) setBorderSide(i int, v string) {
	w, st := Length{Value: 3, Unit: UnitPX}, "none"
	var col Color
	colSet := false
	for _, t := range splitTokens(v) {
		if x, ok := parseBorderStyle(t); ok {
			st = x
		} else if l, ok := parseBorderWidth(t); ok {
			w = l
		} else if c, ok := ParseColor(t); ok {
			col, colSet = c, true
		}
	}
	s.BorderWidth[i], s.BorderStyle[i] = w, st
	s.borderStyleSet[i] = true
	s.BorderColor[i], s.borderColorSet[i] = col, colSet
}

// Corner indexes for Style.BorderRadiusX and BorderRadiusY.
const (
	TopLeft = iota
	TopRight
	BottomRight
	BottomLeft
)

// expandCorners maps 1-4 values to top-left, top-right, bottom-right,
// bottom-left.
func expandCorners(v []Length) ([4]Length, bool) {
	var o [4]Length
	switch len(v) {
	case 1:
		o = [4]Length{v[0], v[0], v[0], v[0]}
	case 2:
		o = [4]Length{v[0], v[1], v[0], v[1]}
	case 3:
		o = [4]Length{v[0], v[1], v[2], v[1]}
	case 4:
		o = [4]Length{v[0], v[1], v[2], v[3]}
	default:
		return o, false
	}
	return o, true
}

func parseRadiusList(v string) ([]Length, bool) {
	var ls []Length
	for _, t := range splitTokens(v) {
		l, ok := ParseLength(t)
		if !ok || l.DefinitelyNegative() {
			return nil, false
		}
		ls = append(ls, l)
	}
	return ls, len(ls) > 0
}

// OverflowClips reports which axes this box clips, applying the
// computed-value adjustment of CSS Overflow 3: a visible axis
// computes to auto when the other axis is neither visible nor
// clip, and a clip axis computes to hidden when the other axis is
// neither visible nor clip. After the adjustment, any axis whose
// value is not visible clips.
func (s *Style) OverflowClips() (clipX, clipY bool) {
	ox, oy := s.OverflowX, s.OverflowY
	if ox == "visible" && oy != "visible" && oy != "clip" {
		ox = "auto"
	}
	if oy == "visible" && ox != "visible" && ox != "clip" {
		oy = "auto"
	}
	if ox == "clip" && oy != "visible" && oy != "clip" {
		ox = "hidden"
	}
	if oy == "clip" && ox != "visible" && ox != "clip" {
		oy = "hidden"
	}
	return ox != "visible", oy != "visible"
}

// isOverflowValue reports whether v is a valid overflow keyword.
func isOverflowValue(v string) bool {
	switch v {
	case "visible", "hidden", "clip", "scroll", "auto":
		return true
	}
	return false
}

// isAppearanceValue reports whether v is an appearance keyword other
// than "none" (which the caller handles): the native-look keywords of
// CSS Basic UI and the legacy values browsers accept.
func isAppearanceValue(v string) bool {
	switch v {
	case "auto", "button", "textfield", "searchfield", "textarea",
		"push-button", "slider-horizontal", "checkbox", "radio",
		"square-button", "menulist", "menulist-button", "listbox",
		"meter", "progress-bar":
		return true
	}
	return false
}

// setBorderRadius applies the border-radius shorthand: X radii, optionally
// followed by "/" and Y radii (which default to the X radii).
func (s *Style) setBorderRadius(val string) {
	xs, ys := val, ""
	hasY := false
	if i := strings.Index(val, "/"); i >= 0 {
		xs, ys, hasY = val[:i], val[i+1:], true
	}
	xl, ok := parseRadiusList(xs)
	if !ok {
		return
	}
	x, ok := expandCorners(xl)
	if !ok {
		return
	}
	y := x
	if hasY {
		yl, ok := parseRadiusList(ys)
		if !ok {
			return
		}
		if y, ok = expandCorners(yl); !ok {
			return
		}
	}
	s.BorderRadiusX, s.BorderRadiusY = x, y
}

// setCornerRadius applies a border-<corner>-radius longhand: X [Y].
func (s *Style) setCornerRadius(i int, val string) {
	ls, ok := parseRadiusList(val)
	if !ok || len(ls) > 2 {
		return
	}
	s.BorderRadiusX[i], s.BorderRadiusY[i] = ls[0], ls[len(ls)-1]
}

var cornerProps = map[string]int{
	"border-top-left-radius":     TopLeft,
	"border-top-right-radius":    TopRight,
	"border-bottom-right-radius": BottomRight,
	"border-bottom-left-radius":  BottomLeft,
}

// parseOpacity reads an opacity value: a number or a percentage. The
// result is not clamped.
func parseOpacity(v string) (float64, bool) {
	num, pct := strings.CutSuffix(strings.TrimSpace(v), "%")
	n, err := strconv.ParseFloat(num, 64)
	if err != nil || math.IsNaN(n) {
		return 0, false
	}
	if pct {
		n /= 100
	}
	return n, true
}

const (
	containSize uint8 = 1 << iota
	containInlineSize
	containLayout
	containStyle
	containPaint
)

// parseContain parses contain: none | strict | content |
// [ [ size | inline-size ] || layout || style || paint ]. Layout, style
// and paint are recorded but currently inert.
func parseContain(v string) (uint8, bool) {
	tokens := strings.Fields(strings.ToLower(v))
	if len(tokens) == 0 {
		return 0, false
	}
	if len(tokens) == 1 {
		switch tokens[0] {
		case "none":
			return 0, true
		case "strict":
			return containSize | containLayout | containStyle | containPaint, true
		case "content":
			return containLayout | containStyle | containPaint, true
		}
	}

	var bits uint8
	for _, token := range tokens {
		var bit uint8
		switch token {
		case "size":
			bit = containSize
		case "inline-size":
			bit = containInlineSize
		case "layout":
			bit = containLayout
		case "style":
			bit = containStyle
		case "paint":
			bit = containPaint
		default:
			return 0, false
		}
		if bits&bit != 0 {
			return 0, false
		}
		bits |= bit
	}
	if bits&(containSize|containInlineSize) == containSize|containInlineSize {
		return 0, false
	}
	return bits, true
}

// splitTopWS splits s on runs of CSS whitespace outside quotes, brackets
// and parentheses. strings.Fields is not used because spaces inside a
// calc() expression must remain part of one token.
func splitTopWS(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\\':
			i = skipEscape(s, i)
		case c == '"' || c == '\'':
			quote = c
		case c == '[' || c == '(':
			depth++
		case c == ']' || c == ')':
			depth--
		case isSpace(c) && depth == 0:
			if start < i {
				out = append(out, s[start:i])
			}
			for i+1 < len(s) && isSpace(s[i+1]) {
				i++
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// parseTextIndent reads text-indent: one length or percentage,
// optionally with the each-line / hanging keywords, which are accepted
// but have no effect. Any other token makes the value invalid, as in
// CSS (Issue #832).
func parseTextIndent(v string) (*Length, bool) {
	var out *Length
	for _, t := range splitTopWS(v) {
		switch strings.ToLower(t) {
		case "hanging", "each-line":
			continue
		}
		l, ok := ParseLength(t)
		if !ok || out != nil {
			return nil, false
		}
		out = &l
	}
	return out, out != nil
}

// splitTopCommas splits s on commas outside parentheses.
func splitTopCommas(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// parseTranslateTransform reads a transform value made only of
// translate(), translateX(), translateY() and translate3d() functions
// (Issue #832). Lengths cannot be added across units, so a second
// translation on the same axis makes the value unsupported. A missing
// axis is nil (0). ok reports a usable translation; wellFormed reports
// that the value is a syntactically valid transform list (including
// "none" and lists with unsupported functions such as rotate()): a
// well-formed value replaces an earlier transform in the cascade even
// when this engine cannot apply it, while a malformed one is an
// invalid declaration and leaves the earlier value in place.
func parseTranslateTransform(v string) (tx, ty *Length, ok, wellFormed bool) {
	v = strings.TrimSpace(v)
	if strings.EqualFold(v, "none") {
		return nil, nil, false, true
	}
	if v == "" {
		return nil, nil, false, false
	}
	arg := func(s string) (*Length, bool) {
		l, ok := ParseLength(strings.TrimSpace(s))
		if !ok {
			return nil, false
		}
		return &l, true
	}
	for i := 0; i < len(v); {
		if isSpace(v[i]) {
			i++
			continue
		}
		open := strings.IndexByte(v[i:], '(')
		if open < 0 {
			return nil, nil, false, false
		}
		name := strings.ToLower(strings.TrimSpace(v[i : i+open]))
		depth, end := 0, -1
		for j := i + open; j < len(v) && end < 0; j++ {
			switch v[j] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					end = j
				}
			}
		}
		if end < 0 {
			return nil, nil, false, false
		}
		args := splitTopCommas(v[i+open+1 : end])
		i = end + 1
		var fx, fy *Length
		var okx, oky bool
		switch name {
		case "translate":
			if len(args) < 1 || len(args) > 2 {
				return nil, nil, false, false
			}
			if fx, okx = arg(args[0]); !okx {
				return nil, nil, false, false
			}
			if len(args) == 2 {
				if fy, oky = arg(args[1]); !oky {
					return nil, nil, false, false
				}
			}
		case "translatex":
			if len(args) != 1 {
				return nil, nil, false, false
			}
			if fx, okx = arg(args[0]); !okx {
				return nil, nil, false, false
			}
		case "translatey":
			if len(args) != 1 {
				return nil, nil, false, false
			}
			if fy, oky = arg(args[0]); !oky {
				return nil, nil, false, false
			}
		case "translate3d":
			if len(args) != 3 {
				return nil, nil, false, false
			}
			if fx, okx = arg(args[0]); !okx {
				return nil, nil, false, false
			}
			if fy, oky = arg(args[1]); !oky {
				return nil, nil, false, false
			}
			if _, okz := arg(args[2]); !okz {
				return nil, nil, false, false
			}
		default:
			// A well-formed function this engine does not implement:
			// the value is a valid transform, just not a translation.
			return nil, nil, false, true
		}
		if (fx != nil && tx != nil) || (fy != nil && ty != nil) {
			return nil, nil, false, true
		}
		if fx != nil {
			tx = fx
		}
		if fy != nil {
			ty = fy
		}
	}
	return tx, ty, true, true
}

// parseContainIntrinsic reads one axis of a contain-intrinsic-* value:
// none | <length> | auto <length>. The engine has no memory of a
// previously rendered size, so auto is accepted and ignored: an
// auto <length> computes to the length itself.
func parseContainIntrinsic(v string) (*Length, bool) {
	tokens := splitTopWS(v)
	if len(tokens) == 1 && strings.EqualFold(tokens[0], "none") {
		return nil, true
	}
	if len(tokens) > 0 && strings.EqualFold(tokens[0], "auto") {
		tokens = tokens[1:]
	}
	if len(tokens) != 1 {
		return nil, false
	}
	l, ok := ParseLength(tokens[0])
	if !ok || l.DefinitelyNegative() {
		return nil, false
	}
	return &l, true
}

// parseContainIntrinsicSize reads the contain-intrinsic-size shorthand:
// one or two components, each as in parseContainIntrinsic. One
// component sets both axes; two set the width, then the height.
func parseContainIntrinsicSize(v string) (w, h *Length, ok bool) {
	tokens := splitTopWS(v)

	consume := func(i int) (*Length, int, bool) {
		if i >= len(tokens) {
			return nil, i, false
		}
		if strings.EqualFold(tokens[i], "none") {
			return nil, i + 1, true
		}
		if strings.EqualFold(tokens[i], "auto") {
			i++
			if i >= len(tokens) {
				return nil, i, false
			}
		}
		l, ok := ParseLength(tokens[i])
		if !ok || l.DefinitelyNegative() {
			return nil, i, false
		}
		return &l, i + 1, true
	}

	w, next, ok := consume(0)
	if !ok {
		return nil, nil, false
	}
	if next == len(tokens) {
		return w, w, true
	}
	h, next, ok = consume(next)
	if !ok || next != len(tokens) {
		return nil, nil, false
	}
	return w, h, true
}

// parseContainerType reads a container-type value and returns the
// Style.ContainerType it computes to: "" for normal (or a value that
// establishes no inline-size container), "inline-size" or "size". A
// whitespace-separated list such as "inline-size block-size" is accepted;
// it establishes the container when it contains inline-size or size.
func parseContainerType(v string) (string, bool) {
	toks := strings.Fields(strings.ToLower(v))
	if len(toks) == 0 {
		return "", false
	}
	if len(toks) == 1 && toks[0] == "normal" {
		return "", true
	}
	typ := ""
	for _, t := range toks {
		switch t {
		case "size":
			typ = "size"
		case "inline-size":
			if typ == "" {
				typ = "inline-size"
			}
		case "block-size":
		default:
			return "", false
		}
	}
	return typ, true
}

// parseContainerNames reads a container-name value: none (nil) or one or
// more custom identifiers. Names are case-sensitive and kept as written;
// only the none keyword is matched case-insensitively.
func parseContainerNames(v string) ([]string, bool) {
	toks := strings.Fields(v)
	if len(toks) == 0 {
		return nil, false
	}
	if len(toks) == 1 && strings.EqualFold(toks[0], "none") {
		return nil, true
	}
	for _, tok := range toks {
		if !isContainerName(tok) {
			return nil, false
		}
	}
	return toks, true
}

// parseContainerShorthand reads the container shorthand
// ("<name>+ [/ <type>]") and returns the container type and the
// container-name list it carries. The value is validated as a whole — an
// unknown type after the slash, a second slash or a malformed name makes
// the declaration invalid, so it cannot clear a container-type set
// earlier (and lint, which shares this parser, agrees). A lone type
// keyword without a slash ("container: inline-size") is accepted as the
// type. Names keep their case (container-name is case-sensitive).
func parseContainerShorthand(v string) (typ string, names []string, ok bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil, false
	}
	if !strings.Contains(v, "/") {
		if t, ok := parseContainerType(v); ok {
			return t, nil, true
		}
		// A bare name list establishes no container.
		names, ok := parseContainerNames(v)
		return "", names, ok
	}
	parts := strings.Split(v, "/")
	if len(parts) != 2 {
		return "", nil, false
	}
	if strings.TrimSpace(parts[0]) != "" {
		if names, ok = parseContainerNames(parts[0]); !ok {
			return "", nil, false
		}
	}
	typ, ok = parseContainerType(strings.TrimSpace(parts[1]))
	if !ok {
		return "", nil, false
	}
	return typ, names, true
}

// isContainerName reports whether tok can be a container-name: a
// custom identifier. none and the type keywords are not valid names.
func isContainerName(tok string) bool {
	switch strings.ToLower(tok) {
	case "none", "normal", "size", "inline-size", "block-size":
		return false
	}
	if tok == "" || tok[0] >= '0' && tok[0] <= '9' {
		return false
	}
	for _, r := range tok {
		if r != '-' && r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// apply applies one declaration. parentFontSize is in points.
func (s *Style) apply(prop, val string, parentFontSize float64) {
	if !strings.HasPrefix(prop, "--") {
		std, ok := normalizeVendorProp(prop)
		if !ok {
			return
		}
		prop = std
	}
	if decls, ok := expandLogical(prop, val); ok {
		for _, d := range decls {
			s.apply(d[0], d[1], parentFontSize)
		}
		return
	}
	lv := strings.ToLower(val)
	switch prop {
	case "container-type":
		if t, ok := parseContainerType(lv); ok {
			s.ContainerType = t
		}
	case "container-name":
		// val, not lv: container names are case-sensitive.
		if names, ok := parseContainerNames(val); ok {
			s.ContainerName = names
		}
	case "container":
		if t, names, ok := parseContainerShorthand(val); ok {
			s.ContainerType, s.ContainerName = t, names
		}
	case "contain":
		if bits, ok := parseContain(lv); ok {
			s.Contain = bits
		}
	case "contain-intrinsic-width":
		if l, ok := parseContainIntrinsic(val); ok {
			s.ContainIntrinsicW = l
		}
	case "contain-intrinsic-height":
		if l, ok := parseContainIntrinsic(val); ok {
			s.ContainIntrinsicH = l
		}
	case "contain-intrinsic-size":
		if w, h, ok := parseContainIntrinsicSize(val); ok {
			s.ContainIntrinsicW, s.ContainIntrinsicH = w, h
		}
	case "user-select":
		switch lv {
		case "auto", "none", "text":
			s.UserSelect = lv
		}
	case "text-indent":
		if l, ok := parseTextIndent(val); ok {
			s.TextIndent = l
		}
	case "transform":
		// A later well-formed transform replaces an earlier one,
		// including with an unsupported list, which leaves no
		// transform; a malformed value is an invalid declaration
		// and the earlier value stands (Issue #832).
		if tx, ty, ok, wf := parseTranslateTransform(val); wf {
			s.TransformTX, s.TransformTY, s.TransformOK = tx, ty, ok
		}
	case "display":
		if v, ok := normalizeDisplay(lv); ok {
			s.Display = v
		}
	case "box-shadow":
		if ss, ok := parseBoxShadow(val); ok {
			s.BoxShadows = ss
		}
	case "visibility":
		switch lv {
		case "visible", "hidden", "collapse":
			s.Visibility = lv
		}
	case "opacity":
		if v, ok := parseOpacity(lv); ok {
			s.Opacity = min(max(v, 0), 1)
		}
	case "animation", "animation-name":
		s.Animated = lv != "" && lv != "none"
		if prop == "animation" {
			s.applyAnimationShorthand(val)
		} else {
			s.AnimationNames = parseAnimationNames(val)
		}
	case "animation-duration":
		s.AnimationDurations = parseTimeList(lv, false)
	case "animation-delay":
		s.AnimationDelays = parseTimeList(lv, true)
	case "animation-iteration-count":
		s.AnimationIterations = parseIterationList(lv)
	case "transition":
		s.applyTransitionShorthand(val)
	case "transition-property":
		s.TransitionProps = parseTransitionProps(lv)
	case "transition-duration":
		s.TransitionDurations = parseTimeList(lv, false)
	case "transition-delay":
		s.TransitionDelays = parseTimeList(lv, true)
	case "overflow":
		parts := strings.Fields(lv)
		switch {
		case len(parts) == 1 && isOverflowValue(parts[0]):
			s.OverflowX, s.OverflowY = parts[0], parts[0]
		case len(parts) == 2 && isOverflowValue(parts[0]) && isOverflowValue(parts[1]):
			s.OverflowX, s.OverflowY = parts[0], parts[1]
		}
	case "overflow-x":
		if isOverflowValue(lv) {
			s.OverflowX = lv
		}
	case "overflow-y":
		if isOverflowValue(lv) {
			s.OverflowY = lv
		}
	case "grid-template":
		if grid, ok := parseNamedGrid(val); ok {
			s.gridAreas = grid
			s.gridTracks = nil
			s.gridRowTracks = nil
			if grid != nil {
				s.gridTracks = grid.Columns
				s.gridRowTracks = grid.RowTracks
			}
			s.GridColumns = GridColumns{}
		}
	case "grid-template-areas":
		if grid, ok := parseGridAreas(val); ok {
			s.gridAreas = grid
		}
	case "grid-template-rows":
		if lv == "none" {
			s.gridRowTracks = nil
		} else if tracks := parseGridTracks(lv); len(tracks) > 0 {
			s.gridRowTracks = tracks
		}
	case "grid-area":
		if validGridArea(val) {
			s.GridArea = strings.TrimSpace(val)
		}
	case "grid-column":
		if line, ok := ParseGridLine(lv); ok {
			s.GridColumn = line
		}
	case "grid-row":
		if line, ok := ParseGridLine(lv); ok {
			s.GridRow = line
		}
	case "grid-auto-flow":
		if flow, ok := parseGridAutoFlow(lv); ok {
			s.GridAutoFlow = flow
		}
	case "grid-template-columns":
		if columns, ok := parseGridColumns(lv); ok {
			s.GridColumns = columns
			s.gridTracks = nil
		} else if tracks := parseGridTracks(lv); len(tracks) > 0 {
			s.gridTracks = tracks
			s.GridColumns = GridColumns{}
		}
	case "clip":
		if lv == "auto" || isEmptyClipRect(lv) {
			s.EmptyClip = lv != "auto"
		}
	case "clip-path":
		s.EmptyClipPath = isEmptyClipPath(lv)
	case "position":
		switch lv {
		case "static", "relative", "absolute", "fixed", "sticky":
			s.Position = lv
		}
	case "appearance":
		if lv == "none" {
			s.Appearance = "none"
		} else if isAppearanceValue(lv) {
			s.Appearance = ""
		}
	case "z-index":
		if lv == "auto" {
			s.ZIndex, s.ZIndexAuto = 0, true
		} else if n, err := strconv.Atoi(lv); err == nil {
			s.ZIndex, s.ZIndexAuto = n, false
		}
	case "top", "right", "bottom", "left":
		i := sideNames[prop]
		if lv == "auto" {
			s.Inset[i] = nil
		} else if l, ok := ParseLength(val); ok {
			s.Inset[i] = &l
		}
	case "inset":
		toks := splitTokens(val)
		vals := make([]*Length, len(toks))
		valid := true
		for i, t := range toks {
			if strings.EqualFold(t, "auto") {
				continue
			}
			l, ok := ParseLength(t)
			if !ok {
				valid = false
				break
			}
			vals[i] = &l
		}
		if valid {
			if b, ok := expand4(vals); ok {
				s.Inset = b
			}
		}
	case "float":
		switch lv {
		case "none", "left", "right":
			s.Float = lv
		}
	case "clear":
		switch lv {
		case "none", "left", "right", "both":
			s.Clear = lv
		}
	case "font-size":
		l, ok := fontSizeKeywords[lv]
		if !ok {
			l, ok = ParseLength(val)
			if !ok || !validFontSizeLength(l) {
				return
			}
		}
		s.FontSize = Length{Value: l.ResolveVP(s.viewport(), parentFontSize, s.RemBase(), parentFontSize), Unit: UnitPT}
	case "font":
		s.applyFont(val, parentFontSize)
	case "font-weight":
		switch lv {
		case "bold", "bolder":
			s.FontWeight = 700
		case "normal", "lighter":
			s.FontWeight = 400
		default:
			if l, ok := ParseLength(val); ok && l.Unit == UnitNone {
				s.FontWeight = int(l.Value)
			}
		}
	case "font-style":
		if lv == "normal" || lv == "italic" || lv == "oblique" {
			s.FontStyle = lv
		}
	case "font-family":
		s.FontFamily = parseFontFamily(val)
	case "color":
		if c, ok := ParseColor(val); ok {
			s.Color = c
		}
	case "background-color":
		s.setBackgroundColor(val)
	case "background":
		s.applyBackground(val)
	case "background-image":
		s.setBackgroundImage(val)
	case "background-repeat":
		s.setBackgroundRepeat(val)
	case "background-position":
		s.setBackgroundPosition(val)
	case "background-size":
		s.setBackgroundSize(val)
	case "background-clip":
		s.setBackgroundClip(val)
	case "background-origin":
		s.setBackgroundOrigin(val)
	case "object-fit":
		switch lv {
		case "fill", "contain", "cover", "none", "scale-down":
			s.ObjectFit = lv
		}
	case "object-position":
		s.setObjectPosition(val)
	case "fill":
		if p, ok := parseSVGPaint(val); ok {
			s.Fill = p
		}
	case "stroke":
		if p, ok := parseSVGPaint(val); ok {
			s.Stroke = p
		}
	case "stroke-width":
		if l, ok := ParseLength(val); ok && !l.DefinitelyNegative() {
			s.StrokeWidth = &l
		}
	case "stroke-linecap":
		switch lv {
		case "butt", "round", "square":
			s.StrokeLinecap = lv
		}
	case "stroke-linejoin":
		switch lv {
		case "miter", "round", "bevel", "miter-clip", "arcs":
			s.StrokeLinejoin = lv
		}
	case "fill-opacity":
		if v, ok := parseOpacity(lv); ok {
			v = min(max(v, 0), 1)
			s.FillOpacity = &v
		}
	case "stroke-opacity":
		if v, ok := parseOpacity(lv); ok {
			v = min(max(v, 0), 1)
			s.StrokeOpacity = &v
		}
	case "mask":
		s.applyMask(val)
	case "mask-image", "-webkit-mask-image":
		s.setMaskImage(val)
	case "mask-repeat", "-webkit-mask-repeat":
		s.setMaskRepeat(val)
	case "mask-position", "-webkit-mask-position":
		s.setMaskPosition(val)
	case "mask-size", "-webkit-mask-size":
		s.setMaskSize(val)
	case "text-align":
		switch lv {
		case "left", "right", "center":
			s.TextAlign = lv
		case "justify", "start":
			s.TextAlign = "left"
		case "end":
			s.TextAlign = "right"
		}
	case "text-decoration", "text-decoration-line":
		switch {
		case strings.Contains(lv, "none"):
			s.TextDecoration = "none"
		case strings.Contains(lv, "underline") && strings.Contains(lv, "line-through"):
			s.TextDecoration = "underline line-through"
		case strings.Contains(lv, "underline"):
			s.TextDecoration = "underline"
		case strings.Contains(lv, "line-through"):
			s.TextDecoration = "line-through"
		}
	case "vertical-align":
		switch lv {
		case "baseline":
			s.VerticalAlign, s.VerticalAlignLen = "", nil
		case "sub", "super", "text-top", "text-bottom", "middle", "top", "bottom":
			s.VerticalAlign, s.VerticalAlignLen = lv, nil
		default:
			l, ok := ParseLength(val)
			if !ok || (l.Unit == UnitNone && l.Value != 0) {
				return
			}
			s.VerticalAlign, s.VerticalAlignLen = "", &l
		}
	case "line-height":
		if lv == "normal" {
			s.LineHeight, s.LineHeightPt, s.lhLen = 0, 0, nil
			return
		}
		l, ok := ParseLength(val)
		if !ok || l.DefinitelyNegative() {
			return
		}
		if l.Unit == UnitNone {
			s.LineHeight, s.LineHeightPt, s.lhLen = l.Value, 0, nil
		} else {
			s.lhLen = &l
		}
	case "margin":
		if b, ok := parseBoxLengths(val); ok {
			s.Margin = b
			s.MarginAuto = boxAutos(val)
		}
	case "padding":
		if b, ok := parseBoxLengths(val); ok {
			s.Padding = b
		}
	case "width":
		if lv == "max-content" || lv == "min-content" || lv == "fit-content" {
			// Intrinsic sizing keywords: layout sizes the box from its
			// content widths instead of filling the containing block.
			s.Width = nil
			s.WidthKeyword = lv
		} else if lv == "auto" {
			s.Width = nil
			s.WidthKeyword = ""
		} else if l, ok := ParseLength(val); ok && !l.DefinitelyNegative() {
			s.Width = &l
			s.WidthKeyword = ""
		}
	case "min-width":
		if lv == "auto" {
			s.MinWidth = nil
		} else if l, ok := ParseLength(val); ok && !l.DefinitelyNegative() {
			s.MinWidth = &l
		}
	case "max-width":
		if lv == "none" {
			s.MaxWidth = nil
		} else if l, ok := ParseLength(val); ok && !l.DefinitelyNegative() {
			s.MaxWidth = &l
		}
	case "box-sizing":
		switch lv {
		case "content-box":
			s.BorderBox = false
		case "border-box":
			s.BorderBox = true
		}
	case "height":
		// Percentage heights (and calc() with a percentage) are kept on
		// the style so positioned boxes with a definite containing block
		// height can resolve them; in-flow contexts where the parent
		// height is indefinite ignore HasPercent() lengths.
		if lv == "auto" {
			s.Height = nil
		} else if l, ok := ParseLength(val); ok && !l.DefinitelyNegative() {
			s.Height = &l
		}
	case "min-height":
		// Percentages are kept like height: they are ignored where the
		// parent height is indefinite.
		if lv == "auto" {
			s.MinHeight = nil
		} else if l, ok := ParseLength(val); ok && !l.DefinitelyNegative() {
			s.MinHeight = &l
		}
	case "max-height":
		if lv == "none" {
			s.MaxHeight = nil
		} else if l, ok := ParseLength(val); ok && !l.DefinitelyNegative() {
			s.MaxHeight = &l
		}
	case "aspect-ratio":
		if r, auto, ok := parseAspectRatio(val); ok {
			s.AspectRatio = r
			s.AspectRatioAuto = auto
		}
	case "flex-direction":
		switch lv {
		case "row", "row-reverse", "column", "column-reverse":
			s.FlexDirection = lv
		}
	case "flex-wrap":
		switch lv {
		case "nowrap", "wrap", "wrap-reverse":
			s.FlexWrap = lv
		}
	case "justify-content":
		switch lv {
		case "flex-start", "start", "left", "normal":
			s.JustifyContent = "flex-start"
		case "flex-end", "end", "right":
			s.JustifyContent = "flex-end"
		case "center", "space-between", "space-around", "space-evenly":
			s.JustifyContent = lv
		}
	case "align-items":
		if v, ok := alignValue(lv); ok {
			s.AlignItems = v
		}
	case "align-self":
		if lv == "auto" {
			s.AlignSelf = "auto"
		} else if v, ok := alignValue(lv); ok {
			s.AlignSelf = v
		}
	case "flex-grow":
		if l, ok := ParseLength(val); ok && l.Unit == UnitNone && l.Value >= 0 {
			s.FlexGrow = l.Value
		}
	case "flex-shrink":
		if l, ok := ParseLength(val); ok && l.Unit == UnitNone && l.Value >= 0 {
			s.FlexShrink = l.Value
		}
	case "flex-basis":
		s.setFlexBasis(lv, val)
	case "flex":
		s.setFlex(lv)
	case "gap":
		// The shorthand is atomic: one or two valid lengths, or the
		// whole declaration is dropped.
		parts := strings.Fields(lv)
		if len(parts) == 1 || len(parts) == 2 {
			row, ok1 := gapLength(parts[0], parts[0])
			col, ok2 := row, ok1
			if len(parts) == 2 {
				col, ok2 = gapLength(parts[1], parts[1])
			}
			if ok1 && ok2 {
				s.RowGap, s.ColumnGap = row, col
			}
		}
	case "row-gap":
		if l, ok := gapLength(lv, val); ok {
			s.RowGap = l
		}
	case "column-gap":
		if l, ok := gapLength(lv, val); ok {
			s.ColumnGap = l
		}
	case "page":
		if strings.EqualFold(val, "auto") {
			s.PageName = ""
		} else if pageIdentifier(val) {
			s.PageName = val
		}
	case "page-break-before", "break-before":
		// left and right force a break, same as always; they do not select a
		// left or right page. auto and avoid cancel a break.
		switch lv {
		case "always", "page", "left", "right":
			s.PageBreakBefore = true
		case "auto", "avoid":
			s.PageBreakBefore = false
		}
	case "page-break-after", "break-after":
		switch lv {
		case "always", "page", "left", "right":
			s.PageBreakAfter, s.PageBreakAfterAvoid = true, false
		case "avoid":
			s.PageBreakAfter, s.PageBreakAfterAvoid = false, true
		case "auto":
			s.PageBreakAfter, s.PageBreakAfterAvoid = false, false
		}
	case "page-break-inside", "break-inside":
		switch lv {
		case "avoid":
			s.PageBreakInsideAvoid = true
		case "auto":
			s.PageBreakInsideAvoid = false
		}
	case "border-radius":
		s.setBorderRadius(val)
	case "border":
		for i := 0; i < 4; i++ {
			s.setBorderSide(i, val)
		}
	case "border-width":
		var ls []Length
		for _, t := range splitTokens(val) {
			l, ok := parseBorderWidth(t)
			if !ok {
				return
			}
			ls = append(ls, l)
		}
		if b, ok := expand4(ls); ok {
			s.BorderWidth = b
		}
	case "border-style":
		var ss []string
		for _, t := range splitTokens(val) {
			x, ok := parseBorderStyle(t)
			if !ok {
				return
			}
			ss = append(ss, x)
		}
		if b, ok := expand4(ss); ok {
			s.BorderStyle = b
			s.borderStyleSet = [4]bool{true, true, true, true}
		}
	case "border-color":
		var cs []Color
		for _, t := range splitTokens(val) {
			c, ok := ParseColor(t)
			if !ok {
				return
			}
			cs = append(cs, c)
		}
		if b, ok := expand4(cs); ok {
			s.BorderColor = b
			s.borderColorSet = [4]bool{true, true, true, true}
		}
	case "list-style-type":
		s.setListStyleType(val)
	case "list-style-position":
		s.setListStylePosition(lv)
	case "list-style-image":
		s.setListStyleImage(val)
	case "list-style":
		s.setListStyle(val)
	default:
		if i, ok := cornerProps[prop]; ok {
			s.setCornerRadius(i, val)
			return
		}
		s.applySide(prop, val)
	}
}

// boxAutos reports which sides of a margin shorthand are declared auto,
// expanded like the lengths (1 value for all sides, 2 for vertical and
// horizontal, 3 for top, horizontal and bottom).
func boxAutos(v string) [4]bool {
	var flags []bool
	for _, t := range splitTokens(v) {
		flags = append(flags, strings.EqualFold(t, "auto"))
	}
	var out [4]bool
	switch len(flags) {
	case 1:
		out = [4]bool{flags[0], flags[0], flags[0], flags[0]}
	case 2:
		out = [4]bool{flags[0], flags[1], flags[0], flags[1]}
	case 3:
		out = [4]bool{flags[0], flags[1], flags[2], flags[1]}
	case 4:
		out = [4]bool{flags[0], flags[1], flags[2], flags[3]}
	}
	return out
}

// alignValue normalizes an align-items/align-self keyword; start and end
// read as flex-start and flex-end.
func alignValue(lv string) (string, bool) {
	switch lv {
	case "stretch", "center", "baseline":
		return lv, true
	case "flex-start", "start", "self-start":
		return "flex-start", true
	case "flex-end", "end", "self-end":
		return "flex-end", true
	}
	return "", false
}

// gapLength parses a row-gap/column-gap value; normal means zero.
func gapLength(lv, val string) (Length, bool) {
	if lv == "normal" {
		return Length{}, true
	}
	l, ok := ParseLength(val)
	return l, ok && !l.DefinitelyNegative()
}

// setFlexBasis applies a flex-basis value. auto clears the basis so
// the item's width decides; content is kept distinct (the flag), since
// it asks for the content size regardless of width.
func (s *Style) setFlexBasis(lv, val string) {
	switch lv {
	case "auto":
		s.FlexBasis, s.FlexBasisContent = nil, false
	case "content":
		s.FlexBasis, s.FlexBasisContent = nil, true
	default:
		if l, ok := ParseLength(val); ok && l.Value >= 0 {
			s.FlexBasis, s.FlexBasisContent = &l, false
		}
	}
}

// setFlex expands the flex shorthand. The grammar is
// "none | auto | initial | [ <grow> <shrink>? || <basis> ]": a lone number
// sets the grow factor with basis 0%, a lone length sets the basis with
// grow and shrink 1.
func (s *Style) setFlex(lv string) {
	switch lv {
	case "none":
		s.FlexGrow, s.FlexShrink, s.FlexBasis, s.FlexBasisContent = 0, 0, nil, false
		return
	case "auto":
		s.FlexGrow, s.FlexShrink, s.FlexBasis, s.FlexBasisContent = 1, 1, nil, false
		return
	case "initial":
		s.FlexGrow, s.FlexShrink, s.FlexBasis, s.FlexBasisContent = 0, 1, nil, false
		return
	}
	grow, shrink := -1.0, -1.0
	var basis *Length
	basisSeen, basisContent := false, false
	for _, p := range strings.Fields(lv) {
		if l, ok := ParseLength(p); ok && l.Unit == UnitNone && l.Value >= 0 {
			if grow < 0 {
				grow = l.Value
			} else if shrink < 0 {
				shrink = l.Value
			} else {
				return // a third number is invalid
			}
			continue
		}
		if p == "auto" || p == "content" {
			if basisSeen {
				return // a second basis is invalid
			}
			basisSeen, basisContent = true, p == "content"
			continue
		}
		if l, ok := ParseLength(p); ok && l.Value >= 0 {
			if basisSeen {
				return // a second basis is invalid
			}
			basisSeen = true
			b := l
			basis = &b
			continue
		}
		return // unknown token: drop the whole declaration
	}
	if grow < 0 && !basisSeen {
		return
	}
	if grow < 0 {
		grow = 1
	}
	if shrink < 0 {
		shrink = 1
	}
	if basis == nil && !basisSeen {
		// A numeric-only shorthand (flex: 1) uses a zero basis.
		zero := Length{Value: 0, Unit: UnitPercent}
		basis = &zero
	}
	s.FlexGrow, s.FlexShrink, s.FlexBasis, s.FlexBasisContent = grow, shrink, basis, basisContent
}

// applySide handles margin-top, border-left-width, and similar per-side properties.
// expandProp maps a written property to the longhand properties it
// sets, for invalid-at-computed-value-time tracking: a shorthand whose
// var() substitution fails unsets every longhand it would have set.
//
// The result is memoized per property name and shared between callers:
// it must not be mutated.
func expandProp(prop string) []string {
	if v, ok := expandPropCache.Load(prop); ok {
		return v.([]string)
	}
	out := expandPropUncached(prop)
	// Cache only real expansions. The identity result for an ordinary
	// longhand (or an unknown or custom property name, which a page can
	// invent without bound) is not stored, so the cache keys stay within
	// the fixed shorthand and logical property vocabulary.
	if len(out) != 1 || out[0] != prop {
		expandPropCache.Store(prop, out)
	}
	return out
}

// expandPropCache maps a property name to its expandProp result.
var expandPropCache sync.Map

func expandPropUncached(prop string) []string {
	sides := []string{"top", "right", "bottom", "left"}
	switch prop {
	case "margin", "padding":
		out := make([]string, 4)
		for i, sd := range sides {
			out[i] = prop + "-" + sd
		}
		return out
	case "border":
		var out []string
		for _, sd := range sides {
			for _, part := range []string{"width", "style", "color"} {
				out = append(out, "border-"+sd+"-"+part)
			}
		}
		return out
	case "all":
		return allLonghands
	case "border-top", "border-right", "border-bottom", "border-left":
		return []string{prop + "-width", prop + "-style", prop + "-color"}
	case "border-width", "border-style", "border-color":
		part := strings.TrimPrefix(prop, "border-")
		out := make([]string, 4)
		for i, sd := range sides {
			out[i] = "border-" + sd + "-" + part
		}
		return out
	case "background":
		return []string{"background-color", "background-image", "background-repeat", "background-position", "background-size", "background-clip", "background-origin"}
	case "mask":
		return []string{"mask-image", "mask-repeat", "mask-position", "mask-size"}
	case "flex":
		return []string{"flex-grow", "flex-shrink", "flex-basis"}
	case "font":
		return []string{"font-style", "font-weight", "font-size", "line-height", "font-family"}
	case "gap":
		return []string{"row-gap", "column-gap"}
	case "grid-template":
		return []string{"grid-template-columns", "grid-template-rows", "grid-template-areas"}
	case "inset":
		return []string{"top", "right", "bottom", "left"}
	case "text-decoration-line":
		return []string{"text-decoration"}
	case "container":
		return []string{"container-type", "container-name"}
	case "contain-intrinsic-size":
		return []string{"contain-intrinsic-width", "contain-intrinsic-height"}
	case "break-before":
		return []string{"page-break-before"}
	case "break-after":
		return []string{"page-break-after"}
	case "break-inside":
		return []string{"page-break-inside"}
	case "list-style":
		return []string{"list-style-type", "list-style-position", "list-style-image"}
	}
	if names, ok := logicalProps(prop); ok {
		var out []string
		for _, n := range names {
			out = append(out, expandPropUncached(n)...)
		}
		return out
	}
	return []string{prop}
}

// inheritedProp reports whether prop is inherited (its unset value is
// the parent's computed value rather than the initial value).
func inheritedProp(prop string) bool {
	switch prop {
	case "font-size", "font-weight", "font-style", "font-family",
		"color", "text-align", "text-decoration", "text-indent", "line-height", "visibility",
		"list-style-type", "list-style-position", "list-style-image",
		"fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin",
		"fill-opacity", "stroke-opacity":
		return true
	}
	return false
}

// copyLonghand copies one longhand property's fields from src to s.
// It restores the unset value of a property whose winning declaration
// was invalid at computed-value time.
func (s *Style) copyLonghand(src *Style, prop string) {
	switch prop {
	case "content":
		s.Content = src.Content
	case "user-select":
		s.UserSelect = src.UserSelect
	case "display":
		s.Display = src.Display
	case "box-shadow":
		s.BoxShadows = src.BoxShadows
	case "visibility":
		s.Visibility = src.Visibility
	case "opacity":
		s.Opacity = src.Opacity
	case "overflow-x":
		s.OverflowX = src.OverflowX
	case "overflow-y":
		s.OverflowY = src.OverflowY
	case "grid-template-columns":
		s.GridColumns = src.GridColumns
		s.gridTracks = src.gridTracks
	case "grid-template-rows":
		s.gridRowTracks = src.gridRowTracks
	case "grid-template-areas":
		s.gridAreas = src.gridAreas
	case "grid-area":
		s.GridArea = src.GridArea
	case "grid-column":
		s.GridColumn = src.GridColumn
	case "grid-row":
		s.GridRow = src.GridRow
	case "grid-auto-flow":
		s.GridAutoFlow = src.GridAutoFlow
	case "clip":
		s.EmptyClip = src.EmptyClip
	case "clip-path":
		s.EmptyClipPath = src.EmptyClipPath
	case "position":
		s.Position = src.Position
	case "appearance":
		s.Appearance = src.Appearance
	case "z-index":
		s.ZIndex, s.ZIndexAuto = src.ZIndex, src.ZIndexAuto
	case "top", "right", "bottom", "left":
		s.Inset[sideNames[prop]] = src.Inset[sideNames[prop]]
	case "float":
		s.Float = src.Float
	case "clear":
		s.Clear = src.Clear
	case "container-type":
		s.ContainerType = src.ContainerType
	case "container-name":
		s.ContainerName = src.ContainerName
	case "contain":
		s.Contain = src.Contain
	case "contain-intrinsic-width":
		s.ContainIntrinsicW = src.ContainIntrinsicW
	case "contain-intrinsic-height":
		s.ContainIntrinsicH = src.ContainIntrinsicH
	case "font-size":
		s.FontSize = src.FontSize
	case "font-weight":
		s.FontWeight = src.FontWeight
	case "font-style":
		s.FontStyle = src.FontStyle
	case "font-family":
		s.FontFamily = src.FontFamily
	case "color":
		s.Color = src.Color
	case "background-color":
		s.BackgroundColor = src.BackgroundColor
	case "background-image":
		s.BackgroundImage = src.BackgroundImage
		s.BackgroundGradient = src.BackgroundGradient
	case "background-repeat":
		s.BackgroundRepeatX, s.BackgroundRepeatY = src.BackgroundRepeatX, src.BackgroundRepeatY
	case "background-position":
		s.BackgroundPosX, s.BackgroundPosY = src.BackgroundPosX, src.BackgroundPosY
	case "background-size":
		s.BackgroundSize, s.BackgroundSizeW, s.BackgroundSizeH = src.BackgroundSize, src.BackgroundSizeW, src.BackgroundSizeH
		s.BackgroundSizeWAuto, s.BackgroundSizeHAuto = src.BackgroundSizeWAuto, src.BackgroundSizeHAuto
	case "background-clip":
		s.BackgroundClip = src.BackgroundClip
	case "background-origin":
		s.BackgroundOrigin = src.BackgroundOrigin
	case "object-fit":
		s.ObjectFit = src.ObjectFit
	case "object-position":
		s.ObjectPosX, s.ObjectPosY = src.ObjectPosX, src.ObjectPosY
	case "fill":
		s.Fill = src.Fill
	case "stroke":
		s.Stroke = src.Stroke
	case "stroke-width":
		s.StrokeWidth = src.StrokeWidth
	case "stroke-linecap":
		s.StrokeLinecap = src.StrokeLinecap
	case "stroke-linejoin":
		s.StrokeLinejoin = src.StrokeLinejoin
	case "fill-opacity":
		s.FillOpacity = src.FillOpacity
	case "stroke-opacity":
		s.StrokeOpacity = src.StrokeOpacity
	case "mask-image":
		s.MaskImage = src.MaskImage
	case "mask-repeat":
		s.MaskRepeatX, s.MaskRepeatY = src.MaskRepeatX, src.MaskRepeatY
	case "mask-position":
		s.MaskPosX, s.MaskPosY = src.MaskPosX, src.MaskPosY
	case "mask-size":
		s.MaskSize, s.MaskSizeW, s.MaskSizeH = src.MaskSize, src.MaskSizeW, src.MaskSizeH
		s.MaskSizeWAuto, s.MaskSizeHAuto = src.MaskSizeWAuto, src.MaskSizeHAuto
	case "text-align":
		s.TextAlign = src.TextAlign
	case "text-decoration":
		s.TextDecoration = src.TextDecoration
	case "text-indent":
		s.TextIndent = src.TextIndent
	case "transform":
		s.TransformTX, s.TransformTY, s.TransformOK = src.TransformTX, src.TransformTY, src.TransformOK
	case "line-height":
		s.LineHeight, s.LineHeightPt, s.lhLen = src.LineHeight, src.LineHeightPt, src.lhLen
	case "vertical-align":
		s.VerticalAlign, s.VerticalAlignLen = src.VerticalAlign, src.VerticalAlignLen
	case "width":
		s.Width, s.WidthKeyword = src.Width, src.WidthKeyword
	case "min-width":
		s.MinWidth = src.MinWidth
	case "max-width":
		s.MaxWidth = src.MaxWidth
	case "box-sizing":
		s.BorderBox = src.BorderBox
	case "height":
		s.Height = src.Height
	case "min-height":
		s.MinHeight = src.MinHeight
	case "max-height":
		s.MaxHeight = src.MaxHeight
	case "aspect-ratio":
		s.AspectRatio, s.AspectRatioAuto = src.AspectRatio, src.AspectRatioAuto
	case "flex-direction":
		s.FlexDirection = src.FlexDirection
	case "flex-wrap":
		s.FlexWrap = src.FlexWrap
	case "justify-content":
		s.JustifyContent = src.JustifyContent
	case "align-items":
		s.AlignItems = src.AlignItems
	case "align-self":
		s.AlignSelf = src.AlignSelf
	case "flex-grow":
		s.FlexGrow = src.FlexGrow
	case "flex-shrink":
		s.FlexShrink = src.FlexShrink
	case "flex-basis":
		s.FlexBasis, s.FlexBasisContent = src.FlexBasis, src.FlexBasisContent
	case "row-gap":
		s.RowGap = src.RowGap
	case "column-gap":
		s.ColumnGap = src.ColumnGap
	case "page":
		s.PageName = src.PageName
	case "page-break-before":
		s.PageBreakBefore = src.PageBreakBefore
	case "page-break-after":
		s.PageBreakAfter, s.PageBreakAfterAvoid = src.PageBreakAfter, src.PageBreakAfterAvoid
	case "page-break-inside":
		s.PageBreakInsideAvoid = src.PageBreakInsideAvoid
	case "border-radius":
		s.BorderRadiusX, s.BorderRadiusY = src.BorderRadiusX, src.BorderRadiusY
	case "list-style-type":
		s.ListStyleType, s.ListStyleString = src.ListStyleType, src.ListStyleString
	case "list-style-position":
		s.ListStylePosition = src.ListStylePosition
	case "list-style-image":
		s.ListStyleImage = src.ListStyleImage
	default:
		if i, ok := cornerProps[prop]; ok {
			s.BorderRadiusX[i], s.BorderRadiusY[i] = src.BorderRadiusX[i], src.BorderRadiusY[i]
			return
		}
		parts := strings.Split(prop, "-")
		if len(parts) == 2 {
			if i, ok := sideNames[parts[1]]; ok {
				switch parts[0] {
				case "margin":
					s.Margin[i], s.MarginAuto[i] = src.Margin[i], src.MarginAuto[i]
				case "padding":
					s.Padding[i] = src.Padding[i]
				}
			}
			return
		}
		if len(parts) == 3 && parts[0] == "border" {
			if i, ok := sideNames[parts[1]]; ok {
				switch parts[2] {
				case "width":
					s.BorderWidth[i] = src.BorderWidth[i]
				case "style":
					s.BorderStyle[i], s.borderStyleSet[i] = src.BorderStyle[i], src.borderStyleSet[i]
				case "color":
					s.BorderColor[i], s.borderColorSet[i] = src.BorderColor[i], src.borderColorSet[i]
				}
			}
		}
	}
}

func (s *Style) applySide(prop, val string) {
	parts := strings.Split(prop, "-")
	if len(parts) < 2 {
		return
	}
	i, ok := sideNames[parts[len(parts)-1]]
	if ok && len(parts) == 2 {
		switch parts[0] {
		case "margin", "padding":
			l, ok := ParseLength(val)
			if !ok && strings.EqualFold(val, "auto") {
				l, ok = Length{}, true
			}
			if !ok {
				return
			}
			if parts[0] == "margin" {
				s.Margin[i] = l
				s.MarginAuto[i] = strings.EqualFold(strings.TrimSpace(val), "auto")
			} else {
				s.Padding[i] = l
			}
		case "border":
			s.setBorderSide(i, val)
		}
		return
	}
	// border-<side>-<width|style|color>
	if len(parts) == 3 && parts[0] == "border" {
		i, ok := sideNames[parts[1]]
		if !ok {
			return
		}
		switch parts[2] {
		case "width":
			if l, ok := parseBorderWidth(val); ok {
				s.BorderWidth[i] = l
			}
		case "style":
			if x, ok := parseBorderStyle(val); ok {
				s.BorderStyle[i] = x
				s.borderStyleSet[i] = true
			}
		case "color":
			if c, ok := ParseColor(val); ok {
				s.BorderColor[i], s.borderColorSet[i] = c, true
			}
		}
	}
}

// finish resolves values that depend on the final font size or color.
// viewport returns the viewport this style resolves against,
// defaulting to DefaultViewport for styles built outside a cascade.
func (s *Style) viewport() Viewport {
	if s.vp == (Viewport{}) {
		return DefaultViewport()
	}
	return s.vp
}

// RemBase returns the font size in points that rem units resolve against:
// the computed font-size of the document root element.
func (s *Style) RemBase() float64 {
	if s.rootFS > 0 {
		return s.rootFS
	}
	return RootFontSize
}

// lhRemBase is the rem base for line-height. The root element itself has
// no rootFS yet, and its own computed font-size is the base.
func (s *Style) lhRemBase() float64 {
	if s.rootFS > 0 {
		return s.rootFS
	}
	return s.FontSize.Value
}

func (s *Style) finish() {
	s.NamedGrid = nil
	if s.gridAreas != nil && (len(s.gridTracks) == 0 || len(s.gridTracks) == len(s.gridAreas.Columns)) {
		grid := *s.gridAreas
		if len(s.gridTracks) > 0 {
			grid.Columns = s.gridTracks
		}
		// Row tracks come only from the grid-template shorthand and
		// grid-template-rows, both collected in gridRowTracks. The
		// areas parser records row sizes too, but the
		// grid-template-areas grammar has none, so the ones it read
		// must not leak in — and a later grid-template-rows: none
		// (gridRowTracks nil) must clear the shorthand's sizes.
		grid.RowTracks = s.gridRowTracks
		s.NamedGrid = &grid
	} else if s.gridAreas == nil && len(s.gridTracks) > 0 {
		grid := &NamedGrid{Columns: s.gridTracks}
		grid.RowTracks = s.gridRowTracks
		s.NamedGrid = grid
	} else if s.gridAreas == nil && len(s.gridRowTracks) > 0 && s.GridColumns.Repeat == "" && !strings.HasPrefix(s.GridAutoFlow, "column") {
		// Rows alone still define the row tracks: the grid gets a
		// single auto column, so the items stack in the templated
		// rows. (With an auto-repeat column template the row tracks
		// stay unused; that path lays its rows out by content. A
		// column-flow grid likewise keeps its own row sizing.)
		s.NamedGrid = &NamedGrid{Columns: []GridTrack{{Auto: true}}, RowTracks: s.gridRowTracks}
	}
	if s.lhLen != nil {
		fs := s.FontSize.Value
		s.LineHeightPt = s.lhLen.ResolveVP(s.viewport(), fs, s.lhRemBase(), fs)
		s.LineHeight = 0
		s.lhLen = nil
	}
	for i := 0; i < 4; i++ {
		if !s.borderColorSet[i] {
			s.BorderColor[i] = s.Color
		}
	}
}

// displayAliases maps vendor-prefixed display values to standard ones.
var displayAliases = map[string]string{
	"-webkit-flex":        "flex",
	"-webkit-inline-flex": "inline-flex",
	"-ms-flexbox":         "flex",
	"-ms-inline-flexbox":  "inline-flex",
}

// knownDisplays lists the display values that layout and dom distinguish,
// plus the CSS-wide keywords and the ruby values (kept as-is; layout
// treats them like inline, as it did before values were validated).
var knownDisplays = map[string]bool{
	"none": true, "block": true, "inline": true, "inline-block": true,
	"flex": true, "inline-flex": true, "grid": true, "inline-grid": true,
	"table": true, "inline-table": true, "table-row": true, "table-cell": true,
	"table-row-group": true, "table-header-group": true, "table-footer-group": true,
	"table-caption": true, "table-column": true, "table-column-group": true,
	"list-item": true, "contents": true, "flow-root": true, "run-in": true,
	"ruby": true, "ruby-base": true, "ruby-text": true,
	"ruby-base-container": true, "ruby-text-container": true,
	"inherit": true, "initial": true, "unset": true, "revert": true,
	"revert-layer": true,
}

// normalizeDisplay resolves vendor aliases and reports whether the value is
// a known display; unknown values make the declaration invalid and dropped.
// Two-keyword values (CSS Display 3: an outer keyword such as block or
// inline plus an inner one such as flow, flow-root, flex, grid or table)
// are mapped to the single keyword the layout comes closest to.
func normalizeDisplay(v string) (string, bool) {
	if a, ok := displayAliases[v]; ok {
		return a, true
	}
	if knownDisplays[v] {
		return v, true
	}
	parts := strings.Fields(v)
	// "flow" is a valid inner keyword but never a standalone value, so
	// it is not in knownDisplays; accept it here explicitly.
	known := func(s string) bool { return knownDisplays[s] || s == "flow" }
	if len(parts) != 2 || !known(parts[0]) || !known(parts[1]) {
		return v, false
	}
	outer, inner := parts[0], parts[1]
	switch inner {
	case "flex":
		if outer == "inline" {
			return "inline-flex", true
		}
		return "flex", true
	case "grid":
		if outer == "inline" {
			return "inline-grid", true
		}
		return "grid", true
	case "flow-root":
		if outer == "inline" {
			return "inline-block", true
		}
		return "block", true
	case "table":
		if outer == "inline" {
			return "inline-table", true
		}
		return "table", true
	case "flow":
		return outer, true
	}
	if outer == "list-item" || inner == "list-item" {
		return "list-item", true
	}
	return v, false
}

// parseAspectRatio parses the CSS aspect-ratio property value:
// auto | <ratio> | auto <ratio> (or <ratio> auto), where <ratio> is a
// positive number or W / H of two positive numbers.
func parseAspectRatio(val string) (ratio float64, auto bool, ok bool) {
	s := strings.ToLower(strings.TrimSpace(val))
	if s == "" {
		return 0, false, false
	}
	if s == "auto" {
		return 0, true, true
	}
	if strings.HasPrefix(s, "auto") && len(s) > 4 && isCSSSpace(s[4]) {
		auto = true
		s = strings.TrimSpace(s[4:])
	} else if strings.HasSuffix(s, "auto") && len(s) > 4 && isCSSSpace(s[len(s)-5]) {
		auto = true
		s = strings.TrimSpace(s[:len(s)-4])
	}
	// Split on "/" at parenthesis depth 0 so calc(a / b) stays intact.
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return 0, false, false
			}
		case '/':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return 0, false, false
	}
	parts = append(parts, strings.TrimSpace(s[start:]))
	parsePos := func(tok string) (float64, bool) {
		if tok == "" {
			return 0, false
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			l, lok := ParseLength(tok)
			if !lok || l.Unit != UnitNone {
				return 0, false
			}
			v = l.Value
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return 0, false
		}
		return v, true
	}
	switch len(parts) {
	case 1:
		w, wok := parsePos(parts[0])
		if !wok {
			return 0, false, false
		}
		return w, auto, true
	case 2:
		w, wok := parsePos(parts[0])
		h, hok := parsePos(parts[1])
		if !wok || !hok {
			return 0, false, false
		}
		return w / h, auto, true
	default:
		return 0, false, false
	}
}

func isCSSSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }
