//go:build asagao_js

package scripting

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// window.getComputedStyle (Issue #525). The result is a read-only
// CSSStyleDeclaration over the engine's own cascade (css.Computed), so
// scripts that probe the style of an element no longer crash.
//
// Deliberate simplifications:
//   - pseudoElt is accepted and ignored: the style of the element
//     itself is returned, never that of ::before / ::after.
//   - width / height use the laid-out size when the host supplied a
//     geometry callback and the box has one; otherwise they fall back
//     to the specified value ("auto" when unspecified, "50%" kept as a
//     percentage).
//   - Lengths that contain a percentage but cannot be turned into a
//     plain percentage (calc() and friends) resolve with percentBase 0.
//   - Only the properties in computedProps are reported; any other
//     name reads as "".
//   - The object is read-only: writes never take effect and never
//     throw. setProperty() and removeProperty() do nothing, and the
//     property accessors carry a no-op setter so that even a strict
//     mode assignment is ignored silently.
//   - The result is a plain object whose properties are all own
//     accessors (no Proxy, so Object.keys / preventExtensions / freeze
//     behave). Like a browser, an unknown camelCase name read directly
//     is undefined; getPropertyValue() of an unknown name is "".
//   - A node that is not connected to the document (not yet inserted,
//     or removed) reads as the default style.

// computedCtx is what a property serializer sees.
type computedCtx struct {
	st  *css.Style
	vp  css.Viewport
	n   *dom.Node
	geo func(*dom.Node) Geometry
}

type computedProp struct {
	name string
	get  func(c *computedCtx) string
}

func fmtNum(v float64) string {
	v = math.Round(v*10000) / 10000
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func fmtPx(px float64) string { return fmtNum(px) + "px" }

func fmtPt(pt float64) string { return fmtPx(pt / 0.75) }

func (c *computedCtx) length(l css.Length) string {
	if l.Unit == css.UnitPercent {
		return fmtNum(l.Value) + "%"
	}
	return fmtPt(l.ResolveVP(c.vp, c.st.FontSize.Value, c.st.RemBase(), 0))
}

func (c *computedCtx) optLength(l *css.Length, none string) string {
	if l == nil {
		return none
	}
	return c.length(*l)
}

func fmtColor(col css.Color) string {
	ch := func(v float64) string { return strconv.Itoa(int(math.Round(math.Max(0, math.Min(1, v)) * 255))) }
	a := col.Alpha()
	if a < 1 {
		return fmt.Sprintf("rgba(%s, %s, %s, %s)", ch(col.R), ch(col.G), ch(col.B), fmtNum(a))
	}
	return fmt.Sprintf("rgb(%s, %s, %s)", ch(col.R), ch(col.G), ch(col.B))
}

// shorthand4 serializes four sides with the CSS omission rules.
func shorthand4(v [4]string) string {
	t, r, b, l := v[0], v[1], v[2], v[3]
	switch {
	case t == r && r == b && b == l:
		return t
	case t == b && r == l:
		return t + " " + r
	case r == l:
		return t + " " + r + " " + b
	}
	return t + " " + r + " " + b + " " + l
}

var sideNames = [4]string{"top", "right", "bottom", "left"}

func (c *computedCtx) margin(i int) string {
	if c.st.MarginAuto[i] {
		return "auto"
	}
	return c.length(c.st.Margin[i])
}

func (c *computedCtx) borderStyle(i int) string {
	if s := c.st.BorderStyle[i]; s != "" {
		return s
	}
	return "none"
}

func (c *computedCtx) borderWidth(i int) string {
	if s := c.borderStyle(i); s == "none" || s == "hidden" {
		return "0px"
	}
	return c.length(c.st.BorderWidth[i])
}

// boxSize returns the laid-out width or height in px when known.
func (c *computedCtx) boxSize(height bool) (float64, bool) {
	if c.geo == nil || c.n == nil {
		return 0, false
	}
	switch c.st.Display {
	case "none", "inline", "contents":
		return 0, false
	}
	g := c.geo(c.n)
	v := g.Width
	if height {
		v = g.Height
	}
	if !(v > 0) {
		return 0, false
	}
	if !c.st.BorderBox {
		// getBoundingClientRect is the border box; computed width is
		// the content box.
		var extra float64
		a, b := css.Left, css.Right
		if height {
			a, b = css.Top, css.Bottom
		}
		for _, i := range []int{a, b} {
			extra += c.st.Padding[i].ResolveVP(c.vp, c.st.FontSize.Value, c.st.RemBase(), 0) / 0.75
			if s := c.borderStyle(i); s != "none" && s != "hidden" {
				extra += c.st.BorderWidth[i].ResolveVP(c.vp, c.st.FontSize.Value, c.st.RemBase(), 0) / 0.75
			}
		}
		v = math.Max(0, v-extra)
	}
	return v, true
}

func (c *computedCtx) size(height bool) string {
	if v, ok := c.boxSize(height); ok {
		return fmtPx(v)
	}
	if height {
		return c.optLength(c.st.Height, "auto")
	}
	return c.optLength(c.st.Width, "auto")
}

func (c *computedCtx) lineHeight() string {
	st := c.st
	switch {
	case st.LineHeightPt > 0:
		return fmtPt(st.LineHeightPt)
	case st.LineHeight > 0:
		return fmtPt(st.LineHeight * st.FontSize.Value)
	}
	return "normal"
}

func (c *computedCtx) verticalAlign() string {
	st := c.st
	if st.VerticalAlignLen != nil {
		return c.length(*st.VerticalAlignLen)
	}
	if st.VerticalAlign == "" {
		return "baseline"
	}
	return st.VerticalAlign
}

func (c *computedCtx) flexBasis() string {
	if c.st.FlexBasisContent {
		return "content"
	}
	return c.optLength(c.st.FlexBasis, "auto")
}

func (c *computedCtx) overflow() string {
	x, y := c.st.OverflowX, c.st.OverflowY
	if x == y {
		return x
	}
	return x + " " + y
}

func (c *computedCtx) zIndex() string {
	if c.st.ZIndexAuto {
		return "auto"
	}
	return strconv.Itoa(c.st.ZIndex)
}

func (c *computedCtx) backgroundImage() string {
	if c.st.BackgroundImage == "" {
		return "none"
	}
	return `url("` + c.st.BackgroundImage + `")`
}

func (c *computedCtx) boxSizing() string {
	if c.st.BorderBox {
		return "border-box"
	}
	return "content-box"
}

func (c *computedCtx) backgroundColor() string {
	if c.st.BackgroundColor == nil {
		return "rgba(0, 0, 0, 0)"
	}
	return fmtColor(*c.st.BackgroundColor)
}

func (c *computedCtx) gap() string {
	r, col := c.length(c.st.RowGap), c.length(c.st.ColumnGap)
	if r == col {
		return r
	}
	return r + " " + col
}

// computedProps is the ordered property list: item(i) and length
// follow it.
var computedProps = buildComputedProps()

func buildComputedProps() []computedProp {
	p := []computedProp{
		{"display", func(c *computedCtx) string { return c.st.Display }},
		{"position", func(c *computedCtx) string { return c.st.Position }},
		{"visibility", func(c *computedCtx) string { return c.st.Visibility }},
		{"float", func(c *computedCtx) string { return c.st.Float }},
		{"clear", func(c *computedCtx) string { return c.st.Clear }},
		{"overflow-x", func(c *computedCtx) string { return c.st.OverflowX }},
		{"overflow-y", func(c *computedCtx) string { return c.st.OverflowY }},
		{"overflow", (*computedCtx).overflow},
		{"z-index", (*computedCtx).zIndex},
	}
	for i, side := range sideNames {
		i := i
		p = append(p, computedProp{side, func(c *computedCtx) string { return c.optLength(c.st.Inset[i], "auto") }})
	}
	p = append(p,
		computedProp{"width", func(c *computedCtx) string { return c.size(false) }},
		computedProp{"height", func(c *computedCtx) string { return c.size(true) }},
		computedProp{"min-width", func(c *computedCtx) string { return c.optLength(c.st.MinWidth, "auto") }},
		computedProp{"max-width", func(c *computedCtx) string { return c.optLength(c.st.MaxWidth, "none") }},
	)
	sides := func(prefix string, f func(c *computedCtx, i int) string) {
		for i, side := range sideNames {
			i := i
			p = append(p, computedProp{prefix + "-" + side, func(c *computedCtx) string { return f(c, i) }})
		}
		p = append(p, computedProp{prefix, func(c *computedCtx) string {
			var v [4]string
			for i := range v {
				v[i] = f(c, i)
			}
			return shorthand4(v)
		}})
	}
	sides("margin", (*computedCtx).margin)
	sides("padding", func(c *computedCtx, i int) string { return c.length(c.st.Padding[i]) })
	for i, side := range sideNames {
		i := i
		p = append(p,
			computedProp{"border-" + side + "-width", func(c *computedCtx) string { return c.borderWidth(i) }},
			computedProp{"border-" + side + "-style", func(c *computedCtx) string { return c.borderStyle(i) }},
			computedProp{"border-" + side + "-color", func(c *computedCtx) string { return fmtColor(c.st.BorderColor[i]) }},
		)
	}
	shortBorder := func(name string, f func(c *computedCtx, i int) string) {
		p = append(p, computedProp{name, func(c *computedCtx) string {
			var v [4]string
			for i := range v {
				v[i] = f(c, i)
			}
			return shorthand4(v)
		}})
	}
	shortBorder("border-width", (*computedCtx).borderWidth)
	shortBorder("border-style", (*computedCtx).borderStyle)
	shortBorder("border-color", func(c *computedCtx, i int) string { return fmtColor(c.st.BorderColor[i]) })
	p = append(p,
		computedProp{"color", func(c *computedCtx) string { return fmtColor(c.st.Color) }},
		computedProp{"background-color", (*computedCtx).backgroundColor},
		computedProp{"background-image", (*computedCtx).backgroundImage},
		computedProp{"font-size", func(c *computedCtx) string { return fmtPt(c.st.FontSize.Value) }},
		computedProp{"font-weight", func(c *computedCtx) string { return strconv.Itoa(c.st.FontWeight) }},
		computedProp{"font-style", func(c *computedCtx) string { return c.st.FontStyle }},
		computedProp{"font-family", func(c *computedCtx) string { return strings.Join(c.st.FontFamily, ", ") }},
		computedProp{"line-height", (*computedCtx).lineHeight},
		computedProp{"text-align", func(c *computedCtx) string { return c.st.TextAlign }},
		computedProp{"text-decoration", func(c *computedCtx) string { return c.st.TextDecoration }},
		computedProp{"text-decoration-line", func(c *computedCtx) string { return c.st.TextDecoration }},
		computedProp{"vertical-align", (*computedCtx).verticalAlign},
		computedProp{"box-sizing", (*computedCtx).boxSizing},
		computedProp{"flex-direction", func(c *computedCtx) string { return c.st.FlexDirection }},
		computedProp{"flex-wrap", func(c *computedCtx) string { return c.st.FlexWrap }},
		computedProp{"justify-content", func(c *computedCtx) string { return c.st.JustifyContent }},
		computedProp{"align-items", func(c *computedCtx) string { return c.st.AlignItems }},
		computedProp{"align-self", func(c *computedCtx) string { return c.st.AlignSelf }},
		computedProp{"flex-grow", func(c *computedCtx) string { return fmtNum(c.st.FlexGrow) }},
		computedProp{"flex-shrink", func(c *computedCtx) string { return fmtNum(c.st.FlexShrink) }},
		computedProp{"flex-basis", (*computedCtx).flexBasis},
		computedProp{"row-gap", func(c *computedCtx) string { return c.length(c.st.RowGap) }},
		computedProp{"column-gap", func(c *computedCtx) string { return c.length(c.st.ColumnGap) }},
		computedProp{"gap", (*computedCtx).gap},
		computedProp{"list-style-type", func(c *computedCtx) string { return c.st.ListStyleType }},
		computedProp{"list-style-position", func(c *computedCtx) string { return c.st.ListStylePosition }},
		computedProp{"object-fit", func(c *computedCtx) string { return c.st.ObjectFit }},
		computedProp{"user-select", func(c *computedCtx) string {
			if c.st.UserSelect == "" {
				return "auto"
			}
			return c.st.UserSelect
		}},
	)
	return p
}

var computedPropIndex = func() map[string]int {
	m := make(map[string]int, len(computedProps))
	for i, p := range computedProps {
		m[p.name] = i
	}
	return m
}()

// computedStyles returns the cascade for the current document and
// viewport, recomputing it after a DOM mutation, a form-state change or
// a viewport change. A failure never reaches the script: candidates are
// tried in order (resolved sheets, inline sheets only, no sheets) and
// the first that computes wins. If all fail the result is nil, and
// css.Computed.Style on a nil receiver still yields the default style.
func (s *jswaniSession) computedStyles() *css.Computed {
	if s.stylesCache != nil && !s.stylesDirty && s.stylesViewW == s.viewW && s.stylesViewH == s.viewH {
		return s.stylesCache
	}
	opts := css.ComputeOptions{
		Scripting: s.doc.ScriptingEnabled,
		Media:     css.Media{Type: "screen", Width: s.viewW, Height: s.viewH},
	}
	var c *css.Computed
	if s.baseDir != "" {
		c = safeComputeStyles(s.doc, func() ([]css.Sheet, error) {
			return css.ResolveSheets(s.doc, s.baseDir, s.baseDir, false)
		}, opts)
	}
	if c == nil {
		c = safeComputeStyles(s.doc, func() ([]css.Sheet, error) {
			var sheets []css.Sheet
			for _, ref := range s.doc.Sheets {
				if ref.Href != "" || ref.Text == "" {
					continue
				}
				sh := css.Sheet{Text: ref.Text}
				if ref.Media != "" {
					sh.Media = []string{ref.Media}
				}
				sheets = append(sheets, sh)
			}
			return sheets, nil
		}, opts)
	}
	if c == nil {
		c = safeComputeStyles(s.doc, func() ([]css.Sheet, error) { return nil, nil }, opts)
	}
	s.stylesCache = c
	s.stylesDirty = false
	s.stylesViewW, s.stylesViewH = s.viewW, s.viewH
	return s.stylesCache
}

// safeComputeStyles resolves the sheets and runs the cascade, turning an
// error or a panic into nil.
func safeComputeStyles(doc *dom.Document, sheets func() ([]css.Sheet, error), opts css.ComputeOptions) (c *css.Computed) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	sh, err := sheets()
	if err != nil {
		return nil
	}
	return css.ComputeStylesOpts(doc, sh, nil, opts)
}

func (s *jswaniSession) installGetComputedStyle() {
	vm := s.vm
	_ = vm.GlobalObject().Set("getComputedStyle", func(call jswani.FunctionCall) jswani.Value {
		n := s.b.nodeOf(call.Argument(0))
		if n == nil || n.Tag == "" {
			panic(vm.NewTypeError("getComputedStyle: first argument is not an Element"))
		}
		// call.Argument(1), pseudoElt, is ignored on purpose.
		return s.newComputedStyleObject(n)
	})
}

// newComputedStyleObject returns the read-only declaration for n, one
// object per node. Values are read lazily through accessors so the
// object reflects later changes, like a live browser object.
func (s *jswaniSession) newComputedStyleObject(n *dom.Node) jswani.Value {
	if v, ok := s.computedObjCache[n]; ok {
		return v
	}
	vm := s.vm
	value := func(i int) string {
		// Reading a computed value is a style flush: a pending style
		// change starts its transitions now (Issue #896).
		s.flushAnimStyle(n)
		c := &computedCtx{n: n, geo: s.b.geometry, vp: css.ViewportFromMedia(css.Media{Type: "screen", Width: s.viewW, Height: s.viewH})}
		c.st = s.computedStyles().Style(n)
		return computedProps[i].get(c)
	}
	lookup := func(name string) string {
		if i, ok := computedPropIndex[camelToKebab(strings.TrimSpace(name))]; ok {
			return value(i)
		}
		return ""
	}

	o := vm.NewObject()
	// The declaration is read-only, but assignments must not throw
	// even in strict mode (modules), so every accessor carries a
	// no-op setter.
	noopSetter := vm.ToValue(func(jswani.FunctionCall) jswani.Value { return jswani.Undefined() })
	for i, p := range computedProps {
		i := i
		getter := vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(value(i)) })
		camel := kebabToCamel(p.name)
		if err := o.DefineAccessorProperty(camel, getter, noopSetter, jswani.FLAG_TRUE, jswani.FLAG_TRUE); err != nil {
			panic(err)
		}
		if camel != p.name {
			if err := o.DefineAccessorProperty(p.name, getter, noopSetter, jswani.FLAG_FALSE, jswani.FLAG_TRUE); err != nil {
				panic(err)
			}
		}
		o.Set(strconv.Itoa(i), p.name)
	}
	o.Set("getPropertyValue", lookup)
	o.Set("getPropertyPriority", func(string) string { return "" })
	o.Set("setProperty", func(jswani.FunctionCall) jswani.Value { return jswani.Undefined() })
	o.Set("removeProperty", func(jswani.FunctionCall) jswani.Value { return vm.ToValue("") })
	o.Set("item", func(i int) string {
		if i >= 0 && i < len(computedProps) {
			return computedProps[i].name
		}
		return ""
	})
	o.SetSymbol(jswani.SymIterator, func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			out := make([]jswani.Value, len(computedProps))
			for i, p := range computedProps {
				out[i] = vm.ToValue(p.name)
			}
			return out
		})
	})
	if err := o.DefineAccessorProperty("length",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(len(computedProps)) }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE); err != nil {
		panic(err)
	}
	if err := o.DefineAccessorProperty("cssText",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue("") }),
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return jswani.Undefined() }),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE); err != nil {
		panic(err)
	}
	o.Set("parentRule", jswani.Null())

	if s.computedObjCache == nil {
		s.computedObjCache = map[*dom.Node]jswani.Value{}
	}
	s.computedObjCache[n] = o.Val()
	return o.Val()
}
