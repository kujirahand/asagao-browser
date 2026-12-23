//go:build asagao_js

package scripting

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
)

// This file binds the Canvas 2D bitmap engine (canvas2d_jswani.go) to
// JavaScript: HTMLCanvasElement's width, height, getContext and toDataURL,
// CanvasRenderingContext2D, ImageData, CanvasGradient, CanvasPattern,
// OffscreenCanvas and (canvas_path2d_jswani.go) Path2D (Issue #224).
//
// A canvas keeps its pixels here, not in the DOM. After every job
// publishCanvases writes each changed bitmap into the element's
// dom.CanvasBitmapAttr as a PNG data: URI, and layout draws the canvas as
// an <img> with that source.

// maxCanvasImageFile bounds an image file read for drawImage.
const maxCanvasImageFile = 32 << 20

// setBaseDir sets where drawImage reads local <img> files from.
func (s *jswaniSession) setBaseDir(dir string) {
	s.submit(func() { s.baseDir = dir })
}

// installCanvas defines the CanvasRenderingContext2D and ImageData
// globals. It runs once, from install.
func (s *jswaniSession) installCanvas() {
	vm := s.vm
	v, err := vm.RunString("(function CanvasRenderingContext2D() { throw new TypeError('Illegal constructor'); })")
	if err != nil {
		panic(err)
	}
	ctor := mustObject(v)
	s.ctxProto = mustObject(ctor.Get("prototype"))
	s.ctxProto.Set("constructor", ctor)
	vm.Set("CanvasRenderingContext2D", ctor)

	// ImageData is constructible: a JS function whose body hands the new
	// object to Go to fill in.
	v, err = vm.RunString("(function(init) { return function ImageData(a, b, c) { init(this, a, b, c); }; })")
	if err != nil {
		panic(err)
	}
	factory, _ := jswani.AssertFunction(v)
	initFn := vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		this, _ := call.Argument(0).AsObject()
		s.initImageData(this, call.Argument(1), call.Argument(2), call.Argument(3))
		return jswani.Undefined()
	})
	v, err = factory(jswani.Undefined(), initFn)
	if err != nil {
		panic(err)
	}
	idCtor := mustObject(v)
	s.imgDataProto = mustObject(idCtor.Get("prototype"))
	vm.Set("ImageData", idCtor)

	s.gradProto = s.illegalConstructor("CanvasGradient")
	s.gradProto.Set("addColorStop", func(call jswani.FunctionCall) jswani.Value {
		g, _ := s.handleOf(call.This).(*canvasGradient)
		if g == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("Failed to execute 'addColorStop' on 'CanvasGradient': 2 arguments required, but only " +
				strconv.Itoa(len(call.Arguments)) + " present."))
		}
		off := call.Argument(0).ToFloat()
		if math.IsNaN(off) || off < 0 || off > 1 {
			panic(s.namedError("IndexSizeError", "Failed to execute 'addColorStop' on 'CanvasGradient': The provided value ("+
				call.Argument(0).String()+") is outside the range (0.0, 1.0)."))
		}
		col, ok := parseCanvasColor(call.Argument(1).String())
		if !ok {
			panic(s.namedError("SyntaxError", "Failed to execute 'addColorStop' on 'CanvasGradient': The value provided ('"+
				call.Argument(1).String()+"') could not be parsed as a color."))
		}
		g.addStop(off, col)
		return jswani.Undefined()
	})
	s.patProto = s.illegalConstructor("CanvasPattern")
	s.patProto.Set("setTransform", func(call jswani.FunctionCall) jswani.Value {
		p, _ := s.handleOf(call.This).(*canvasPattern)
		if p == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		if len(call.Arguments) == 0 || jswani.IsUndefined(call.Argument(0)) {
			p.tf = identityMatrix
			return jswani.Undefined()
		}
		if m, ok := s.matrixFrom(call.Argument(0)); ok {
			p.tf = m
		}
		return jswani.Undefined()
	})

	s.installImageBitmap()
	s.installDOMMatrix()
	s.installPath2D()
	s.installOffscreenCanvas()
}

// canvasOf returns the bitmap state of a <canvas> element, made on first
// use.
func (s *jswaniSession) canvasOf(n *dom.Node) *canvas2d {
	if c, ok := s.canvases[n]; ok {
		return c
	}
	if s.canvases == nil {
		s.canvases = map[*dom.Node]*canvas2d{}
	}
	c := newCanvas2d(n)
	s.canvases[n] = c
	return c
}

// publishCanvases hands every changed bitmap to layout. It runs on the
// loop goroutine at the end of each job. It reports whether any canvas
// changed.
func (s *jswaniSession) publishCanvases() bool {
	changed := false
	for _, c := range s.canvases {
		c.ensure()
		if c.publish() {
			changed = true
		}
	}
	// (An OffscreenCanvas is not in s.canvases: it is never laid out.)
	return changed
}

// canvasWarn logs once per feature that a canvas feature is not supported.
func (s *jswaniSession) canvasWarn(what string) {
	if s.canvasWarned[what] {
		return
	}
	if s.canvasWarned == nil {
		s.canvasWarned = map[string]bool{}
	}
	s.canvasWarned[what] = true
	s.log("warn", "canvas: "+what+" is not supported (ignored)")
}

// addCanvasMembers gives a <canvas> element its width and height
// properties, getContext and toDataURL.
func (s *jswaniSession) addCanvasMembers(o *jswani.Object, n *dom.Node) {
	if n.Tag != "canvas" {
		return
	}
	vm := s.vm
	for _, name := range []string{"width", "height"} {
		def := dom.DefaultCanvasWidth
		if name == "height" {
			def = dom.DefaultCanvasHeight
		}
		o.DefineAccessorProperty(name, vm.ToValue(func() int {
			w, h := dom.CanvasSize(n)
			if name == "width" {
				return w
			}
			return h
		}), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			// An unsigned long attribute: a value out of range falls
			// back to the default. Setting either size, even to the
			// same value, clears the bitmap and the context state.
			v := call.Argument(0).ToInteger()
			if v < 0 || v > math.MaxInt32 {
				v = int64(def)
			}
			setAttr(n, name, strconv.FormatInt(v, 10))
			s.canvasOf(n).reset()
			return jswani.Undefined()
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	o.Set("getContext", func(call jswani.FunctionCall) jswani.Value {
		if call.Argument(0).String() != "2d" {
			return jswani.Null() // webgl, bitmaprenderer and the rest
		}
		if ctx, ok := s.canvasCtx[n]; ok {
			return ctx.Val()
		}
		ctx := s.newContext(s.canvasOf(n), s.b.wrap(n))
		if s.canvasCtx == nil {
			s.canvasCtx = map[*dom.Node]*jswani.Object{}
		}
		s.canvasCtx[n] = ctx
		return ctx.Val()
	})
	o.Set("toDataURL", func(call jswani.FunctionCall) jswani.Value {
		// Only PNG is encoded; as the specification says for a type the
		// browser cannot encode, every type (and the quality) gets PNG.
		c := s.canvasOf(n)
		c.ensure()
		if uri, ok := c.dataURL(); ok {
			return vm.ToValue(uri)
		}
		return vm.ToValue("data:,") // a canvas with a zero dimension
	})
	o.Set("toBlob", func(call jswani.FunctionCall) jswani.Value {
		cb, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'toBlob' on 'HTMLCanvasElement': The callback provided as parameter 1 is not a function."))
		}
		c := s.canvasOf(n)
		c.ensure()
		s.blobTask("toBlob", c, func(blob jswani.Value) {
			if _, err := cb(jswani.Undefined(), blob); err != nil {
				if _, isInt := err.(*jswani.InterruptedError); isInt {
					panic(err)
				}
				s.log("error", "toBlob: "+formatJSError(err))
			}
		})
		return jswani.Undefined()
	})
}

// pngBlob snapshots the bitmap as a PNG Blob; it is null for a canvas with
// a zero dimension.
func (s *jswaniSession) pngBlob(c *canvas2d) jswani.Value {
	var buf bytes.Buffer
	if c.img.Bounds().Empty() || png.Encode(&buf, c.img) != nil {
		return jswani.Null()
	}
	return s.newBlobObject(buf.Bytes(), "image/png").Val()
}

// blobTask encodes the bitmap now (a later drawing does not change the
// result) and hands the Blob to deliver in a task of the session's queue, so
// the page counts as busy until it has run. Only PNG is produced, whatever
// type was asked for.
func (s *jswaniSession) blobTask(name string, c *canvas2d, deliver func(blob jswani.Value)) {
	blob := s.pngBlob(c)
	s.scheduleInternalTask(name, func() { deliver(blob) })
}

// nums reads n numeric arguments for method name. Too few arguments throw
// a TypeError, as in browsers; ok is false when any is NaN or infinite,
// and the call must then do nothing.
func (s *jswaniSession) nums(call jswani.FunctionCall, name string, n int) (a []float64, ok bool) {
	return s.numsOn(call, "CanvasRenderingContext2D", name, n)
}

// numsOn is nums for a method of the interface iface.
func (s *jswaniSession) numsOn(call jswani.FunctionCall, iface, name string, n int) (a []float64, ok bool) {
	if len(call.Arguments) < n {
		panic(s.vm.NewTypeError("Failed to execute '" + name + "' on '" + iface + "': " +
			strconv.Itoa(n) + " arguments required, but only " + strconv.Itoa(len(call.Arguments)) + " present."))
	}
	a = make([]float64, n)
	ok = true
	for i := range a {
		a[i] = call.Arguments[i].ToFloat()
		if math.IsNaN(a[i]) || math.IsInf(a[i], 0) {
			ok = false
		}
	}
	return a, ok
}

// newContext makes the CanvasRenderingContext2D of the bitmap c; owner is
// the canvas element (or OffscreenCanvas) object that its canvas property
// returns. The caller keeps the object so getContext returns the same one
// each time.
func (s *jswaniSession) newContext(c *canvas2d, owner jswani.Value) *jswani.Object {
	vm := s.vm
	o := vm.NewObject()
	o.SetPrototype(s.ctxProto)
	o.Set("canvas", owner)

	// def defines a method that takes n numbers and does nothing when one
	// of them is not finite.
	def := func(name string, n int, f func(a []float64)) {
		o.Set(name, func(call jswani.FunctionCall) jswani.Value {
			if a, ok := s.nums(call, name, n); ok {
				f(a)
			}
			return jswani.Undefined()
		})
	}
	// prop defines an accessor property backed by get and set.
	prop := func(name string, get func() jswani.Value, set func(v jswani.Value)) {
		o.DefineAccessorProperty(name, vm.ToValue(func() jswani.Value {
			c.ensure()
			return get()
		}), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			c.ensure()
			set(call.Argument(0))
			return jswani.Undefined()
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	colorProp := func(name string, p *color.NRGBA) {
		prop(name, func() jswani.Value { return vm.ToValue(canvasColorString(*p)) }, func(v jswani.Value) {
			// An invalid color leaves the value unchanged.
			if col, ok := parseCanvasColor(v.String()); ok {
				*p = col
			}
		})
	}
	// styleProp is fillStyle or strokeStyle: a color string, a gradient or a
	// pattern. Reading gives back the same gradient or pattern object.
	styleProp := func(name string, p *paintStyle) {
		prop(name, func() jswani.Value {
			switch {
			case p.grad != nil:
				return p.grad.handle.(jswani.Value)
			case p.pat != nil:
				return p.pat.handle.(jswani.Value)
			}
			return vm.ToValue(canvasColorString(p.col))
		}, func(v jswani.Value) {
			switch h := s.handleOf(v).(type) {
			case *canvasGradient:
				*p = paintStyle{grad: h}
			case *canvasPattern:
				*p = paintStyle{pat: h}
			default:
				// An invalid color leaves the style unchanged.
				if col, ok := parseCanvasColor(v.String()); ok {
					*p = paintStyle{col: col}
				}
			}
		})
	}
	// enumProp is a string property that only accepts one of values.
	enumProp := func(name string, p *string, values ...string) {
		prop(name, func() jswani.Value { return vm.ToValue(*p) }, func(v jswani.Value) {
			str := v.String()
			for _, allowed := range values {
				if str == allowed {
					*p = str
					return
				}
			}
		})
	}
	numProp := func(name string, p *float64, valid func(float64) bool) {
		prop(name, func() jswani.Value { return vm.ToValue(*p) }, func(v jswani.Value) {
			if f := v.ToFloat(); !math.IsNaN(f) && !math.IsInf(f, 0) && valid(f) {
				*p = f
			}
		})
	}

	// state
	def("save", 0, func([]float64) { c.save() })
	def("restore", 0, func([]float64) { c.restore() })
	o.Set("reset", func() { c.reset() })
	styleProp("fillStyle", &c.st.fill)
	styleProp("strokeStyle", &c.st.stroke)
	colorProp("shadowColor", &c.st.shadowColor)
	numProp("shadowBlur", &c.st.shadowBlur, func(f float64) bool { return f >= 0 })
	numProp("shadowOffsetX", &c.st.shadowX, func(float64) bool { return true })
	numProp("shadowOffsetY", &c.st.shadowY, func(float64) bool { return true })
	// An unknown value is ignored.
	prop("globalCompositeOperation", func() jswani.Value { return vm.ToValue(c.st.comp) }, func(v jswani.Value) {
		op := v.String()
		if !validCompositeOps[op] {
			return
		}
		c.st.comp = op
	})
	numProp("lineWidth", &c.st.lineWidth, func(f float64) bool { return f > 0 })
	numProp("miterLimit", &c.st.miterLimit, func(f float64) bool { return f > 0 })
	numProp("globalAlpha", &c.st.alpha, func(f float64) bool { return f >= 0 && f <= 1 })
	enumProp("lineCap", &c.st.lineCap, "butt", "round", "square")
	enumProp("lineJoin", &c.st.lineJoin, "round", "bevel", "miter")
	enumProp("textAlign", &c.st.textAlign, "start", "end", "left", "right", "center")
	enumProp("textBaseline", &c.st.textBase, "top", "hanging", "middle", "alphabetic", "ideographic", "bottom")
	prop("font", func() jswani.Value { return vm.ToValue(c.st.font) }, func(v jswani.Value) { c.setFont(v.String()) })

	// transforms
	def("translate", 2, func(a []float64) { c.transform(1, 0, 0, 1, a[0], a[1]) })
	def("scale", 2, func(a []float64) { c.transform(a[0], 0, 0, a[1], 0, 0) })
	def("rotate", 1, func(a []float64) {
		sin, cos := math.Sincos(a[0])
		c.transform(cos, sin, -sin, cos, 0, 0)
	})
	def("transform", 6, func(a []float64) { c.transform(a[0], a[1], a[2], a[3], a[4], a[5]) })
	// setTransform takes six numbers or one matrix object (a getTransform
	// result, a DOMMatrix2DInit).
	o.Set("setTransform", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) == 1 {
			if m, ok := s.matrixFrom(call.Argument(0)); ok {
				c.setTransform(m.a, m.b, m.c, m.d, m.e, m.f)
			}
			return jswani.Undefined()
		}
		if a, ok := s.nums(call, "setTransform", 6); ok {
			c.setTransform(a[0], a[1], a[2], a[3], a[4], a[5])
		}
		return jswani.Undefined()
	})
	def("resetTransform", 0, func([]float64) { c.setTransform(1, 0, 0, 1, 0, 0) })
	o.Set("getTransform", func() jswani.Value {
		c.ensure()
		return s.newDOMMatrix(c.st.tf)
	})

	// rectangles
	def("fillRect", 4, func(a []float64) { c.fillRect(a[0], a[1], a[2], a[3]) })
	def("strokeRect", 4, func(a []float64) { c.strokeRect(a[0], a[1], a[2], a[3]) })
	def("clearRect", 4, func(a []float64) { c.clearRect(a[0], a[1], a[2], a[3]) })

	// paths
	def("beginPath", 0, func([]float64) { c.beginPath() })
	for _, name := range pathMethods {
		o.Set(name, func(call jswani.FunctionCall) jswani.Value {
			if op, ok := s.pathOp("CanvasRenderingContext2D", name, call); ok {
				op(c.builder())
			}
			return jswani.Undefined()
		})
	}
	// fillRule reads a CanvasFillRule argument (nil or undefined: nonzero)
	// and reports whether it is "evenodd"; any other value throws.
	fillRule := func(name string, v jswani.Value) (evenOdd bool) {
		if v.IsZero() || jswani.IsUndefined(v) {
			return false
		}
		switch rule := v.String(); rule {
		case "nonzero":
			return false
		case "evenodd":
			return true
		default:
			panic(vm.NewTypeError("Failed to execute '" + name + "' on 'CanvasRenderingContext2D': The provided value '" +
				rule + "' is not a valid enum value of type CanvasFillRule."))
		}
	}
	// fillArgs reads the ([path,] [fillRule]) arguments of fill and clip:
	// the subpaths to use (the current path, or a Path2D built under the
	// current transform) and whether the rule is evenodd.
	fillArgs := func(call jswani.FunctionCall, name string) (subs []subpath, evenOdd bool) {
		c.ensure()
		subs = c.pb.subs
		args := call.Arguments
		if len(args) > 0 {
			if p := s.pathArg(args[0]); p != nil {
				subs = p.replay(c.st.tf)
				args = args[1:]
			} else if len(args) > 1 {
				panic(vm.NewTypeError("Failed to execute '" + name + "' on 'CanvasRenderingContext2D': parameter 1 is not of type 'Path2D'."))
			}
		}
		if len(args) > 0 {
			evenOdd = fillRule(name, args[0])
		}
		return subs, evenOdd
	}
	o.Set("fill", func(call jswani.FunctionCall) jswani.Value {
		subs, evenOdd := fillArgs(call, "fill")
		c.fillSubs(subs, evenOdd)
		return jswani.Undefined()
	})
	o.Set("clip", func(call jswani.FunctionCall) jswani.Value {
		subs, evenOdd := fillArgs(call, "clip")
		c.clipSubs(subs, evenOdd)
		return jswani.Undefined()
	})
	o.Set("stroke", func(call jswani.FunctionCall) jswani.Value {
		c.ensure()
		subs := c.pb.subs
		if len(call.Arguments) > 0 {
			p := s.pathArg(call.Argument(0))
			if p == nil {
				panic(vm.NewTypeError("Failed to execute 'stroke' on 'CanvasRenderingContext2D': parameter 1 is not of type 'Path2D'."))
			}
			subs = p.replay(c.st.tf)
		}
		c.strokeSubs(subs)
		return jswani.Undefined()
	})
	// isPointInPath([path,] x, y [, fillRule]): the point is in canvas
	// pixels, not affected by the current transform.
	o.Set("isPointInPath", func(call jswani.FunctionCall) jswani.Value {
		c.ensure()
		subs := c.pb.subs
		args := call.Arguments
		if p := s.pathArg(call.Argument(0)); p != nil {
			subs = p.replay(c.st.tf)
			args = args[1:]
		}
		if len(args) < 2 {
			panic(vm.NewTypeError("Failed to execute 'isPointInPath' on 'CanvasRenderingContext2D': 2 arguments required, but only " +
				strconv.Itoa(len(args)) + " present."))
		}
		x, y := args[0].ToFloat(), args[1].ToFloat()
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
			return vm.ToValue(false)
		}
		var ruleArg jswani.Value
		if len(args) > 2 {
			ruleArg = args[2]
		}
		// The rule is honored here (a point test needs no rasterizer).
		return vm.ToValue(pointInSubs(subs, x, y, fillRule("isPointInPath", ruleArg)))
	})

	// text
	textMethod := func(name string, draw func(str string, x, y, maxWidth float64)) {
		o.Set(name, func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 3 {
				panic(vm.NewTypeError("Failed to execute '" + name + "' on 'CanvasRenderingContext2D': 3 arguments required, but only " +
					strconv.Itoa(len(call.Arguments)) + " present."))
			}
			x, y := call.Argument(1).ToFloat(), call.Argument(2).ToFloat()
			if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
				return jswani.Undefined()
			}
			maxWidth := 0.0 // no limit
			if len(call.Arguments) > 3 {
				if maxWidth = call.Argument(3).ToFloat(); math.IsNaN(maxWidth) || maxWidth <= 0 {
					return jswani.Undefined()
				}
			}
			draw(call.Argument(0).String(), x, y, maxWidth)
			return jswani.Undefined()
		})
	}
	textMethod("fillText", c.fillText)
	textMethod("strokeText", c.strokeText)
	o.Set("measureText", func(call jswani.FunctionCall) jswani.Value {
		c.ensure()
		run := c.measure(call.Argument(0).String())
		left, right := 0.0, run.width
		switch c.st.textAlign {
		case "center":
			left, right = run.width/2, run.width/2
		case "right", "end":
			left, right = run.width, 0
		}
		m := vm.NewObject()
		for k, v := range map[string]float64{
			"width":                    run.width,
			"actualBoundingBoxLeft":    left,
			"actualBoundingBoxRight":   right,
			"actualBoundingBoxAscent":  run.asc,
			"actualBoundingBoxDescent": run.des,
			"fontBoundingBoxAscent":    run.asc,
			"fontBoundingBoxDescent":   run.des,
			"emHeightAscent":           run.asc,
			"emHeightDescent":          run.des,
			"alphabeticBaseline":       0,
			"hangingBaseline":          run.asc * 0.8,
			"ideographicBaseline":      -run.des,
		} {
			m.Set(k, v)
		}
		return m.Val()
	})

	// images and pixels
	o.Set("drawImage", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 3 {
			panic(vm.NewTypeError("Failed to execute 'drawImage' on 'CanvasRenderingContext2D': 3 arguments required, but only " +
				strconv.Itoa(len(call.Arguments)) + " present."))
		}
		src := s.canvasSource(call.Argument(0), "drawImage")
		nargs := len(call.Arguments) - 1
		if nargs != 2 && nargs != 4 && nargs != 8 {
			panic(vm.NewTypeError("Failed to execute 'drawImage' on 'CanvasRenderingContext2D': Valid arities are: [3, 5, 9], but " +
				strconv.Itoa(len(call.Arguments)) + " arguments provided."))
		}
		a := make([]float64, nargs)
		for i := range a {
			a[i] = call.Arguments[i+1].ToFloat()
			if math.IsNaN(a[i]) || math.IsInf(a[i], 0) {
				return jswani.Undefined()
			}
		}
		if src == nil {
			return jswani.Undefined() // an image that is not loaded draws nothing
		}
		w, h := float64(src.Bounds().Dx()), float64(src.Bounds().Dy())
		switch nargs {
		case 2:
			c.drawImage(src, 0, 0, w, h, a[0], a[1], w, h)
		case 4:
			c.drawImage(src, 0, 0, w, h, a[0], a[1], a[2], a[3])
		default:
			c.drawImage(src, a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7])
		}
		return jswani.Undefined()
	})
	o.Set("createImageData", func(call jswani.FunctionCall) jswani.Value {
		var w, h int
		if len(call.Arguments) == 1 {
			src, ok := call.Argument(0).AsObject()
			if !ok {
				panic(vm.NewTypeError("Failed to execute 'createImageData' on 'CanvasRenderingContext2D': parameter 1 is not of type 'ImageData'."))
			}
			w, h = int(src.Get("width").ToInteger()), int(src.Get("height").ToInteger())
		} else {
			if len(call.Arguments) < 2 {
				panic(vm.NewTypeError("Failed to execute 'createImageData' on 'CanvasRenderingContext2D': 2 arguments required, but only " +
					strconv.Itoa(len(call.Arguments)) + " present."))
			}
			w, h = int(call.Argument(0).ToInteger()), int(call.Argument(1).ToInteger())
			// A negative size is taken as its absolute value.
			w, h = absInt(w), absInt(h)
		}
		return s.newImageData(w, h, nil)
	})
	o.Set("getImageData", func(call jswani.FunctionCall) jswani.Value {
		a, ok := s.nums(call, "getImageData", 4)
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'getImageData' on 'CanvasRenderingContext2D': The provided double value is non-finite."))
		}
		sx, sy, sw, sh := int(math.Floor(a[0])), int(math.Floor(a[1])), int(a[2]), int(a[3])
		if sw < 0 {
			sx, sw = sx+sw, -sw
		}
		if sh < 0 {
			sy, sh = sy+sh, -sh
		}
		c.ensure()
		return s.newImageData(sw, sh, func(buf []byte) { copy(buf, c.getImageData(sx, sy, sw, sh)) })
	})
	o.Set("putImageData", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) != 3 && len(call.Arguments) != 7 {
			panic(vm.NewTypeError("Failed to execute 'putImageData' on 'CanvasRenderingContext2D': Valid arities are: [3, 7], but " +
				strconv.Itoa(len(call.Arguments)) + " arguments provided."))
		}
		src, ok := call.Argument(0).AsObject()
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'putImageData' on 'CanvasRenderingContext2D': parameter 1 is not of type 'ImageData'."))
		}
		w, h := int(src.Get("width").ToInteger()), int(src.Get("height").ToInteger())
		buf, off, length, ok := viewBytes(src.Get("data"))
		// The width and height come from the argument object, which a
		// script can fake: hold them to the same caps as a real ImageData
		// before any product of them is trusted (an uncapped product can
		// overflow and slip past the length check below).
		if !ok || w <= 0 || h <= 0 || w > maxCanvasPixels || h > maxCanvasPixels ||
			int64(w)*int64(h) > maxCanvasPixels || length < int64(w)*int64(h)*4 {
			panic(vm.NewTypeError("Failed to execute 'putImageData' on 'CanvasRenderingContext2D': parameter 1 is not of type 'ImageData'."))
		}
		var f [6]float64
		for i := 1; i < len(call.Arguments); i++ {
			f[i-1] = call.Arguments[i].ToFloat()
			if math.IsNaN(f[i-1]) || math.IsInf(f[i-1], 0) {
				panic(vm.NewTypeError("Failed to execute 'putImageData' on 'CanvasRenderingContext2D': The provided double value is non-finite."))
			}
		}
		dx, dy := int(math.Floor(f[0])), int(math.Floor(f[1]))
		x, y, dw, dh := 0, 0, w, h
		if len(call.Arguments) == 7 {
			x, y, dw, dh = int(math.Floor(f[2])), int(math.Floor(f[3])), int(math.Floor(f[4])), int(math.Floor(f[5]))
			// A negative dirty size runs backwards from its origin.
			if dw < 0 {
				x, dw = x+dw, -dw
			}
			if dh < 0 {
				y, dh = y+dh, -dh
			}
		}
		c.putImageData(buf[off:off+length], w, h, dx, dy, x, y, dw, dh)
		return jswani.Undefined()
	})

	// gradients and patterns
	newGradient := func(kind int, p [6]float64) jswani.Value {
		g := &canvasGradient{kind: kind, p: p}
		gobj := vm.NewObject()
		gobj.SetPrototype(s.gradProto)
		s.setHandle(gobj, g)
		g.handle = gobj.Val()
		return gobj.Val()
	}
	o.Set("createLinearGradient", func(call jswani.FunctionCall) jswani.Value {
		a, ok := s.nums(call, "createLinearGradient", 4)
		if !ok {
			// A non-finite coordinate throws, unlike the drawing methods.
			panic(vm.NewTypeError("Failed to execute 'createLinearGradient' on 'CanvasRenderingContext2D': The provided double value is non-finite."))
		}
		return newGradient(gradLinear, [6]float64{a[0], a[1], a[2], a[3]})
	})
	o.Set("createRadialGradient", func(call jswani.FunctionCall) jswani.Value {
		a, ok := s.nums(call, "createRadialGradient", 6)
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'createRadialGradient' on 'CanvasRenderingContext2D': The provided double value is non-finite."))
		}
		if a[2] < 0 || a[5] < 0 {
			panic(s.namedError("IndexSizeError", "Failed to execute 'createRadialGradient' on 'CanvasRenderingContext2D': The radius provided is negative."))
		}
		return newGradient(gradRadial, [6]float64{a[0], a[1], a[2], a[3], a[4], a[5]})
	})
	o.Set("createConicGradient", func(call jswani.FunctionCall) jswani.Value {
		a, ok := s.nums(call, "createConicGradient", 3)
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'createConicGradient' on 'CanvasRenderingContext2D': The provided double value is non-finite."))
		}
		return newGradient(gradConic, [6]float64{a[0], a[1], a[2]})
	})
	o.Set("createPattern", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("Failed to execute 'createPattern' on 'CanvasRenderingContext2D': 2 arguments required, but only " +
				strconv.Itoa(len(call.Arguments)) + " present."))
		}
		repX, repY := true, true
		switch call.Argument(1).String() {
		case "repeat", "":
		case "repeat-x":
			repY = false
		case "repeat-y":
			repX = false
		case "no-repeat":
			repX, repY = false, false
		default:
			if !jswani.IsNull(call.Argument(1)) {
				panic(vm.NewTypeError("Failed to execute 'createPattern' on 'CanvasRenderingContext2D': The provided type ('" +
					call.Argument(1).String() + "') is not a valid repetition type."))
			}
		}
		if jswani.IsNull(call.Argument(0)) {
			return jswani.Null()
		}
		src := s.canvasSource(call.Argument(0), "createPattern")
		if src == nil {
			return jswani.Null() // an image that is not loaded
		}
		// The pattern is a snapshot: later drawing on a canvas source does
		// not change it.
		p := &canvasPattern{img: toRGBA(src), repX: repX, repY: repY, tf: identityMatrix}
		pobj := vm.NewObject()
		pobj.SetPrototype(s.patProto)
		s.setHandle(pobj, p)
		p.handle = pobj.Val()
		return pobj.Val()
	})

	// Line dashes, stroke hit testing, and image smoothing.
	o.Set("setLineDash", func(call jswani.FunctionCall) jswani.Value {
		c.ensure()
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("Failed to execute 'setLineDash' on 'CanvasRenderingContext2D': 1 argument required, but only 0 present."))
		}
		arr, ok := call.Argument(0).AsObject()
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'setLineDash' on 'CanvasRenderingContext2D': The provided value cannot be converted to a sequence."))
		}
		lv := arr.Get("length")
		if lv.IsZero() || jswani.IsUndefined(lv) {
			panic(vm.NewTypeError("Failed to execute 'setLineDash' on 'CanvasRenderingContext2D': The provided value cannot be converted to a sequence."))
		}
		n := lv.ToInteger()
		if n > maxCanvasDashSteps {
			panic(s.namedError("RangeError", "The line dash sequence is too large."))
		}
		segs := make([]float64, max(0, n))
		for i := range segs {
			item := arr.Get(strconv.Itoa(i))
			if item.IsZero() {
				return jswani.Undefined()
			}
			v := item.ToFloat()
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return jswani.Undefined()
			}
			segs[i] = v
		}
		if len(segs)%2 == 1 {
			segs = append(segs, segs...)
		}
		c.st.lineDash = segs
		return jswani.Undefined()
	})
	o.Set("getLineDash", func() jswani.Value {
		c.ensure()
		arr := vm.NewArray()
		for i, v := range c.st.lineDash {
			arr.Set(strconv.Itoa(i), v)
		}
		return arr.Val()
	})
	numProp("lineDashOffset", &c.st.lineDashOffset, func(float64) bool { return true })
	o.Set("isPointInStroke", func(call jswani.FunctionCall) jswani.Value {
		c.ensure()
		subs := c.pb.subs
		args := call.Arguments
		if len(args) > 0 {
			if p := s.pathArg(args[0]); p != nil {
				subs = p.replay(c.st.tf)
				args = args[1:]
			}
		}
		if len(args) < 2 {
			panic(vm.NewTypeError("Failed to execute 'isPointInStroke' on 'CanvasRenderingContext2D': 2 arguments required, but only " +
				strconv.Itoa(len(args)) + " present."))
		}
		x, y := args[0].ToFloat(), args[1].ToFloat()
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
			return vm.ToValue(false)
		}
		return vm.ToValue(pointInPolys(c.strokePolys(subs), x, y, false))
	})
	prop("imageSmoothingEnabled", func() jswani.Value {
		return vm.ToValue(c.st.imageSmoothingEnabled)
	}, func(v jswani.Value) {
		c.st.imageSmoothingEnabled = v.ToBoolean()
	})
	enumProp("imageSmoothingQuality", &c.st.imageSmoothingQuality, "low", "medium", "high")
	return o
}

// installOffscreenCanvas defines OffscreenCanvas(width, height). Its bitmap
// is the same canvas2d an element has, over a node that is not in the
// document, so getContext("2d") gives the same context and drawImage takes
// it as a source. It is never laid out, hence not in s.canvases.
func (s *jswaniSession) installOffscreenCanvas() {
	vm := s.vm
	s.constructible("OffscreenCanvas", func(this *jswani.Object, argc int, a, b jswani.Value) {
		if argc < 2 {
			panic(vm.NewTypeError("Failed to construct 'OffscreenCanvas': 2 arguments required, but only " + strconv.Itoa(argc) + " present."))
		}
		dim := func(v jswani.Value) string {
			return strconv.FormatInt(max(0, min(v.ToInteger(), math.MaxInt32)), 10)
		}
		n := &dom.Node{Tag: "canvas", NS: nsXHTML, Attr: map[string]string{"width": dim(a), "height": dim(b)}}
		c := newCanvas2d(n)
		s.setHandle(this, c)
		ts := s.newTargetState(this)
		s.installTargetMethods(this, ts)
		for _, name := range []string{"width", "height"} {
			this.DefineAccessorProperty(name, vm.ToValue(func() int {
				w, h := dom.CanvasSize(n)
				if name == "width" {
					return w
				}
				return h
			}), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				// Setting either size, even to the same value, clears the
				// bitmap and the context state.
				n.Attr[name] = dim(call.Argument(0))
				c.reset()
				return jswani.Undefined()
			}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		var ctx *jswani.Object
		this.Set("getContext", func(call jswani.FunctionCall) jswani.Value {
			if call.Argument(0).String() != "2d" {
				return jswani.Null()
			}
			if ctx == nil {
				ctx = s.newContext(c, this.Val())
			}
			return ctx.Val()
		})
		this.Set("convertToBlob", func() jswani.Value {
			p, resolve, reject := vm.NewPromise()
			c.ensure()
			if c.img.Bounds().Empty() {
				_ = reject(s.namedError("InvalidStateError", "The size of the OffscreenCanvas is zero."))
			} else {
				_ = resolve(s.pngBlob(c))
			}
			return vm.ToValue(p)
		})
		this.Set("transferToImageBitmap", func() jswani.Value {
			c.ensure()
			if c.img.Bounds().Empty() {
				panic(s.namedError("InvalidStateError", "Failed to execute 'transferToImageBitmap' on 'OffscreenCanvas': The image source has zero width or height."))
			}
			transferred := c.img
			c.img = image.NewRGBA(transferred.Bounds())
			return s.newImageBitmap(transferred)
		})
	})
}

type imageBitmap struct {
	img    *image.RGBA
	closed bool
}

func (s *jswaniSession) newImageBitmap(img *image.RGBA) jswani.Value {
	o := s.vm.NewObject()
	o.SetPrototype(s.imgBitmapProto)
	s.setHandle(o, &imageBitmap{img: img})
	return o.Val()
}

func (s *jswaniSession) installImageBitmap() {
	vm := s.vm
	proto := s.illegalConstructor("ImageBitmap")
	s.imgBitmapProto = proto
	bitmapOf := func(call jswani.FunctionCall) *imageBitmap {
		bm, _ := s.handleOf(call.This).(*imageBitmap)
		if bm == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		return bm
	}
	proto.DefineAccessorProperty("width", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		bm := bitmapOf(call)
		if bm.closed || bm.img == nil {
			return vm.ToValue(0)
		}
		return vm.ToValue(bm.img.Bounds().Dx())
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	proto.DefineAccessorProperty("height", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		bm := bitmapOf(call)
		if bm.closed || bm.img == nil {
			return vm.ToValue(0)
		}
		return vm.ToValue(bm.img.Bounds().Dy())
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	proto.Set("close", func(call jswani.FunctionCall) jswani.Value {
		bm := bitmapOf(call)
		bm.closed = true
		bm.img = nil
		return jswani.Undefined()
	})

	vm.Set("createImageBitmap", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) < 1 {
			_ = reject(vm.NewTypeError("Failed to execute 'createImageBitmap': 1 argument required, but only 0 present."))
			return vm.ToValue(p)
		}
		src, errVal := s.imageBitmapSource(call.Argument(0))
		if !errVal.IsZero() {
			_ = reject(errVal)
			return vm.ToValue(p)
		}
		b := src.Bounds()
		sx, sy, sw, sh := 0, 0, b.Dx(), b.Dy()
		if len(call.Arguments) >= 5 {
			const originLimit = 2 * maxCanvasPixels
			sx = int(max(-originLimit, min(originLimit, call.Argument(1).ToInteger())))
			sy = int(max(-originLimit, min(originLimit, call.Argument(2).ToInteger())))
			width, height := call.Argument(3).ToInteger(), call.Argument(4).ToInteger()
			if width == 0 || height == 0 || width < -maxCanvasPixels || width > maxCanvasPixels ||
				height < -maxCanvasPixels || height > maxCanvasPixels ||
				int64(absInt(int(width)))*int64(absInt(int(height))) > maxCanvasPixels {
				_ = reject(s.namedError("RangeError", "The requested crop dimensions are outside the supported range."))
				return vm.ToValue(p)
			}
			sw, sh = int(width), int(height)
			if sw < 0 {
				sx, sw = sx+sw, -sw
			}
			if sh < 0 {
				sy, sh = sy+sh, -sh
			}
		}
		dst := image.NewRGBA(image.Rect(0, 0, sw, sh))
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				sp := image.Pt(b.Min.X+sx+x, b.Min.Y+sy+y)
				if !sp.In(b) {
					continue
				}
				si := src.PixOffset(sp.X, sp.Y)
				di := dst.PixOffset(x, y)
				copy(dst.Pix[di:di+4], src.Pix[si:si+4])
			}
		}
		_ = resolve(s.newImageBitmap(dst))
		return vm.ToValue(p)
	})
}

func (s *jswaniSession) imageBitmapSource(v jswani.Value) (*image.RGBA, jswani.Value) {
	if bm, ok := s.handleOf(v).(*imageBitmap); ok {
		if bm.closed || bm.img == nil || bm.img.Bounds().Empty() {
			return nil, s.namedError("InvalidStateError", "The image source is detached.")
		}
		return bm.img, jswani.Value{}
	}
	if cv, ok := s.handleOf(v).(*canvas2d); ok {
		cv.ensure()
		if cv.img.Bounds().Empty() {
			return nil, s.namedError("InvalidStateError", "The image argument is a canvas element with a width or height of 0.")
		}
		return cv.img, jswani.Value{}
	}
	if o, ok := v.AsObject(); ok {
		if buf, off, length, isView := viewBytes(o.Get("data")); isView {
			width, height := o.Get("width"), o.Get("height")
			if width.IsZero() || height.IsZero() {
				return nil, s.vm.NewTypeError("The image source has missing dimensions.").Val()
			}
			w, h := width.ToInteger(), height.ToInteger()
			if w > 0 && h > 0 && w <= maxCanvasPixels && h <= maxCanvasPixels &&
				w*h <= maxCanvasPixels && w*h*4 <= length {
				w, h := int(w), int(h)
				out := image.NewRGBA(image.Rect(0, 0, w, h))
				data := buf[off : off+length]
				for y := 0; y < h; y++ {
					for x := 0; x < w; x++ {
						si := (y*w + x) * 4
						di := out.PixOffset(x, y)
						a := uint32(data[si+3])
						out.Pix[di] = uint8((uint32(data[si])*a + 127) / 255)
						out.Pix[di+1] = uint8((uint32(data[si+1])*a + 127) / 255)
						out.Pix[di+2] = uint8((uint32(data[si+2])*a + 127) / 255)
						out.Pix[di+3] = uint8(a)
					}
				}
				return out, jswani.Value{}
			}
		}
	}
	if n := s.b.nodeOf(v); n != nil {
		switch n.Tag {
		case "canvas":
			cv := s.canvasOf(n)
			cv.ensure()
			if cv.img.Bounds().Empty() {
				return nil, s.namedError("InvalidStateError", "The image argument is a canvas element with a width or height of 0.")
			}
			return cv.img, jswani.Value{}
		case "img":
			img := s.loadCanvasImage(n)
			if img == nil {
				return nil, s.namedError("InvalidStateError", "The image could not be decoded.")
			}
			return img, jswani.Value{}
		}
	}
	return nil, s.vm.NewTypeError("Failed to execute 'createImageBitmap': The provided value is not a valid image source.").Val()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// newClampedArray makes a zeroed Uint8ClampedArray of n bytes.
func (s *jswaniSession) newClampedArray(n int) *jswani.Object {
	arr, err := s.vm.New(s.vm.Get("Uint8ClampedArray"), s.vm.ToValue(n))
	if err != nil {
		panic(s.vm.NewGoError(err))
	}
	return arr
}

// checkImageDataSize throws unless w x h is a usable ImageData size.
func (s *jswaniSession) checkImageDataSize(w, h int) {
	if w <= 0 || h <= 0 {
		panic(s.namedError("IndexSizeError", "The source width and height must be nonzero."))
	}
	if w > maxCanvasPixels || h > maxCanvasPixels || w*h > maxCanvasPixels {
		panic(s.namedError("IndexSizeError", "The requested image data is too large."))
	}
}

// defineImageData gives o the read-only members of an ImageData.
func (s *jswaniSession) defineImageData(o *jswani.Object, w, h int, data *jswani.Object) {
	vm := s.vm
	o.DefineDataProperty("width", vm.ToValue(w), jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	o.DefineDataProperty("height", vm.ToValue(h), jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	o.DefineDataProperty("data", data.Val(), jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	o.DefineDataProperty("colorSpace", vm.ToValue("srgb"), jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}

// newImageData makes an ImageData of w x h pixels, transparent black, or
// filled by fill (which gets the pixel bytes).
func (s *jswaniSession) newImageData(w, h int, fill func(buf []byte)) jswani.Value {
	s.checkImageDataSize(w, h)
	arr := s.newClampedArray(w * h * 4)
	if fill != nil {
		if buf, off, length, ok := viewBytes(arr.Val()); ok {
			fill(buf[off : off+length])
		}
	}
	o := s.vm.NewObject()
	o.SetPrototype(s.imgDataProto)
	s.defineImageData(o, w, h, arr)
	return o.Val()
}

// initImageData is the body of the ImageData constructor: new
// ImageData(width, height) or new ImageData(data, width[, height]).
func (s *jswaniSession) initImageData(this *jswani.Object, a, b, c jswani.Value) {
	vm := s.vm
	if this == nil {
		panic(vm.NewTypeError("Failed to construct 'ImageData': Please use the 'new' operator."))
	}
	if ao, ok := a.AsObject(); ok {
		_, _, length, isView := viewBytes(ao.Val())
		if !isView {
			panic(vm.NewTypeError("Failed to construct 'ImageData': parameter 1 is not of type 'Uint8ClampedArray'."))
		}
		w := int(b.ToInteger())
		if w <= 0 {
			panic(s.namedError("IndexSizeError", "The source width is zero or not a number."))
		}
		if length%4 != 0 {
			panic(s.namedError("InvalidStateError", "The input data length is not a multiple of 4."))
		}
		pixels := int(length / 4)
		if pixels == 0 || pixels%w != 0 {
			panic(s.namedError("IndexSizeError", "The input data length is not a multiple of (4 * width)."))
		}
		h := pixels / w
		if !jswani.IsUndefined(c) && int(c.ToInteger()) != h {
			panic(s.namedError("IndexSizeError", "The input data length is not equal to (4 * width * height)."))
		}
		s.defineImageData(this, w, h, ao)
		return
	}
	w, h := int(a.ToInteger()), int(b.ToInteger())
	s.checkImageDataSize(w, h)
	s.defineImageData(this, w, h, s.newClampedArray(w*h*4))
}

// canvasSource resolves an image argument of method fn (drawImage,
// createPattern) to a bitmap: an <img> element (a data: URI or a local
// file), a <canvas> element or an OffscreenCanvas. A nil result means an
// image that could not be loaded.
func (s *jswaniSession) canvasSource(v jswani.Value, fn string) *image.RGBA {
	zero := func() {
		panic(s.namedError("InvalidStateError", "The image argument is a canvas element with a width or height of 0."))
	}
	if bm, ok := s.handleOf(v).(*imageBitmap); ok {
		if bm.closed || bm.img == nil || bm.img.Bounds().Empty() {
			panic(s.namedError("InvalidStateError", "The image source is detached."))
		}
		return bm.img
	}
	if cv, ok := s.handleOf(v).(*canvas2d); ok { // OffscreenCanvas
		cv.ensure()
		if cv.img.Bounds().Empty() {
			zero()
		}
		return cv.img
	}
	n := s.b.nodeOf(v)
	if n != nil {
		switch n.Tag {
		case "canvas":
			cv := s.canvasOf(n)
			cv.ensure()
			if cv.img.Bounds().Empty() {
				zero()
			}
			return cv.img
		case "img":
			return s.loadCanvasImage(n)
		}
	}
	panic(s.vm.NewTypeError("Failed to execute '" + fn + "' on 'CanvasRenderingContext2D': The provided value is not of type '(CSSImageValue or HTMLImageElement or SVGImageElement or HTMLVideoElement or HTMLCanvasElement or ImageBitmap or OffscreenCanvas or VideoFrame)'."))
}

// loadCanvasImage decodes the image an <img> element points at, caching
// the result (a failure too) by src.
func (s *jswaniSession) loadCanvasImage(n *dom.Node) *image.RGBA {
	src := n.Attr["src"]
	if src == "" {
		return nil
	}
	if img, ok := s.canvasImgs[src]; ok {
		return img
	}
	img := s.decodeCanvasImage(src)
	if s.canvasImgs == nil {
		s.canvasImgs = map[string]*image.RGBA{}
	}
	s.canvasImgs[src] = img
	return img
}

func (s *jswaniSession) decodeCanvasImage(src string) *image.RGBA {
	data, isData, err := datauri.Decode(src)
	if !isData {
		if s.baseDir == "" || strings.Contains(src, "://") || filex.IsNetworkPath(src) {
			return nil
		}
		p := src
		if !filepath.IsAbs(p) {
			p = filepath.Join(s.baseDir, p)
		}
		data, err = filex.ReadUnder(s.baseDir, p, maxCanvasImageFile, false)
	}
	if err != nil {
		return nil
	}
	w, h, err := svgimg.ConfigOfErr(data)
	if err != nil || w <= 0 || h <= 0 || w > maxCanvasPixels || h > maxCanvasPixels || w*h > maxCanvasPixels {
		return nil
	}
	img, err := svgimg.DecodeOf(data)
	if err != nil {
		return nil
	}
	return toRGBA(img)
}
