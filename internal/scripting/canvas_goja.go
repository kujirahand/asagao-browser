//go:build asagao_js

package scripting

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dop251/goja"

	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
)

// This file binds the Canvas 2D bitmap engine (canvas2d_goja.go) to
// JavaScript: HTMLCanvasElement's width, height, getContext and toDataURL,
// CanvasRenderingContext2D and ImageData (Issue #224, stage 1).
//
// A canvas keeps its pixels here, not in the DOM. After every job
// publishCanvases writes each changed bitmap into the element's
// dom.CanvasBitmapAttr as a PNG data: URI, and layout draws the canvas as
// an <img> with that source.

// maxCanvasImageFile bounds an image file read for drawImage.
const maxCanvasImageFile = 32 << 20

// setBaseDir sets where drawImage reads local <img> files from.
func (s *gojaSession) setBaseDir(dir string) {
	s.submit(func() { s.baseDir = dir })
}

// installCanvas defines the CanvasRenderingContext2D and ImageData
// globals. It runs once, from install.
func (s *gojaSession) installCanvas() {
	vm := s.vm
	v, err := vm.RunString("(function CanvasRenderingContext2D() { throw new TypeError('Illegal constructor'); })")
	if err != nil {
		panic(err)
	}
	ctor := v.(*goja.Object)
	s.ctxProto = ctor.Get("prototype").(*goja.Object)
	s.ctxProto.Set("constructor", ctor)
	vm.Set("CanvasRenderingContext2D", ctor)

	// ImageData is constructible: a JS function whose body hands the new
	// object to Go to fill in.
	v, err = vm.RunString("(function(init) { return function ImageData(a, b, c) { init(this, a, b, c); }; })")
	if err != nil {
		panic(err)
	}
	factory, _ := goja.AssertFunction(v)
	initFn := vm.ToValue(func(call goja.FunctionCall) goja.Value {
		this, _ := call.Argument(0).(*goja.Object)
		s.initImageData(this, call.Argument(1), call.Argument(2), call.Argument(3))
		return goja.Undefined()
	})
	v, err = factory(goja.Undefined(), initFn)
	if err != nil {
		panic(err)
	}
	idCtor := v.(*goja.Object)
	s.imgDataProto = idCtor.Get("prototype").(*goja.Object)
	vm.Set("ImageData", idCtor)
}

// canvasOf returns the bitmap state of a <canvas> element, made on first
// use.
func (s *gojaSession) canvasOf(n *dom.Node) *canvas2d {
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
// loop goroutine at the end of each job.
func (s *gojaSession) publishCanvases() {
	for _, c := range s.canvases {
		c.ensure()
		c.publish()
	}
}

// canvasWarn logs once per feature that a canvas feature is not supported.
func (s *gojaSession) canvasWarn(what string) {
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
func (s *gojaSession) addCanvasMembers(o *goja.Object, n *dom.Node) {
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
		}), vm.ToValue(func(call goja.FunctionCall) goja.Value {
			// An unsigned long attribute: a value out of range falls
			// back to the default. Setting either size, even to the
			// same value, clears the bitmap and the context state.
			v := call.Argument(0).ToInteger()
			if v < 0 || v > math.MaxInt32 {
				v = int64(def)
			}
			setAttr(n, name, strconv.FormatInt(v, 10))
			s.canvasOf(n).reset()
			return goja.Undefined()
		}), goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	o.Set("getContext", func(call goja.FunctionCall) goja.Value {
		if call.Argument(0).String() != "2d" {
			return goja.Null() // webgl, bitmaprenderer and the rest
		}
		return s.canvasContext(n)
	})
	o.Set("toDataURL", func(call goja.FunctionCall) goja.Value {
		// Only PNG is encoded; as the specification says for a type the
		// browser cannot encode, every type (and the quality) gets PNG.
		c := s.canvasOf(n)
		c.ensure()
		if uri, ok := c.dataURL(); ok {
			return vm.ToValue(uri)
		}
		return vm.ToValue("data:,") // a canvas with a zero dimension
	})
}

// nums reads n numeric arguments for method name. Too few arguments throw
// a TypeError, as in browsers; ok is false when any is NaN or infinite,
// and the call must then do nothing.
func (s *gojaSession) nums(call goja.FunctionCall, name string, n int) (a []float64, ok bool) {
	if len(call.Arguments) < n {
		panic(s.vm.NewTypeError("Failed to execute '" + name + "' on 'CanvasRenderingContext2D': " +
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

// canvasContext returns the CanvasRenderingContext2D of n, made on the
// first getContext("2d"); later calls return the same object.
func (s *gojaSession) canvasContext(n *dom.Node) goja.Value {
	if o, ok := s.canvasCtx[n]; ok {
		return o
	}
	vm := s.vm
	c := s.canvasOf(n)
	o := vm.NewObject()
	o.SetPrototype(s.ctxProto)
	if s.canvasCtx == nil {
		s.canvasCtx = map[*dom.Node]*goja.Object{}
	}
	s.canvasCtx[n] = o
	o.Set("canvas", s.b.wrap(n))

	// def defines a method that takes n numbers and does nothing when one
	// of them is not finite.
	def := func(name string, n int, f func(a []float64)) {
		o.Set(name, func(call goja.FunctionCall) goja.Value {
			if a, ok := s.nums(call, name, n); ok {
				f(a)
			}
			return goja.Undefined()
		})
	}
	// prop defines an accessor property backed by get and set.
	prop := func(name string, get func() goja.Value, set func(v goja.Value)) {
		o.DefineAccessorProperty(name, vm.ToValue(func() goja.Value {
			c.ensure()
			return get()
		}), vm.ToValue(func(call goja.FunctionCall) goja.Value {
			c.ensure()
			set(call.Argument(0))
			return goja.Undefined()
		}), goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	colorProp := func(name string, p *color.NRGBA) {
		prop(name, func() goja.Value { return vm.ToValue(canvasColorString(*p)) }, func(v goja.Value) {
			// An invalid color (or a gradient, which is not supported)
			// leaves the style unchanged.
			if col, ok := parseCanvasColor(v.String()); ok {
				*p = col
			}
		})
	}
	// enumProp is a string property that only accepts one of values.
	enumProp := func(name string, p *string, values ...string) {
		prop(name, func() goja.Value { return vm.ToValue(*p) }, func(v goja.Value) {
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
		prop(name, func() goja.Value { return vm.ToValue(*p) }, func(v goja.Value) {
			if f := v.ToFloat(); !math.IsNaN(f) && !math.IsInf(f, 0) && valid(f) {
				*p = f
			}
		})
	}

	// state
	def("save", 0, func([]float64) { c.save() })
	def("restore", 0, func([]float64) { c.restore() })
	o.Set("reset", func() { c.reset() })
	colorProp("fillStyle", &c.st.fill)
	colorProp("strokeStyle", &c.st.stroke)
	numProp("lineWidth", &c.st.lineWidth, func(f float64) bool { return f > 0 })
	numProp("miterLimit", &c.st.miterLimit, func(f float64) bool { return f > 0 })
	numProp("globalAlpha", &c.st.alpha, func(f float64) bool { return f >= 0 && f <= 1 })
	enumProp("lineCap", &c.st.lineCap, "butt", "round", "square")
	enumProp("lineJoin", &c.st.lineJoin, "round", "bevel", "miter")
	enumProp("textAlign", &c.st.textAlign, "start", "end", "left", "right", "center")
	enumProp("textBaseline", &c.st.textBase, "top", "hanging", "middle", "alphabetic", "ideographic", "bottom")
	prop("font", func() goja.Value { return vm.ToValue(c.st.font) }, func(v goja.Value) { c.setFont(v.String()) })

	// transforms
	def("translate", 2, func(a []float64) { c.transform(1, 0, 0, 1, a[0], a[1]) })
	def("scale", 2, func(a []float64) { c.transform(a[0], 0, 0, a[1], 0, 0) })
	def("rotate", 1, func(a []float64) {
		sin, cos := math.Sincos(a[0])
		c.transform(cos, sin, -sin, cos, 0, 0)
	})
	def("transform", 6, func(a []float64) { c.transform(a[0], a[1], a[2], a[3], a[4], a[5]) })
	def("setTransform", 6, func(a []float64) { c.setTransform(a[0], a[1], a[2], a[3], a[4], a[5]) })
	def("resetTransform", 0, func([]float64) { c.setTransform(1, 0, 0, 1, 0, 0) })

	// rectangles
	def("fillRect", 4, func(a []float64) { c.fillRect(a[0], a[1], a[2], a[3]) })
	def("strokeRect", 4, func(a []float64) { c.strokeRect(a[0], a[1], a[2], a[3]) })
	def("clearRect", 4, func(a []float64) { c.clearRect(a[0], a[1], a[2], a[3]) })

	// paths
	def("beginPath", 0, func([]float64) { c.beginPath() })
	def("closePath", 0, func([]float64) { c.closePath() })
	def("moveTo", 2, func(a []float64) { c.moveTo(a[0], a[1]) })
	def("lineTo", 2, func(a []float64) { c.lineTo(a[0], a[1]) })
	def("quadraticCurveTo", 4, func(a []float64) { c.quadraticCurveTo(a[0], a[1], a[2], a[3]) })
	def("bezierCurveTo", 6, func(a []float64) { c.bezierCurveTo(a[0], a[1], a[2], a[3], a[4], a[5]) })
	def("rect", 4, func(a []float64) { c.rect(a[0], a[1], a[2], a[3]) })
	o.Set("arc", func(call goja.FunctionCall) goja.Value {
		a, ok := s.nums(call, "arc", 5)
		if ok {
			if a[2] < 0 {
				panic(s.namedError("IndexSizeError", "Failed to execute 'arc' on 'CanvasRenderingContext2D': The radius provided ("+
					strconv.FormatFloat(a[2], 'f', -1, 64)+") is negative."))
			}
			c.ellipse(a[0], a[1], a[2], a[2], 0, a[3], a[4], call.Argument(5).ToBoolean())
		}
		return goja.Undefined()
	})
	o.Set("ellipse", func(call goja.FunctionCall) goja.Value {
		a, ok := s.nums(call, "ellipse", 7)
		if ok {
			if a[2] < 0 || a[3] < 0 {
				panic(s.namedError("IndexSizeError", "Failed to execute 'ellipse' on 'CanvasRenderingContext2D': The radius provided is negative."))
			}
			c.ellipse(a[0], a[1], a[2], a[3], a[4], a[5], a[6], call.Argument(7).ToBoolean())
		}
		return goja.Undefined()
	})
	o.Set("arcTo", func(call goja.FunctionCall) goja.Value {
		a, ok := s.nums(call, "arcTo", 5)
		if ok {
			if a[4] < 0 {
				panic(s.namedError("IndexSizeError", "Failed to execute 'arcTo' on 'CanvasRenderingContext2D': The radius provided ("+
					strconv.FormatFloat(a[4], 'f', -1, 64)+") is negative."))
			}
			c.arcTo(a[0], a[1], a[2], a[3], a[4])
		}
		return goja.Undefined()
	})
	// The fill rule is always nonzero and Path2D is not supported; say
	// so once instead of silently drawing with the wrong rule.
	fillOrStroke := func(name string, draw func()) {
		o.Set(name, func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) > 0 {
				if rule, ok := call.Argument(0).Export().(string); ok {
					if rule == "evenodd" {
						s.canvasWarn("evenodd fill rule")
					}
				} else {
					s.canvasWarn("Path2D")
				}
			}
			draw()
			return goja.Undefined()
		})
	}
	fillOrStroke("fill", c.fill)
	fillOrStroke("stroke", c.stroke)

	// text
	textMethod := func(name string, draw func(str string, x, y, maxWidth float64)) {
		o.Set(name, func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) < 3 {
				panic(vm.NewTypeError("Failed to execute '" + name + "' on 'CanvasRenderingContext2D': 3 arguments required, but only " +
					strconv.Itoa(len(call.Arguments)) + " present."))
			}
			x, y := call.Argument(1).ToFloat(), call.Argument(2).ToFloat()
			if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
				return goja.Undefined()
			}
			maxWidth := 0.0 // no limit
			if len(call.Arguments) > 3 {
				if maxWidth = call.Argument(3).ToFloat(); math.IsNaN(maxWidth) || maxWidth <= 0 {
					return goja.Undefined()
				}
			}
			draw(call.Argument(0).String(), x, y, maxWidth)
			return goja.Undefined()
		})
	}
	textMethod("fillText", c.fillText)
	textMethod("strokeText", c.strokeText)
	o.Set("measureText", func(call goja.FunctionCall) goja.Value {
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
		return m
	})

	// images and pixels
	o.Set("drawImage", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 3 {
			panic(vm.NewTypeError("Failed to execute 'drawImage' on 'CanvasRenderingContext2D': 3 arguments required, but only " +
				strconv.Itoa(len(call.Arguments)) + " present."))
		}
		src := s.canvasSource(call.Argument(0))
		nargs := len(call.Arguments) - 1
		if nargs != 2 && nargs != 4 && nargs != 8 {
			panic(vm.NewTypeError("Failed to execute 'drawImage' on 'CanvasRenderingContext2D': Valid arities are: [3, 5, 9], but " +
				strconv.Itoa(len(call.Arguments)) + " arguments provided."))
		}
		a := make([]float64, nargs)
		for i := range a {
			a[i] = call.Arguments[i+1].ToFloat()
			if math.IsNaN(a[i]) || math.IsInf(a[i], 0) {
				return goja.Undefined()
			}
		}
		if src == nil {
			return goja.Undefined() // an image that is not loaded draws nothing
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
		return goja.Undefined()
	})
	o.Set("createImageData", func(call goja.FunctionCall) goja.Value {
		var w, h int
		if len(call.Arguments) == 1 {
			src, ok := call.Argument(0).(*goja.Object)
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
	o.Set("getImageData", func(call goja.FunctionCall) goja.Value {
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
	o.Set("putImageData", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) != 3 && len(call.Arguments) != 7 {
			panic(vm.NewTypeError("Failed to execute 'putImageData' on 'CanvasRenderingContext2D': Valid arities are: [3, 7], but " +
				strconv.Itoa(len(call.Arguments)) + " arguments provided."))
		}
		src, ok := call.Argument(0).(*goja.Object)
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
		return goja.Undefined()
	})

	// Stage 2 and later. Nothing here draws something wrong without a
	// word: features that only add an effect are ignored with a console
	// warning, and those that must return an object throw.
	for _, name := range []string{"clip", "setLineDash"} {
		o.Set(name, func() { s.canvasWarn(name) })
	}
	for _, name := range []string{"isPointInPath", "isPointInStroke"} {
		o.Set(name, func() bool {
			s.canvasWarn(name)
			return false
		})
	}
	o.Set("getLineDash", func() goja.Value { return vm.NewArray() })
	for _, name := range []string{"createLinearGradient", "createRadialGradient", "createConicGradient", "createPattern", "roundRect", "getTransform"} {
		o.Set(name, func() {
			panic(s.namedError("NotSupportedError", "CanvasRenderingContext2D."+name+" is not supported"))
		})
	}
	// Properties with no effect yet keep what is assigned to them.
	o.Set("globalCompositeOperation", "source-over")
	o.Set("imageSmoothingEnabled", true)
	o.Set("imageSmoothingQuality", "low")
	o.Set("lineDashOffset", 0)
	o.Set("shadowBlur", 0)
	o.Set("shadowColor", "rgba(0, 0, 0, 0)")
	o.Set("shadowOffsetX", 0)
	o.Set("shadowOffsetY", 0)
	return o
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// newClampedArray makes a zeroed Uint8ClampedArray of n bytes.
func (s *gojaSession) newClampedArray(n int) *goja.Object {
	arr, err := s.vm.New(s.vm.Get("Uint8ClampedArray"), s.vm.ToValue(n))
	if err != nil {
		panic(s.vm.NewGoError(err))
	}
	return arr
}

// checkImageDataSize throws unless w x h is a usable ImageData size.
func (s *gojaSession) checkImageDataSize(w, h int) {
	if w <= 0 || h <= 0 {
		panic(s.namedError("IndexSizeError", "The source width and height must be nonzero."))
	}
	if w > maxCanvasPixels || h > maxCanvasPixels || w*h > maxCanvasPixels {
		panic(s.namedError("IndexSizeError", "The requested image data is too large."))
	}
}

// defineImageData gives o the read-only members of an ImageData.
func (s *gojaSession) defineImageData(o *goja.Object, w, h int, data *goja.Object) {
	vm := s.vm
	o.DefineDataProperty("width", vm.ToValue(w), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
	o.DefineDataProperty("height", vm.ToValue(h), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
	o.DefineDataProperty("data", data, goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
	o.DefineDataProperty("colorSpace", vm.ToValue("srgb"), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
}

// newImageData makes an ImageData of w x h pixels, transparent black, or
// filled by fill (which gets the pixel bytes).
func (s *gojaSession) newImageData(w, h int, fill func(buf []byte)) goja.Value {
	s.checkImageDataSize(w, h)
	arr := s.newClampedArray(w * h * 4)
	if fill != nil {
		if buf, off, length, ok := viewBytes(arr); ok {
			fill(buf[off : off+length])
		}
	}
	o := s.vm.NewObject()
	o.SetPrototype(s.imgDataProto)
	s.defineImageData(o, w, h, arr)
	return o
}

// initImageData is the body of the ImageData constructor: new
// ImageData(width, height) or new ImageData(data, width[, height]).
func (s *gojaSession) initImageData(this *goja.Object, a, b, c goja.Value) {
	vm := s.vm
	if this == nil {
		panic(vm.NewTypeError("Failed to construct 'ImageData': Please use the 'new' operator."))
	}
	if ao, ok := a.(*goja.Object); ok {
		_, _, length, isView := viewBytes(ao)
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
		if !goja.IsUndefined(c) && int(c.ToInteger()) != h {
			panic(s.namedError("IndexSizeError", "The input data length is not equal to (4 * width * height)."))
		}
		s.defineImageData(this, w, h, ao)
		return
	}
	w, h := int(a.ToInteger()), int(b.ToInteger())
	s.checkImageDataSize(w, h)
	s.defineImageData(this, w, h, s.newClampedArray(w*h*4))
}

// canvasSource resolves the first argument of drawImage to a bitmap: an
// <img> element (a data: URI or a local file) or a <canvas> element. A nil
// result means an image that could not be loaded.
func (s *gojaSession) canvasSource(v goja.Value) *image.RGBA {
	n := s.b.nodeOf(v)
	if n != nil {
		switch n.Tag {
		case "canvas":
			cv := s.canvasOf(n)
			cv.ensure()
			if cv.img.Bounds().Empty() {
				panic(s.namedError("InvalidStateError", "The image argument is a canvas element with a width or height of 0."))
			}
			return cv.img
		case "img":
			return s.loadCanvasImage(n)
		}
	}
	panic(s.vm.NewTypeError("Failed to execute 'drawImage' on 'CanvasRenderingContext2D': The provided value is not of type '(CSSImageValue or HTMLImageElement or SVGImageElement or HTMLVideoElement or HTMLCanvasElement or ImageBitmap or OffscreenCanvas or VideoFrame)'."))
}

// loadCanvasImage decodes the image an <img> element points at, caching
// the result (a failure too) by src.
func (s *gojaSession) loadCanvasImage(n *dom.Node) *image.RGBA {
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

func (s *gojaSession) decodeCanvasImage(src string) *image.RGBA {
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
