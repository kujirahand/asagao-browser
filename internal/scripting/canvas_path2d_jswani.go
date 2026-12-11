//go:build asagao_js

package scripting

import (
	"math"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"
)

// This file is Path2D (Issue #224, stage 2): the path object, its SVG path
// string parser, and the path-building methods the context and Path2D
// share.
//
// A Path2D keeps a list of operations on a pathBuilder instead of points,
// because its coordinates are user space and only the transform that is
// current when it is drawn turns them into device pixels.

type path2d struct {
	ops []func(b *pathBuilder)
}

// replay builds the path under the transform tf.
func (p *path2d) replay(tf matrix) []subpath {
	b := &pathBuilder{tf: tf}
	for _, op := range p.ops {
		op(b)
	}
	return b.subs
}

// handleProp is the hidden property that ties a JavaScript object to the Go
// value behind it (a Path2D, gradient, pattern or OffscreenCanvas bitmap).
const handleProp = "__asagao_handle"

type goHandle struct{ v any }

func (s *jswaniSession) setHandle(o *jswani.Object, v any) {
	_ = o.DefineDataProperty(handleProp, s.vm.ToValue(&goHandle{v}), jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
}

// handleOf returns the Go value behind a JavaScript object made by setHandle,
// or nil for any other value.
func (s *jswaniSession) handleOf(v jswani.Value) any {
	o, ok := v.(*jswani.Object)
	if !ok {
		return nil
	}
	hv := o.Get(handleProp)
	if hv == nil {
		return nil
	}
	if h, ok := hv.Export().(*goHandle); ok {
		return h.v
	}
	return nil
}

// constructible defines a global constructor that calls init with the new
// object, the number of arguments and the first two of them. Called without
// new it throws a TypeError.
func (s *jswaniSession) constructible(name string, init func(this *jswani.Object, argc int, a, b jswani.Value)) *jswani.Object {
	vm := s.vm
	v, err := vm.RunString("(function(init) { return function " + name + "(a, b) { 'use strict'; init(this, arguments.length, a, b); }; })")
	if err != nil {
		panic(err)
	}
	factory, _ := jswani.AssertFunction(v)
	initFn := vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		this, _ := call.Argument(0).(*jswani.Object)
		if this == nil {
			panic(vm.NewTypeError("Failed to construct '" + name + "': Please use the 'new' operator."))
		}
		init(this, int(call.Argument(1).ToInteger()), call.Argument(2), call.Argument(3))
		return jswani.Undefined()
	})
	v, err = factory(jswani.Undefined(), initFn)
	if err != nil {
		panic(err)
	}
	ctor := v.(*jswani.Object)
	_ = vm.Set(name, ctor)
	return ctor
}

// illegalConstructor defines a global interface that scripts cannot
// construct, and returns its prototype.
func (s *jswaniSession) illegalConstructor(name string) *jswani.Object {
	v, err := s.vm.RunString("(function " + name + "() { throw new TypeError('Illegal constructor'); })")
	if err != nil {
		panic(err)
	}
	ctor := v.(*jswani.Object)
	proto := ctor.Get("prototype").(*jswani.Object)
	_ = proto.Set("constructor", ctor)
	_ = s.vm.Set(name, ctor)
	return proto
}

// installPath2D defines the Path2D global.
func (s *jswaniSession) installPath2D() {
	vm := s.vm
	ctor := s.constructible("Path2D", func(this *jswani.Object, argc int, a, _ jswani.Value) {
		p := &path2d{}
		if argc > 0 && !jswani.IsUndefined(a) {
			if other, ok := s.handleOf(a).(*path2d); ok {
				p.ops = append(p.ops, other.ops...)
			} else {
				p = parseSVGPath(a.String())
			}
		}
		s.setHandle(this, p)
	})
	proto := ctor.Get("prototype").(*jswani.Object)
	pathOf := func(call jswani.FunctionCall) *path2d {
		p, _ := s.handleOf(call.This).(*path2d)
		if p == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		return p
	}
	for _, name := range pathMethods {
		_ = proto.Set(name, func(call jswani.FunctionCall) jswani.Value {
			p := pathOf(call)
			if op, ok := s.pathOp("Path2D", name, call); ok {
				p.ops = append(p.ops, op)
			}
			return jswani.Undefined()
		})
	}
	_ = proto.Set("addPath", func(call jswani.FunctionCall) jswani.Value {
		p := pathOf(call)
		other, ok := s.handleOf(call.Argument(0)).(*path2d)
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'addPath' on 'Path2D': parameter 1 is not of type 'Path2D'."))
		}
		m := identityMatrix
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) {
			var ok bool
			if m, ok = s.matrixFrom(call.Argument(1)); !ok {
				return jswani.Undefined() // a non-finite component
			}
		}
		sub := make([]func(*pathBuilder), len(other.ops))
		copy(sub, other.ops)
		p.ops = append(p.ops, func(b *pathBuilder) {
			saved := b.tf
			b.tf = saved.mul(m)
			for _, op := range sub {
				op(b)
			}
			b.tf = saved
		})
		return jswani.Undefined()
	})
}

// pathArg returns the Path2D behind v, or nil when v is not one.
func (s *jswaniSession) pathArg(v jswani.Value) *path2d {
	p, _ := s.handleOf(v).(*path2d)
	return p
}

// matrixFrom reads a DOMMatrix2DInit-like object (a to f, or m11 to m42);
// a missing component keeps the identity's value. ok is false when a
// component is not finite.
func (s *jswaniSession) matrixFrom(v jswani.Value) (m matrix, ok bool) {
	o, isObj := v.(*jswani.Object)
	if !isObj {
		panic(s.vm.NewTypeError("The provided value is not of type 'DOMMatrix2DInit'."))
	}
	m = identityMatrix
	ok = true
	read := func(dst *float64, names ...string) {
		for _, n := range names {
			if pv := o.Get(n); pv != nil && !jswani.IsUndefined(pv) {
				f := pv.ToFloat()
				if math.IsNaN(f) || math.IsInf(f, 0) {
					ok = false
				}
				*dst = f
				return
			}
		}
	}
	read(&m.a, "a", "m11")
	read(&m.b, "b", "m12")
	read(&m.c, "c", "m21")
	read(&m.d, "d", "m22")
	read(&m.e, "e", "m41")
	read(&m.f, "f", "m42")
	return m, ok
}

// pathMethods are the path-building methods the context and Path2D share.
var pathMethods = []string{
	"closePath", "moveTo", "lineTo", "quadraticCurveTo", "bezierCurveTo",
	"arc", "arcTo", "ellipse", "rect", "roundRect",
}

var pathMethodArgs = map[string]int{
	"moveTo": 2, "lineTo": 2, "quadraticCurveTo": 4, "bezierCurveTo": 6,
	"arc": 5, "arcTo": 5, "ellipse": 7, "rect": 4, "roundRect": 4,
}

// pathOp reads the arguments of the path-building method name and returns
// the operation to run on a path builder. ok is false when the call must do
// nothing (a non-finite argument). Missing or invalid arguments throw, as
// in browsers.
func (s *jswaniSession) pathOp(iface, name string, call jswani.FunctionCall) (op func(b *pathBuilder), ok bool) {
	if name == "closePath" {
		return func(b *pathBuilder) { b.closePath() }, true
	}
	a, ok := s.numsOn(call, iface, name, pathMethodArgs[name])
	if !ok {
		return nil, false
	}
	fail := func(kind, msg string) {
		panic(s.namedError(kind, "Failed to execute '"+name+"' on '"+iface+"': "+msg))
	}
	switch name {
	case "moveTo":
		return func(b *pathBuilder) { b.moveTo(a[0], a[1]) }, true
	case "lineTo":
		return func(b *pathBuilder) { b.lineTo(a[0], a[1]) }, true
	case "quadraticCurveTo":
		return func(b *pathBuilder) { b.quadraticCurveTo(a[0], a[1], a[2], a[3]) }, true
	case "bezierCurveTo":
		return func(b *pathBuilder) { b.bezierCurveTo(a[0], a[1], a[2], a[3], a[4], a[5]) }, true
	case "rect":
		return func(b *pathBuilder) { b.rect(a[0], a[1], a[2], a[3]) }, true
	case "arc":
		if a[2] < 0 {
			fail("IndexSizeError", "The radius provided ("+strconv.FormatFloat(a[2], 'f', -1, 64)+") is negative.")
		}
		ccw := call.Argument(5).ToBoolean()
		return func(b *pathBuilder) { b.ellipse(a[0], a[1], a[2], a[2], 0, a[3], a[4], ccw) }, true
	case "ellipse":
		if a[2] < 0 || a[3] < 0 {
			fail("IndexSizeError", "The radius provided is negative.")
		}
		ccw := call.Argument(7).ToBoolean()
		return func(b *pathBuilder) { b.ellipse(a[0], a[1], a[2], a[3], a[4], a[5], a[6], ccw) }, true
	case "arcTo":
		if a[4] < 0 {
			fail("IndexSizeError", "The radius provided ("+strconv.FormatFloat(a[4], 'f', -1, 64)+") is negative.")
		}
		return func(b *pathBuilder) { b.arcTo(a[0], a[1], a[2], a[3], a[4]) }, true
	case "roundRect":
		r, ok := s.roundRectRadii(call.Argument(4), fail)
		if !ok {
			return nil, false
		}
		return func(b *pathBuilder) { b.roundRect(a[0], a[1], a[2], a[3], r) }, true
	}
	return nil, false
}

// roundRectRadii reads the radii argument of roundRect: a number, a
// {x, y} point or a list of one to four of them (none means 0). The result
// is in the order upper-left, upper-right, lower-right, lower-left. ok is
// false when a value is not finite; a negative value or a bad count throws
// a RangeError.
func (s *jswaniSession) roundRectRadii(v jswani.Value, fail func(kind, msg string)) (r [4]pt, ok bool) {
	var list []jswani.Value
	switch o, isObj := v.(*jswani.Object); {
	case jswani.IsUndefined(v):
		list = []jswani.Value{s.vm.ToValue(0)}
	case isObj && o.ClassName() == "Array":
		n := int(o.Get("length").ToInteger())
		if n < 1 || n > 4 {
			fail("RangeError", strconv.Itoa(n)+" radii provided. Between one and four radii are necessary.")
		}
		for i := 0; i < n; i++ {
			list = append(list, o.Get(strconv.Itoa(i)))
		}
	default:
		list = []jswani.Value{v}
	}
	radii := make([]pt, len(list))
	for i, e := range list {
		var x, y float64
		if o, isObj := e.(*jswani.Object); isObj {
			if pv := o.Get("x"); pv != nil && !jswani.IsUndefined(pv) {
				x = pv.ToFloat()
			}
			if pv := o.Get("y"); pv != nil && !jswani.IsUndefined(pv) {
				y = pv.ToFloat()
			}
		} else {
			x = e.ToFloat()
			y = x
		}
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
			return r, false
		}
		if x < 0 || y < 0 {
			fail("RangeError", "Radii must be non-negative.")
		}
		radii[i] = pt{x, y}
	}
	switch len(radii) {
	case 1:
		r = [4]pt{radii[0], radii[0], radii[0], radii[0]}
	case 2:
		r = [4]pt{radii[0], radii[1], radii[0], radii[1]}
	case 3:
		r = [4]pt{radii[0], radii[1], radii[2], radii[1]}
	default:
		r = [4]pt{radii[0], radii[1], radii[2], radii[3]}
	}
	return r, true
}

// --- SVG path strings ---

// parseSVGPath reads SVG path data (M L H V C S Q T A Z, absolute and
// relative). As in browsers a syntax error does not throw: the commands
// before it are kept and the rest is dropped.
func parseSVGPath(d string) *path2d {
	p := &path2d{}
	add := func(op func(b *pathBuilder)) { p.ops = append(p.ops, op) }
	n := len(d)
	i := 0
	isSpace := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	skipSpace := func() {
		for i < n && isSpace(d[i]) {
			i++
		}
	}
	skipSep := func() {
		skipSpace()
		if i < n && d[i] == ',' {
			i++
			skipSpace()
		}
	}
	number := func() (float64, bool) {
		skipSep()
		start, j := i, i
		if j < n && (d[j] == '+' || d[j] == '-') {
			j++
		}
		digits := 0
		for j < n && isDigit(d[j]) {
			j++
			digits++
		}
		if j < n && d[j] == '.' {
			j++
			for j < n && isDigit(d[j]) {
				j++
				digits++
			}
		}
		if digits == 0 {
			return 0, false
		}
		if j < n && (d[j] == 'e' || d[j] == 'E') {
			k := j + 1
			if k < n && (d[k] == '+' || d[k] == '-') {
				k++
			}
			if k < n && isDigit(d[k]) {
				for k < n && isDigit(d[k]) {
					k++
				}
				j = k
			}
		}
		v, err := strconv.ParseFloat(d[start:j], 64)
		if err != nil {
			return 0, false
		}
		i = j
		return v, true
	}
	flag := func() (float64, bool) {
		skipSep()
		if i < n && (d[i] == '0' || d[i] == '1') {
			v := float64(d[i] - '0')
			i++
			return v, true
		}
		return 0, false
	}

	var cx, cy, sx, sy float64 // current point and start of the subpath
	var lcx, lcy float64       // last control point
	var cmd, prev byte         // current command letter; last executed, upper case
	for {
		skipSpace()
		if i >= n {
			break
		}
		if c := d[i]; (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			if !strings.ContainsRune("MmLlHhVvCcSsQqTtAaZz", rune(c)) || (prev == 0 && c != 'M' && c != 'm') {
				break
			}
			cmd = c
			i++
		} else if cmd == 0 || cmd == 'Z' || cmd == 'z' {
			break
		}
		rel := cmd >= 'a'
		up := cmd &^ 0x20
		count := map[byte]int{'M': 2, 'L': 2, 'T': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'A': 7, 'Z': 0}[up]
		var a [7]float64
		ok := true
		for k := 0; k < count && ok; k++ {
			if up == 'A' && (k == 3 || k == 4) {
				a[k], ok = flag()
			} else {
				a[k], ok = number()
			}
		}
		if !ok {
			break
		}
		var ox, oy float64
		if rel {
			ox, oy = cx, cy
		}
		switch up {
		case 'M':
			x, y := a[0]+ox, a[1]+oy
			add(func(b *pathBuilder) { b.moveTo(x, y) })
			cx, cy, sx, sy = x, y, x, y
			// Further coordinate pairs after a moveto are linetos.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			x, y := a[0]+ox, a[1]+oy
			add(func(b *pathBuilder) { b.lineTo(x, y) })
			cx, cy = x, y
		case 'H':
			x := a[0] + ox
			y := cy
			add(func(b *pathBuilder) { b.lineTo(x, y) })
			cx = x
		case 'V':
			x := cx
			y := a[0] + oy
			add(func(b *pathBuilder) { b.lineTo(x, y) })
			cy = y
		case 'C':
			x1, y1, x2, y2, x, y := a[0]+ox, a[1]+oy, a[2]+ox, a[3]+oy, a[4]+ox, a[5]+oy
			add(func(b *pathBuilder) { b.bezierCurveTo(x1, y1, x2, y2, x, y) })
			lcx, lcy, cx, cy = x2, y2, x, y
		case 'S':
			x1, y1 := cx, cy
			if prev == 'C' || prev == 'S' {
				x1, y1 = 2*cx-lcx, 2*cy-lcy
			}
			x2, y2, x, y := a[0]+ox, a[1]+oy, a[2]+ox, a[3]+oy
			add(func(b *pathBuilder) { b.bezierCurveTo(x1, y1, x2, y2, x, y) })
			lcx, lcy, cx, cy = x2, y2, x, y
		case 'Q':
			qx, qy, x, y := a[0]+ox, a[1]+oy, a[2]+ox, a[3]+oy
			add(func(b *pathBuilder) { b.quadraticCurveTo(qx, qy, x, y) })
			lcx, lcy, cx, cy = qx, qy, x, y
		case 'T':
			qx, qy := cx, cy
			if prev == 'Q' || prev == 'T' {
				qx, qy = 2*cx-lcx, 2*cy-lcy
			}
			x, y := a[0]+ox, a[1]+oy
			add(func(b *pathBuilder) { b.quadraticCurveTo(qx, qy, x, y) })
			lcx, lcy, cx, cy = qx, qy, x, y
		case 'A':
			x0, y0 := cx, cy
			rx, ry, rot, large, sweep := math.Abs(a[0]), math.Abs(a[1]), a[2], a[3] != 0, a[4] != 0
			x, y := a[5]+ox, a[6]+oy
			add(func(b *pathBuilder) { svgArc(b, x0, y0, x, y, rx, ry, rot, large, sweep) })
			cx, cy = x, y
		case 'Z':
			add(func(b *pathBuilder) { b.closePath() })
			cx, cy = sx, sy
		}
		prev = up
	}
	return p
}

// svgArc adds the SVG elliptical arc from (x0, y0) to (x, y) (the endpoint
// parameterization of the SVG specification, appendix F.6) as a canvas
// ellipse arc.
func svgArc(b *pathBuilder, x0, y0, x, y, rx, ry, rotDeg float64, large, sweep bool) {
	if x0 == x && y0 == y {
		return
	}
	if rx == 0 || ry == 0 {
		b.lineTo(x, y)
		return
	}
	phi := rotDeg * math.Pi / 180
	sinP, cosP := math.Sincos(phi)
	dx, dy := (x0-x)/2, (y0-y)/2
	x1p := cosP*dx + sinP*dy
	y1p := -sinP*dx + cosP*dy
	if lam := x1p*x1p/(rx*rx) + y1p*y1p/(ry*ry); lam > 1 {
		k := math.Sqrt(lam)
		rx, ry = rx*k, ry*k
	}
	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	coef := 0.0
	if den != 0 {
		coef = math.Sqrt(math.Max(0, num/den))
	}
	if large == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx
	cx := cosP*cxp - sinP*cyp + (x0+x)/2
	cy := sinP*cxp + cosP*cyp + (y0+y)/2
	angle := func(ux, uy, vx, vy float64) float64 { return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy) }
	ux, uy := (x1p-cxp)/rx, (y1p-cyp)/ry
	th1 := angle(1, 0, ux, uy)
	dth := angle(ux, uy, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dth > 0 {
		dth -= 2 * math.Pi
	} else if sweep && dth < 0 {
		dth += 2 * math.Pi
	}
	b.ellipse(cx, cy, rx, ry, phi, th1, th1+dth, dth < 0)
	b.lineTo(x, y)
}
