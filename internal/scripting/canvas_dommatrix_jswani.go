//go:build asagao_js

package scripting

import (
	"math"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"
)

// domMatrix is a 4x4 column-major matrix backing DOMMatrix.
// Indices:
//
//	0:m11(a)  4:m21(c)  8:m31   12:m41(e)
//	1:m12(b)  5:m22(d)  9:m32   13:m42(f)
//	2:m13     6:m23    10:m33   14:m43
//	3:m14     7:m24    11:m34   15:m44
type domMatrix struct {
	m    [16]float64
	is2D bool
}

var identity4x4 = [16]float64{
	1, 0, 0, 0,
	0, 1, 0, 0,
	0, 0, 1, 0,
	0, 0, 0, 1,
}

func domMatrixFrom2D(tf matrix) *domMatrix {
	m := identity4x4
	m[0], m[1] = tf.a, tf.b
	m[4], m[5] = tf.c, tf.d
	m[12], m[13] = tf.e, tf.f
	return &domMatrix{m: m, is2D: true}
}

func (dm *domMatrix) clone() *domMatrix {
	cp := *dm
	return &cp
}

func (dm *domMatrix) isIdentity() bool {
	return dm.m == identity4x4
}

func (dm *domMatrix) check2D() bool {
	return dm.m[2] == 0 && dm.m[3] == 0 &&
		dm.m[6] == 0 && dm.m[7] == 0 &&
		dm.m[8] == 0 && dm.m[9] == 0 && dm.m[10] == 1 && dm.m[11] == 0 &&
		dm.m[14] == 0 && dm.m[15] == 1
}

func (dm *domMatrix) mul(o [16]float64) [16]float64 {
	var r [16]float64
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			var sum float64
			for k := 0; k < 4; k++ {
				sum += dm.m[k*4+row] * o[col*4+k]
			}
			r[col*4+row] = sum
		}
	}
	return r
}

func (dm *domMatrix) multiplySelf(o *domMatrix) {
	dm.m = dm.mul(o.m)
	dm.is2D = dm.is2D && o.is2D
}

func (dm *domMatrix) preMultiplySelf(o *domMatrix) {
	dm.m = o.mul(dm.m)
	dm.is2D = dm.is2D && o.is2D
}

func (dm *domMatrix) translateSelf(tx, ty, tz float64) {
	t := identity4x4
	t[12], t[13], t[14] = tx, ty, tz
	dm.m = dm.mul(t)
	if tz != 0 {
		dm.is2D = false
	}
}

func (dm *domMatrix) scaleSelf(sx, sy, sz, ox, oy, oz float64) {
	if ox != 0 || oy != 0 || oz != 0 {
		dm.translateSelf(ox, oy, oz)
	}
	sc := identity4x4
	sc[0], sc[5], sc[10] = sx, sy, sz
	dm.m = dm.mul(sc)
	if sz != 1 || oz != 0 {
		dm.is2D = false
	}
	if ox != 0 || oy != 0 || oz != 0 {
		dm.translateSelf(-ox, -oy, -oz)
	}
}

func (dm *domMatrix) rotateZSelf(deg float64) {
	rad := deg * math.Pi / 180
	sin, cos := math.Sincos(rad)
	r := identity4x4
	r[0], r[1], r[4], r[5] = cos, sin, -sin, cos
	dm.m = dm.mul(r)
}

func (dm *domMatrix) rotate3DSelf(rx, ry, rz float64) {
	if rx == 0 && ry == 0 {
		dm.rotateZSelf(rz)
		return
	}
	dm.is2D = false
	if rz != 0 {
		dm.rotateZSelf(rz)
	}
	if ry != 0 {
		rad := ry * math.Pi / 180
		sin, cos := math.Sincos(rad)
		r := identity4x4
		r[0], r[2], r[8], r[10] = cos, -sin, sin, cos
		dm.m = dm.mul(r)
	}
	if rx != 0 {
		rad := rx * math.Pi / 180
		sin, cos := math.Sincos(rad)
		r := identity4x4
		r[5], r[6], r[9], r[10] = cos, sin, -sin, cos
		dm.m = dm.mul(r)
	}
}

func (dm *domMatrix) skewXSelf(deg float64) {
	t := math.Tan(deg * math.Pi / 180)
	sk := identity4x4
	sk[4] = t
	dm.m = dm.mul(sk)
}

func (dm *domMatrix) skewYSelf(deg float64) {
	t := math.Tan(deg * math.Pi / 180)
	sk := identity4x4
	sk[1] = t
	dm.m = dm.mul(sk)
}

func (dm *domMatrix) invertSelf() {
	if dm.is2D {
		m2 := matrix{dm.m[0], dm.m[1], dm.m[4], dm.m[5], dm.m[12], dm.m[13]}
		inv, ok := m2.invert()
		if !ok {
			for i := range dm.m {
				dm.m[i] = math.NaN()
			}
			dm.is2D = false
			return
		}
		dm.m = identity4x4
		dm.m[0], dm.m[1] = inv.a, inv.b
		dm.m[4], dm.m[5] = inv.c, inv.d
		dm.m[12], dm.m[13] = inv.e, inv.f
		return
	}
	// General 4x4 inversion via adjugate.
	m := dm.m
	var inv [16]float64
	inv[0] = m[5]*m[10]*m[15] - m[5]*m[11]*m[14] - m[9]*m[6]*m[15] + m[9]*m[7]*m[14] + m[13]*m[6]*m[11] - m[13]*m[7]*m[10]
	inv[4] = -m[4]*m[10]*m[15] + m[4]*m[11]*m[14] + m[8]*m[6]*m[15] - m[8]*m[7]*m[14] - m[12]*m[6]*m[11] + m[12]*m[7]*m[10]
	inv[8] = m[4]*m[9]*m[15] - m[4]*m[11]*m[13] - m[8]*m[5]*m[15] + m[8]*m[7]*m[13] + m[12]*m[5]*m[11] - m[12]*m[7]*m[9]
	inv[12] = -m[4]*m[9]*m[14] + m[4]*m[10]*m[13] + m[8]*m[5]*m[14] - m[8]*m[6]*m[13] - m[12]*m[5]*m[10] + m[12]*m[6]*m[9]
	inv[1] = -m[1]*m[10]*m[15] + m[1]*m[11]*m[14] + m[9]*m[2]*m[15] - m[9]*m[3]*m[14] - m[13]*m[2]*m[11] + m[13]*m[3]*m[10]
	inv[5] = m[0]*m[10]*m[15] - m[0]*m[11]*m[14] - m[8]*m[2]*m[15] + m[8]*m[3]*m[14] + m[12]*m[2]*m[11] - m[12]*m[3]*m[10]
	inv[9] = -m[0]*m[9]*m[15] + m[0]*m[11]*m[13] + m[8]*m[1]*m[15] - m[8]*m[3]*m[13] - m[12]*m[1]*m[11] + m[12]*m[3]*m[9]
	inv[13] = m[0]*m[9]*m[14] - m[0]*m[10]*m[13] - m[8]*m[1]*m[14] + m[8]*m[2]*m[13] + m[12]*m[1]*m[10] - m[12]*m[2]*m[9]
	inv[2] = m[1]*m[6]*m[15] - m[1]*m[7]*m[14] - m[5]*m[2]*m[15] + m[5]*m[3]*m[14] + m[13]*m[2]*m[7] - m[13]*m[3]*m[6]
	inv[6] = -m[0]*m[6]*m[15] + m[0]*m[7]*m[14] + m[4]*m[2]*m[15] - m[4]*m[3]*m[14] - m[12]*m[2]*m[7] + m[12]*m[3]*m[6]
	inv[10] = m[0]*m[5]*m[15] - m[0]*m[7]*m[13] - m[4]*m[1]*m[15] + m[4]*m[3]*m[13] + m[12]*m[1]*m[7] - m[12]*m[3]*m[5]
	inv[14] = -m[0]*m[5]*m[14] + m[0]*m[6]*m[13] + m[4]*m[1]*m[14] - m[4]*m[2]*m[13] - m[12]*m[1]*m[6] + m[12]*m[2]*m[5]
	inv[3] = -m[1]*m[6]*m[11] + m[1]*m[7]*m[10] + m[5]*m[2]*m[11] - m[5]*m[3]*m[10] - m[9]*m[2]*m[7] + m[9]*m[3]*m[6]
	inv[7] = m[0]*m[6]*m[11] - m[0]*m[7]*m[10] - m[4]*m[2]*m[11] + m[4]*m[3]*m[10] + m[8]*m[2]*m[7] - m[8]*m[3]*m[6]
	inv[11] = -m[0]*m[5]*m[11] + m[0]*m[7]*m[9] + m[4]*m[1]*m[11] - m[4]*m[3]*m[9] - m[8]*m[1]*m[7] + m[8]*m[3]*m[5]
	inv[15] = m[0]*m[5]*m[10] - m[0]*m[6]*m[9] - m[4]*m[1]*m[10] + m[4]*m[2]*m[9] + m[8]*m[1]*m[6] - m[8]*m[2]*m[5]

	det := m[0]*inv[0] + m[1]*inv[4] + m[2]*inv[8] + m[3]*inv[12]
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		for i := range dm.m {
			dm.m[i] = math.NaN()
		}
		return
	}
	for i := range inv {
		dm.m[i] = inv[i] / det
	}
}

func (dm *domMatrix) transformPoint(x, y, z, w float64) (rx, ry, rz, rw float64) {
	m := dm.m
	rx = m[0]*x + m[4]*y + m[8]*z + m[12]*w
	ry = m[1]*x + m[5]*y + m[9]*z + m[13]*w
	rz = m[2]*x + m[6]*y + m[10]*z + m[14]*w
	rw = m[3]*x + m[7]*y + m[11]*z + m[15]*w
	return
}

func (dm *domMatrix) string() string {
	fmtNum := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	if dm.is2D {
		return "matrix(" + strings.Join([]string{
			fmtNum(dm.m[0]), fmtNum(dm.m[1]), fmtNum(dm.m[4]),
			fmtNum(dm.m[5]), fmtNum(dm.m[12]), fmtNum(dm.m[13]),
		}, ", ") + ")"
	}
	parts := make([]string, 16)
	for i, v := range dm.m {
		parts[i] = fmtNum(v)
	}
	return "matrix3d(" + strings.Join(parts, ", ") + ")"
}

// parseTransformList parses a CSS transform string into a domMatrix.
func parseTransformList(s string) (*domMatrix, bool) {
	dm := &domMatrix{m: identity4x4, is2D: true}
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return dm, true
	}
	for s != "" {
		open := strings.IndexByte(s, '(')
		close := strings.IndexByte(s, ')')
		if open <= 0 || close < open {
			return nil, false
		}
		fn := strings.ToLower(strings.TrimSpace(s[:open]))
		argStr := s[open+1 : close]
		s = strings.TrimSpace(s[close+1:])
		var args []float64
		for _, part := range strings.Split(argStr, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			// Strip px/deg/rad units if present.
			mult := 1.0
			switch {
			case strings.HasSuffix(part, "px"):
				part = strings.TrimSuffix(part, "px")
			case strings.HasSuffix(part, "deg"):
				part = strings.TrimSuffix(part, "deg")
			case strings.HasSuffix(part, "rad"):
				part = strings.TrimSuffix(part, "rad")
				mult = 180 / math.Pi
			case strings.HasSuffix(part, "turn"):
				part = strings.TrimSuffix(part, "turn")
				mult = 360
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil {
				return nil, false
			}
			args = append(args, v*mult)
		}
		switch fn {
		case "matrix":
			if len(args) != 6 {
				return nil, false
			}
			o := domMatrixFrom2D(matrix{args[0], args[1], args[2], args[3], args[4], args[5]})
			dm.multiplySelf(o)
		case "matrix3d":
			if len(args) != 16 {
				return nil, false
			}
			var arr [16]float64
			copy(arr[:], args)
			o := &domMatrix{m: arr}
			o.is2D = o.check2D()
			dm.multiplySelf(o)
		case "translate":
			if len(args) < 1 || len(args) > 2 {
				return nil, false
			}
			ty := 0.0
			if len(args) == 2 {
				ty = args[1]
			}
			dm.translateSelf(args[0], ty, 0)
		case "translatex":
			if len(args) != 1 {
				return nil, false
			}
			dm.translateSelf(args[0], 0, 0)
		case "translatey":
			if len(args) != 1 {
				return nil, false
			}
			dm.translateSelf(0, args[0], 0)
		case "translate3d":
			if len(args) != 3 {
				return nil, false
			}
			dm.translateSelf(args[0], args[1], args[2])
		case "scale":
			if len(args) < 1 || len(args) > 2 {
				return nil, false
			}
			sy := args[0]
			if len(args) == 2 {
				sy = args[1]
			}
			dm.scaleSelf(args[0], sy, 1, 0, 0, 0)
		case "scalex":
			if len(args) != 1 {
				return nil, false
			}
			dm.scaleSelf(args[0], 1, 1, 0, 0, 0)
		case "scaley":
			if len(args) != 1 {
				return nil, false
			}
			dm.scaleSelf(1, args[0], 1, 0, 0, 0)
		case "rotate":
			if len(args) != 1 {
				return nil, false
			}
			dm.rotateZSelf(args[0])
		case "skewx":
			if len(args) != 1 {
				return nil, false
			}
			dm.skewXSelf(args[0])
		case "skewy":
			if len(args) != 1 {
				return nil, false
			}
			dm.skewYSelf(args[0])
		default:
			return nil, false
		}
	}
	return dm, true
}

func (s *jswaniSession) newDOMMatrixObject(dm *domMatrix) *jswani.Object {
	o := s.vm.NewObject()
	o.SetPrototype(s.domMatrixProto)
	s.setHandle(o, dm)
	return o
}

func (s *jswaniSession) newDOMMatrix(tf matrix) jswani.Value {
	return s.newDOMMatrixObject(domMatrixFrom2D(tf)).Val()
}

func (s *jswaniSession) domMatrixFromInit(v jswani.Value) *domMatrix {
	if v.IsZero() || jswani.IsUndefined(v) {
		return &domMatrix{m: identity4x4, is2D: true}
	}
	if dm, ok := s.handleOf(v).(*domMatrix); ok {
		return dm.clone()
	}
	if str, ok := v.Export().(string); ok {
		dm, ok := parseTransformList(str)
		if !ok {
			panic(s.namedError("SyntaxError", "Failed to construct 'DOMMatrix': Invalid transform string."))
		}
		return dm
	}
	o, isObj := v.AsObject()
	if !isObj {
		panic(s.vm.NewTypeError("Failed to construct 'DOMMatrix': The provided value is not an object or string."))
	}
	if lv := o.Get("length"); !lv.IsZero() && !jswani.IsUndefined(lv) {
		n := lv.ToInteger()
		if n != 6 && n != 16 {
			panic(s.vm.NewTypeError("Failed to construct 'DOMMatrix': Sequence must contain 6 or 16 elements."))
		}
		vals := make([]float64, n)
		for i := range vals {
			item := o.Get(strconv.Itoa(i))
			if item.IsZero() {
				item = jswani.Undefined()
			}
			vals[i] = item.ToFloat()
		}
		if n == 6 {
			return domMatrixFrom2D(matrix{vals[0], vals[1], vals[2], vals[3], vals[4], vals[5]})
		}
		var arr [16]float64
		copy(arr[:], vals)
		dm := &domMatrix{m: arr}
		dm.is2D = dm.check2D()
		return dm
	}
	dm := &domMatrix{m: identity4x4, is2D: true}
	readOpt := func(idx int, names ...string) {
		for _, name := range names {
			if pv := o.Get(name); !pv.IsZero() && !jswani.IsUndefined(pv) {
				dm.m[idx] = pv.ToFloat()
				return
			}
		}
	}
	readOpt(0, "a", "m11")
	readOpt(1, "b", "m12")
	readOpt(4, "c", "m21")
	readOpt(5, "d", "m22")
	readOpt(12, "e", "m41")
	readOpt(13, "f", "m42")
	for idx, name := range map[int]string{
		2: "m13", 3: "m14", 6: "m23", 7: "m24",
		8: "m31", 9: "m32", 10: "m33", 11: "m34",
		14: "m43", 15: "m44",
	} {
		readOpt(idx, name)
	}
	dm.is2D = dm.check2D()
	if pv := o.Get("is2D"); !pv.IsZero() && !jswani.IsUndefined(pv) && !pv.ToBoolean() {
		dm.is2D = false
	}
	return dm
}

func (s *jswaniSession) installDOMMatrix() {
	vm := s.vm
	ctor := s.constructible("DOMMatrix", func(this *jswani.Object, argc int, a, _ jswani.Value) {
		var dm *domMatrix
		if argc == 0 || jswani.IsUndefined(a) {
			dm = &domMatrix{m: identity4x4, is2D: true}
		} else {
			dm = s.domMatrixFromInit(a)
		}
		s.setHandle(this, dm)
	})
	proto := mustObject(ctor.Get("prototype"))
	s.domMatrixProto = proto

	matrixOf := func(call jswani.FunctionCall) *domMatrix {
		dm, _ := s.handleOf(call.This).(*domMatrix)
		if dm == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		return dm
	}

	// Component accessors (2D aliases + all 16 m11..m44).
	compIdx := map[string]int{
		"a": 0, "m11": 0, "b": 1, "m12": 1, "m13": 2, "m14": 3,
		"c": 4, "m21": 4, "d": 5, "m22": 5, "m23": 6, "m24": 7,
		"m31": 8, "m32": 9, "m33": 10, "m34": 11,
		"e": 12, "m41": 12, "f": 13, "m42": 13, "m43": 14, "m44": 15,
	}
	is3DIdx := map[int]bool{2: true, 3: true, 6: true, 7: true, 8: true, 9: true, 10: true, 11: true, 14: true, 15: true}
	for name, idx := range compIdx {
		n, i := name, idx
		proto.DefineAccessorProperty(n, vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			return vm.ToValue(matrixOf(call).m[i])
		}), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			dm := matrixOf(call)
			v := call.Argument(0).ToFloat()
			dm.m[i] = v
			if is3DIdx[i] {
				if !dm.check2D() {
					dm.is2D = false
				}
			}
			return jswani.Undefined()
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	proto.DefineAccessorProperty("is2D", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		return vm.ToValue(matrixOf(call).is2D)
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	proto.DefineAccessorProperty("isIdentity", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		return vm.ToValue(matrixOf(call).isIdentity())
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	optFloat := func(call jswani.FunctionCall, idx int, def float64) float64 {
		if idx < len(call.Arguments) && !jswani.IsUndefined(call.Arguments[idx]) {
			return call.Arguments[idx].ToFloat()
		}
		return def
	}

	// Self-mutating and immutable transform methods.
	defPair := func(selfName, immName string, fn func(dm *domMatrix, call jswani.FunctionCall)) {
		proto.Set(selfName, func(call jswani.FunctionCall) jswani.Value {
			dm := matrixOf(call)
			fn(dm, call)
			return call.This
		})
		proto.Set(immName, func(call jswani.FunctionCall) jswani.Value {
			dm := matrixOf(call).clone()
			fn(dm, call)
			return s.newDOMMatrixObject(dm).Val()
		})
	}

	defPair("translateSelf", "translate", func(dm *domMatrix, call jswani.FunctionCall) {
		dm.translateSelf(optFloat(call, 0, 0), optFloat(call, 1, 0), optFloat(call, 2, 0))
	})
	defPair("scaleSelf", "scale", func(dm *domMatrix, call jswani.FunctionCall) {
		sx := optFloat(call, 0, 1)
		sy := optFloat(call, 1, sx)
		sz := optFloat(call, 2, 1)
		ox := optFloat(call, 3, 0)
		oy := optFloat(call, 4, 0)
		oz := optFloat(call, 5, 0)
		dm.scaleSelf(sx, sy, sz, ox, oy, oz)
	})
	proto.Set("scaleNonUniform", func(call jswani.FunctionCall) jswani.Value {
		dm := matrixOf(call).clone()
		dm.scaleSelf(optFloat(call, 0, 1), optFloat(call, 1, 1), 1, 0, 0, 0)
		return s.newDOMMatrixObject(dm).Val()
	})
	defPair("rotateSelf", "rotate", func(dm *domMatrix, call jswani.FunctionCall) {
		rx := optFloat(call, 0, 0)
		if len(call.Arguments) <= 1 || (jswani.IsUndefined(call.Argument(1)) && jswani.IsUndefined(call.Argument(2))) {
			dm.rotateZSelf(rx)
			return
		}
		dm.rotate3DSelf(rx, optFloat(call, 1, 0), optFloat(call, 2, 0))
	})
	defPair("rotateFromVectorSelf", "rotateFromVector", func(dm *domMatrix, call jswani.FunctionCall) {
		x, y := optFloat(call, 0, 0), optFloat(call, 1, 0)
		if x != 0 || y != 0 {
			dm.rotateZSelf(math.Atan2(y, x) * 180 / math.Pi)
		}
	})
	defPair("flipXSelf", "flipX", func(dm *domMatrix, _ jswani.FunctionCall) {
		dm.scaleSelf(-1, 1, 1, 0, 0, 0)
	})
	defPair("flipYSelf", "flipY", func(dm *domMatrix, _ jswani.FunctionCall) {
		dm.scaleSelf(1, -1, 1, 0, 0, 0)
	})
	defPair("skewXSelf", "skewX", func(dm *domMatrix, call jswani.FunctionCall) {
		dm.skewXSelf(optFloat(call, 0, 0))
	})
	defPair("skewYSelf", "skewY", func(dm *domMatrix, call jswani.FunctionCall) {
		dm.skewYSelf(optFloat(call, 0, 0))
	})
	defPair("multiplySelf", "multiply", func(dm *domMatrix, call jswani.FunctionCall) {
		dm.multiplySelf(s.domMatrixFromInit(call.Argument(0)))
	})
	proto.Set("preMultiplySelf", func(call jswani.FunctionCall) jswani.Value {
		dm := matrixOf(call)
		dm.preMultiplySelf(s.domMatrixFromInit(call.Argument(0)))
		return call.This
	})
	defPair("invertSelf", "inverse", func(dm *domMatrix, _ jswani.FunctionCall) {
		dm.invertSelf()
	})
	proto.Set("setMatrixValue", func(call jswani.FunctionCall) jswani.Value {
		dm := matrixOf(call)
		parsed, ok := parseTransformList(call.Argument(0).String())
		if !ok {
			panic(s.namedError("SyntaxError", "Failed to execute 'setMatrixValue' on 'DOMMatrix': Invalid transform string."))
		}
		*dm = *parsed
		return call.This
	})
	proto.Set("transformPoint", func(call jswani.FunctionCall) jswani.Value {
		dm := matrixOf(call)
		x, y, z, w := 0.0, 0.0, 0.0, 1.0
		if pt, ok := call.Argument(0).AsObject(); ok {
			readP := func(name string, dst *float64) {
				if v := pt.Get(name); !v.IsZero() && !jswani.IsUndefined(v) {
					*dst = v.ToFloat()
				}
			}
			readP("x", &x)
			readP("y", &y)
			readP("z", &z)
			readP("w", &w)
		}
		rx, ry, rz, rw := dm.transformPoint(x, y, z, w)
		r := vm.NewObject()
		r.Set("x", rx)
		r.Set("y", ry)
		r.Set("z", rz)
		r.Set("w", rw)
		return r.Val()
	})
	proto.Set("toFloat64Array", func(call jswani.FunctionCall) jswani.Value {
		dm := matrixOf(call)
		arr, err := vm.New(vm.Get("Float64Array"), vm.ToValue(16))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		for i, v := range dm.m {
			arr.Set(strconv.Itoa(i), v)
		}
		return arr.Val()
	})
	proto.Set("toFloat32Array", func(call jswani.FunctionCall) jswani.Value {
		dm := matrixOf(call)
		arr, err := vm.New(vm.Get("Float32Array"), vm.ToValue(16))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		for i, v := range dm.m {
			arr.Set(strconv.Itoa(i), float32(v))
		}
		return arr.Val()
	})
	proto.Set("toString", func(call jswani.FunctionCall) jswani.Value {
		return vm.ToValue(matrixOf(call).string())
	})

	// Static constructors.
	ctor.Set("fromMatrix", func(call jswani.FunctionCall) jswani.Value {
		return s.newDOMMatrixObject(s.domMatrixFromInit(call.Argument(0))).Val()
	})
	ctor.Set("fromFloat64Array", func(call jswani.FunctionCall) jswani.Value {
		return s.newDOMMatrixObject(s.domMatrixFromInit(call.Argument(0))).Val()
	})
	ctor.Set("fromFloat32Array", func(call jswani.FunctionCall) jswani.Value {
		return s.newDOMMatrixObject(s.domMatrixFromInit(call.Argument(0))).Val()
	})
}
