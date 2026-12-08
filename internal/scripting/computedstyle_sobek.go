//go:build asagao_js

package scripting

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/grafana/sobek"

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
//   - The object is read-only: writes are silently ignored.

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
	return fmtPt(l.ResolveVP(c.vp, c.st.FontSize.Value, css.RootFontSize, 0))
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
			extra += c.st.Padding[i].ResolveVP(c.vp, c.st.FontSize.Value, css.RootFontSize, 0) / 0.75
			if s := c.borderStyle(i); s != "none" && s != "hidden" {
				extra += c.st.BorderWidth[i].ResolveVP(c.vp, c.st.FontSize.Value, css.RootFontSize, 0) / 0.75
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
// viewport, recomputing it after a DOM mutation or a viewport change.
// A failure never reaches the script: the fallback is a computation
// over the inline sheets only (and ultimately over none).
func (s *sobekSession) computedStyles() *css.Computed {
	if s.stylesCache != nil && !s.stylesDirty && s.stylesViewW == s.viewW && s.stylesViewH == s.viewH {
		return s.stylesCache
	}
	var sheets []css.Sheet
	if s.baseDir != "" {
		if r, err := css.ResolveSheets(s.doc, s.baseDir, s.baseDir, false); err == nil {
			sheets = r
		}
	}
	if sheets == nil {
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
	}
	opts := css.ComputeOptions{
		Scripting: s.doc.ScriptingEnabled,
		Media:     css.Media{Type: "screen", Width: s.viewW, Height: s.viewH},
	}
	s.stylesCache = safeComputeStyles(s.doc, sheets, opts)
	s.stylesDirty = false
	s.stylesViewW, s.stylesViewH = s.viewW, s.viewH
	return s.stylesCache
}

func safeComputeStyles(doc *dom.Document, sheets []css.Sheet, opts css.ComputeOptions) (c *css.Computed) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return css.ComputeStylesOpts(doc, sheets, nil, opts)
}

func (s *sobekSession) installGetComputedStyle() {
	vm := s.vm
	_ = vm.GlobalObject().Set("getComputedStyle", func(call sobek.FunctionCall) sobek.Value {
		n := s.b.nodeOf(call.Argument(0))
		if n == nil || n.Tag == "" {
			panic(vm.NewTypeError("getComputedStyle: first argument is not an Element"))
		}
		// call.Argument(1), pseudoElt, is ignored on purpose.
		return s.newComputedStyleObject(n)
	})
}

// newComputedStyleObject builds the read-only declaration for n. Values
// are read lazily so the object reflects later changes, like a live
// browser object.
func (s *sobekSession) newComputedStyleObject(n *dom.Node) sobek.Value {
	vm := s.vm
	value := func(i int) string {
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

	target := vm.NewObject()
	target.Set("getPropertyValue", lookup)
	target.Set("getPropertyPriority", func(string) string { return "" })
	target.Set("setProperty", func(sobek.FunctionCall) sobek.Value { return sobek.Undefined() })
	target.Set("removeProperty", func(sobek.FunctionCall) sobek.Value { return vm.ToValue("") })
	target.Set("item", func(i int) string {
		if i >= 0 && i < len(computedProps) {
			return computedProps[i].name
		}
		return ""
	})
	target.SetSymbol(sobek.SymIterator, func() *sobek.Object {
		return newLiveIterator(vm, func() []sobek.Value {
			out := make([]sobek.Value, len(computedProps))
			for i, p := range computedProps {
				out[i] = vm.ToValue(p.name)
			}
			return out
		})
	})
	if err := target.DefineAccessorProperty("length",
		vm.ToValue(func(sobek.FunctionCall) sobek.Value { return vm.ToValue(len(computedProps)) }),
		nil, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		panic(err)
	}
	target.Set("cssText", "")
	target.Set("parentRule", sobek.Null())

	handler := vm.NewObject()
	members := map[string]bool{
		"getPropertyValue": true, "getPropertyPriority": true,
		"setProperty": true, "removeProperty": true, "item": true,
		"length": true, "cssText": true, "parentRule": true,
	}
	handler.Set("get", func(call sobek.FunctionCall) sobek.Value {
		t := call.Argument(0).ToObject(vm)
		if sym, ok := call.Argument(1).(*sobek.Symbol); ok {
			if v := t.GetSymbol(sym); v != nil {
				return v
			}
			return sobek.Undefined()
		}
		prop := call.Argument(1).String()
		if members[prop] {
			return t.Get(prop)
		}
		if idx, err := strconv.Atoi(prop); err == nil && idx >= 0 && idx < len(computedProps) {
			return vm.ToValue(computedProps[idx].name)
		}
		if i, ok := computedPropIndex[camelToKebab(prop)]; ok {
			return vm.ToValue(value(i))
		}
		if v := t.Get(prop); v != nil {
			return v
		}
		return vm.ToValue("")
	})
	// Writes are ignored without throwing, even in strict mode.
	handler.Set("set", func(sobek.FunctionCall) sobek.Value { return vm.ToValue(true) })
	handler.Set("deleteProperty", func(sobek.FunctionCall) sobek.Value { return vm.ToValue(true) })
	handler.Set("has", func(call sobek.FunctionCall) sobek.Value {
		t := call.Argument(0).ToObject(vm)
		if sym, ok := call.Argument(1).(*sobek.Symbol); ok {
			return vm.ToValue(t.GetSymbol(sym) != nil)
		}
		prop := call.Argument(1).String()
		_, ok := computedPropIndex[camelToKebab(prop)]
		return vm.ToValue(members[prop] || ok || t.Get(prop) != nil)
	})
	handler.Set("ownKeys", func(sobek.FunctionCall) sobek.Value {
		keys := make([]any, len(computedProps))
		for i, p := range computedProps {
			keys[i] = kebabToCamel(p.name)
		}
		return vm.ToValue(keys)
	})
	handler.Set("getOwnPropertyDescriptor", func(call sobek.FunctionCall) sobek.Value {
		if _, ok := call.Argument(1).(*sobek.Symbol); ok {
			return sobek.Undefined()
		}
		prop := call.Argument(1).String()
		if i, ok := computedPropIndex[camelToKebab(prop)]; ok {
			d := vm.NewObject()
			d.Set("value", value(i))
			d.Set("writable", false)
			d.Set("enumerable", true)
			d.Set("configurable", true)
			return d
		}
		return sobek.Undefined()
	})

	ctor, ok := sobek.AssertConstructor(vm.Get("Proxy"))
	if !ok {
		return target
	}
	proxy, err := ctor(nil, target, handler)
	if err != nil {
		return target
	}
	return proxy
}
