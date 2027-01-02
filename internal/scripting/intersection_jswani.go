//go:build asagao_js

package scripting

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// IntersectionObserver (Issue #374). Yahoo's lower modules — and
// lazy-rendering code on many other pages — never appear when the
// constructor is missing or never fires, so this implements the
// core of the API: observe / unobserve / disconnect / takeRecords
// with root, rootMargin and threshold options. Entries are computed
// from the layout geometry the host installs (Session.SetGeometry)
// and delivered batched at a microtask checkpoint through the
// session's own queue, following the MutationObserver delivery
// pattern (Issue #391).
//
// Simplifications against the spec:
//   - The headless renderer installs no geometry provider. There,
//     a connected target is reported as fully intersecting with
//     ratio 1 and the root bounds as its rects: a static render has
//     no scrolling, so "will intersect eventually" is the honest
//     answer, and it is what lets lazy modules render headlessly.
//   - With geometry, coordinates are the layout's document space
//     and the null-root bounds are the viewport at the document
//     origin; live scroll tracking is not wired, so re-evaluation
//     happens on observe, after mutation deliveries, and on
//     viewport changes — not on scroll.
//   - Entry time is the session's performance clock.

// ioStateSym keys the observer state of an IntersectionObserver
// object. The symbol is never exposed to scripts.
var ioStateSym = jswani.NewSymbol("asagao.intersectionObserver")

// ioEntrySym keys the field values of an IntersectionObserverEntry
// object. The symbol is never exposed to scripts.
var ioEntrySym = jswani.NewSymbol("asagao.intersectionObserverEntry")

// intersectionEntryData holds the seven attributes of one
// IntersectionObserverEntry as JS values, read back by the
// prototype getters installed with the entry constructor.
type intersectionEntryData struct {
	target             jswani.Value
	isIntersecting     jswani.Value
	intersectionRatio  jswani.Value
	boundingClientRect jswani.Value
	rootBounds         jswani.Value
	intersectionRect   jswani.Value
	time               jswani.Value
}

type intersectionMargin struct {
	value float64
	unit  string // "px" or "%"
}

// intersectionRect is an axis-aligned rect in the layout's
// coordinate space (or the headless root-bounds space).
type intersectionRect struct {
	x, y, width, height float64
}

func (r intersectionRect) right() float64  { return r.x + r.width }
func (r intersectionRect) bottom() float64 { return r.y + r.height }

type intersectionState struct {
	thresholdIndex int
	isIntersecting bool
	reported       bool
}

type intersectionEntry struct {
	target             *dom.Node
	isIntersecting     bool
	intersectionRatio  float64
	boundingClientRect intersectionRect
	rootBounds         intersectionRect
	intersectionRect   intersectionRect
	time               float64
}

type intersectionObserver struct {
	callback   jswani.Callable
	obj        *jswani.Object
	root       *dom.Node
	rootMargin [4]intersectionMargin // top, right, bottom, left
	thresholds []float64

	targets map[*dom.Node]intersectionState
	// order lists targets in observe() order; evaluation and
	// delivery follow it so entries are deterministic.
	order   []*dom.Node
	pending []intersectionEntry

	// scheduled is true while a delivery microtask is queued;
	// evaluationScheduled does the same for the post-observe
	// evaluation, so one checkpoint evaluates at most once.
	scheduled           bool
	evaluationScheduled bool
}

func (s *jswaniSession) installIntersectionObserver() {
	vm := s.vm
	proto := vm.NewObject()
	_ = proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("IntersectionObserver"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.ioProto = proto
	s.installIntersectionObserverEntry()

	stateOf := func(v jswani.Value) *intersectionObserver {
		if o, ok := v.AsObject(); ok && o != nil {
			if sv := o.GetSymbol(ioStateSym); !sv.IsZero() {
				if ob, ok := sv.Export().(*intersectionObserver); ok {
					return ob
				}
			}
		}
		panic(vm.NewTypeError("Illegal invocation"))
	}
	method := func(name string, f func(jswani.FunctionCall, *intersectionObserver) jswani.Value) {
		_ = proto.Set(name, func(call jswani.FunctionCall) jswani.Value {
			return f(call, stateOf(call.This))
		})
	}

	method("observe", func(call jswani.FunctionCall, ob *intersectionObserver) jswani.Value {
		target := s.mutationTarget(call.Argument(0))
		if target == nil {
			panic(vm.NewTypeError("IntersectionObserver.observe: target is not an Element"))
		}
		if _, ok := ob.targets[target]; !ok {
			ob.targets[target] = intersectionState{}
			ob.order = append(ob.order, target)
		}
		if !ob.registeredIn(s) {
			s.ioObservers = append(s.ioObservers, ob)
		}
		s.queueIntersectionEvaluation(ob)
		return jswani.Undefined()
	})
	method("unobserve", func(call jswani.FunctionCall, ob *intersectionObserver) jswani.Value {
		target := s.mutationTarget(call.Argument(0))
		if target == nil {
			panic(vm.NewTypeError("IntersectionObserver.unobserve: target is not an Element"))
		}
		delete(ob.targets, target)
		for i, t := range ob.order {
			if t == target {
				ob.order = append(ob.order[:i], ob.order[i+1:]...)
				break
			}
		}
		if len(ob.targets) == 0 {
			// Nothing left to evaluate: drop the session
			// registration so the observer (and its callback
			// closure) is not retained for the page's life.
			s.unregisterIntersectionObserver(ob)
		}
		return jswani.Undefined()
	})
	method("disconnect", func(call jswani.FunctionCall, ob *intersectionObserver) jswani.Value {
		ob.targets = make(map[*dom.Node]intersectionState)
		ob.order = nil
		ob.pending = nil
		s.unregisterIntersectionObserver(ob)
		return jswani.Undefined()
	})
	method("takeRecords", func(call jswani.FunctionCall, ob *intersectionObserver) jswani.Value {
		entries := s.intersectionEntryArray(ob.pending)
		ob.pending = nil
		return entries
	})

	ctor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		callback, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("IntersectionObserver: callback is not a function"))
		}
		root, margins, thresholds := s.intersectionOptions(call.Argument(1))
		o := call.This
		ob := &intersectionObserver{
			callback:   callback,
			obj:        o,
			root:       root,
			rootMargin: margins,
			thresholds: thresholds,
			targets:    make(map[*dom.Node]intersectionState),
		}
		_ = o.DefineDataPropertySymbol(ioStateSym, vm.ToValue(ob),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
		rootValue := jswani.Value(jswani.Null())
		if root != nil {
			rootValue = s.b.wrap(root)
		}
		_ = o.DefineDataProperty("root", rootValue,
			jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		_ = o.DefineDataProperty("rootMargin", vm.ToValue(intersectionMarginString(margins)),
			jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		_ = o.DefineDataProperty("thresholds", s.thresholdArray(thresholds),
			jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		return o
	}).ToObject(vm)
	_ = ctor.Set("prototype", proto)
	_ = proto.Set("constructor", ctor)
	_ = vm.Set("IntersectionObserver", ctor)
}

func (s *jswaniSession) intersectionOptions(v jswani.Value) (*dom.Node, [4]intersectionMargin, []float64) {
	margins := [4]intersectionMargin{}
	for i := range margins {
		margins[i] = intersectionMargin{unit: "px"}
	}
	thresholds := []float64{0}
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil, margins, thresholds
	}
	opts := v.ToObject(s.vm)
	// jswani's Object.Get returns nil for a missing property, so
	// presence is tested the way mutationOptions does it.
	has := func(name string) (jswani.Value, bool) {
		gv := opts.Get(name)
		return gv, !gv.IsZero() && !jswani.IsUndefined(gv)
	}
	var root *dom.Node
	if value, ok := has("root"); ok && !jswani.IsNull(value) {
		root = s.mutationTarget(value)
	}
	if value, ok := has("rootMargin"); ok {
		text, ok := value.Export().(string)
		if !ok {
			panic(s.vm.NewTypeError("IntersectionObserver: rootMargin is not a string"))
		}
		margins = s.parseIntersectionMargin(text)
	}
	if value, ok := has("threshold"); ok {
		thresholds = s.parseIntersectionThresholds(value)
	}
	return root, margins, thresholds
}

func (s *jswaniSession) parseIntersectionMargin(text string) [4]intersectionMargin {
	fields := strings.Fields(text)
	if len(fields) < 1 || len(fields) > 4 {
		panic(s.vm.NewTypeError("IntersectionObserver: invalid rootMargin"))
	}
	values := make([]intersectionMargin, len(fields))
	for i, field := range fields {
		var unit string
		switch {
		case strings.HasSuffix(field, "px"):
			unit, field = "px", strings.TrimSuffix(field, "px")
		case strings.HasSuffix(field, "%"):
			unit, field = "%", strings.TrimSuffix(field, "%")
		default:
			panic(s.vm.NewTypeError("IntersectionObserver: invalid rootMargin"))
		}
		number, err := strconv.ParseFloat(field, 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			panic(s.vm.NewTypeError("IntersectionObserver: invalid rootMargin"))
		}
		values[i] = intersectionMargin{value: number, unit: unit}
	}
	var out [4]intersectionMargin
	switch len(values) {
	case 1:
		out = [4]intersectionMargin{values[0], values[0], values[0], values[0]}
	case 2:
		out = [4]intersectionMargin{values[0], values[1], values[0], values[1]}
	case 3:
		out = [4]intersectionMargin{values[0], values[1], values[2], values[1]}
	case 4:
		out = [4]intersectionMargin{values[0], values[1], values[2], values[3]}
	}
	return out
}

func (s *jswaniSession) parseIntersectionThresholds(v jswani.Value) []float64 {
	values := []jswani.Value{v}
	if object, ok := v.AsObject(); ok && object.ClassName() == "Array" {
		length := int(object.Get("length").ToInteger())
		values = make([]jswani.Value, length)
		for i := range values {
			values[i] = object.Get(strconv.Itoa(i))
		}
	}
	thresholds := make([]float64, 0, len(values))
	for _, value := range values {
		// ToFloat, not Export: jswani exports integral JS numbers
		// as int64, and 0 and 1 are the common thresholds.
		number := value.ToFloat()
		if math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number > 1 {
			panic(s.namedError("RangeError", "IntersectionObserver: threshold must be between 0 and 1"))
		}
		thresholds = append(thresholds, number)
	}
	sort.Float64s(thresholds)
	out := thresholds[:0]
	for _, threshold := range thresholds {
		if len(out) == 0 || out[len(out)-1] != threshold {
			out = append(out, threshold)
		}
	}
	if len(out) == 0 {
		out = []float64{0}
	}
	return out
}

func intersectionMarginString(margins [4]intersectionMargin) string {
	parts := make([]string, len(margins))
	for i, margin := range margins {
		parts[i] = strconv.FormatFloat(margin.value, 'f', -1, 64) + margin.unit
	}
	return strings.Join(parts, " ")
}

func (s *jswaniSession) thresholdArray(thresholds []float64) jswani.Value {
	values := make([]interface{}, len(thresholds))
	for i, threshold := range thresholds {
		values[i] = threshold
	}
	return s.vm.NewArray(values...).Val()
}

func (s *jswaniSession) unregisterIntersectionObserver(ob *intersectionObserver) {
	for i, x := range s.ioObservers {
		if x == ob {
			s.ioObservers = append(s.ioObservers[:i:i], s.ioObservers[i+1:]...)
			return
		}
	}
}

func (ob *intersectionObserver) registeredIn(s *jswaniSession) bool {
	for _, x := range s.ioObservers {
		if x == ob {
			return true
		}
	}
	return false
}

// queueIntersectionEvaluation schedules the asynchronous evaluation
// the spec runs after observe().
func (s *jswaniSession) queueIntersectionEvaluation(ob *intersectionObserver) {
	if ob.evaluationScheduled {
		return
	}
	ob.evaluationScheduled = true
	s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
		ob.evaluationScheduled = false
		if ob.registeredIn(s) {
			s.evaluateIntersectionObserver(ob)
		}
		return jswani.Undefined(), nil
	})
}

// evaluateIntersectionObservers recomputes every registered
// observer's targets. It runs after mutation deliveries and on
// viewport changes, in addition to the per-observe evaluation.
func (s *jswaniSession) evaluateIntersectionObservers() {
	for _, ob := range s.ioObservers {
		s.evaluateIntersectionObserver(ob)
	}
}

func (s *jswaniSession) evaluateIntersectionObserver(ob *intersectionObserver) {
	if s.b.geometry != nil {
		resyncDocument(s.b.document, s.b.root)
	}
	rootBounds := s.applyIntersectionMargin(s.intersectionRootBounds(ob), ob.rootMargin)
	for _, target := range ob.order {
		previous := ob.targets[target]
		connected := connectedTo(target, s.b.root)
		entry := intersectionEntry{
			target:     target,
			rootBounds: rootBounds,
			time:       s.perfNowMs(),
		}
		if s.b.geometry == nil {
			// Headless: no layout provider (see the header
			// comment). Connected targets count as fully
			// visible; their rects are the root bounds.
			entry.boundingClientRect = rootBounds
			entry.intersectionRect = rootBounds
			entry.isIntersecting = connected
			if connected {
				entry.intersectionRatio = 1
			}
		} else {
			entry.boundingClientRect = s.geometryRect(target)
			// With an element root, only the root itself and
			// its descendants can intersect it (the spec's
			// clipping chain, reduced to the subtree test;
			// intermediate clipping ancestors are not
			// modeled).
			inRoot := ob.root == nil || target == ob.root || connectedTo(target, ob.root)
			if connected && inRoot {
				entry.intersectionRect = intersectIntersectionRects(entry.boundingClientRect, rootBounds)
				entry.isIntersecting, entry.intersectionRatio = intersectionResult(
					entry.boundingClientRect, rootBounds)
			}
		}
		index := intersectionThresholdIndex(ob.thresholds, entry.intersectionRatio, entry.isIntersecting)
		if !previous.reported || previous.thresholdIndex != index ||
			previous.isIntersecting != entry.isIntersecting {
			ob.pending = append(ob.pending, entry)
			s.queueIntersectionDelivery(ob)
		}
		ob.targets[target] = intersectionState{
			thresholdIndex: index,
			isIntersecting: entry.isIntersecting,
			reported:       true,
		}
	}
}

func (s *jswaniSession) intersectionRootBounds(ob *intersectionObserver) intersectionRect {
	if ob.root == nil {
		return intersectionRect{width: s.viewW, height: s.viewH}
	}
	if s.b.geometry == nil || !connectedTo(ob.root, s.b.root) {
		return intersectionRect{}
	}
	return s.geometryRect(ob.root)
}

func (s *jswaniSession) geometryRect(n *dom.Node) intersectionRect {
	g := s.b.geometry(n)
	return intersectionRect{x: g.X, y: g.Y, width: g.Width, height: g.Height}
}

func (s *jswaniSession) applyIntersectionMargin(rect intersectionRect, margins [4]intersectionMargin) intersectionRect {
	resolve := func(margin intersectionMargin, reference float64) float64 {
		if margin.unit == "%" {
			return margin.value * reference / 100
		}
		return margin.value
	}
	// Percentages resolve against the root's width on all four
	// sides, as CSS margins do — not against its height.
	top := resolve(margins[0], rect.width)
	right := resolve(margins[1], rect.width)
	bottom := resolve(margins[2], rect.width)
	left := resolve(margins[3], rect.width)
	return intersectionRect{
		x:      rect.x - left,
		y:      rect.y - top,
		width:  rect.width + left + right,
		height: rect.height + top + bottom,
	}
}

func intersectIntersectionRects(a, b intersectionRect) intersectionRect {
	left := math.Max(a.x, b.x)
	top := math.Max(a.y, b.y)
	right := math.Min(a.right(), b.right())
	bottom := math.Min(a.bottom(), b.bottom())
	if right < left || bottom < top {
		return intersectionRect{x: left, y: top}
	}
	return intersectionRect{x: left, y: top,
		width:  overlapLength(a.x, a.width, b.x, b.width),
		height: overlapLength(a.y, a.height, b.y, b.height)}
}

// overlapLength returns the overlap of two ranges on one axis, which the
// caller knows to meet. A range inside the other keeps its own length:
// taking it back from the edges, (x+w)-x, is off by a rounding error for
// fractional boxes, and the ratio of a fully visible target would miss 1
// and with it a threshold of 1. For the same reason edges closer than
// slack (far below a layout unit) count as the same edge.
func overlapLength(aPos, aLen, bPos, bLen float64) float64 {
	const slack = 1e-6
	aEnd, bEnd := aPos+aLen, bPos+bLen
	switch {
	case aPos >= bPos-slack && aEnd <= bEnd+slack:
		return aLen
	case bPos >= aPos-slack && bEnd <= aEnd+slack:
		return bLen
	}
	return math.Min(aEnd, bEnd) - math.Max(aPos, bPos)
}

func intersectionResult(target, root intersectionRect) (bool, float64) {
	// Closed-rect contact: edges that merely touch still count
	// as intersecting (with ratio 0), per spec.
	touching := target.right() >= root.x && target.x <= root.right() &&
		target.bottom() >= root.y && target.y <= root.bottom()
	if !touching {
		return false, 0
	}
	targetArea := target.width * target.height
	if targetArea == 0 {
		return true, 1
	}
	inter := intersectIntersectionRects(target, root)
	return true, inter.width * inter.height / targetArea
}

func intersectionThresholdIndex(thresholds []float64, ratio float64, intersecting bool) int {
	if !intersecting {
		return 0
	}
	index := 0
	for _, threshold := range thresholds {
		if ratio >= threshold {
			index++
		}
	}
	return index
}

func (s *jswaniSession) queueIntersectionDelivery(ob *intersectionObserver) {
	if ob.scheduled {
		return
	}
	ob.scheduled = true
	s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
		ob.scheduled = false
		if len(ob.pending) == 0 {
			// takeRecords or disconnect emptied the queue first.
			return jswani.Undefined(), nil
		}
		entries := ob.pending
		ob.pending = nil
		s.call("IntersectionObserver callback", ob.callback, ob.obj.Val(),
			s.intersectionEntryArray(entries), ob.obj.Val())
		return jswani.Undefined(), nil
	})
}

// installIntersectionObserverEntry installs the
// IntersectionObserverEntry global (Issue #837). The interface has
// to exist in its own right: pages bundling the IO polyfill
// feature-detect 'IntersectionObserverEntry' in window plus
// 'isIntersecting' / 'intersectionRatio' in its prototype, and
// replace the native observer when the check fails — on Yahoo's
// top page the polyfill then computed a 0x0 root rect, no lazy
// module ever fired, and the stream stayed in its empty state
// behind a min-height:25000px placeholder. The prototype carries
// the seven attributes as getters over the ioEntrySym data, so
// both the feature check and delivered entries (built with the
// entry prototype) behave like the native interface.
func (s *jswaniSession) installIntersectionObserverEntry() {
	vm := s.vm
	proto := vm.NewObject()
	_ = proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("IntersectionObserverEntry"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.ioEntryProto = proto

	dataOf := func(v jswani.Value) *intersectionEntryData {
		if o, ok := v.AsObject(); ok && o != nil {
			if sv := o.GetSymbol(ioEntrySym); !sv.IsZero() {
				if data, ok := sv.Export().(*intersectionEntryData); ok {
					return data
				}
			}
		}
		return nil
	}
	// Getters fall back to the attribute's default value when the
	// receiver carries no entry data (notably the prototype object
	// itself), instead of throwing Illegal invocation.
	getter := func(field func(*intersectionEntryData) jswani.Value, fallback func() jswani.Value) jswani.Value {
		return vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			if data := dataOf(call.This); data != nil {
				return field(data)
			}
			return fallback()
		})
	}
	zeroRect := func() jswani.Value { return s.intersectionRectValue(intersectionRect{}) }
	attrs := []struct {
		name     string
		field    func(*intersectionEntryData) jswani.Value
		fallback func() jswani.Value
	}{
		{"target", func(d *intersectionEntryData) jswani.Value { return d.target }, func() jswani.Value { return jswani.Null() }},
		{"isIntersecting", func(d *intersectionEntryData) jswani.Value { return d.isIntersecting }, func() jswani.Value { return vm.ToValue(false) }},
		{"intersectionRatio", func(d *intersectionEntryData) jswani.Value { return d.intersectionRatio }, func() jswani.Value { return vm.ToValue(0.0) }},
		{"boundingClientRect", func(d *intersectionEntryData) jswani.Value { return d.boundingClientRect }, zeroRect},
		{"rootBounds", func(d *intersectionEntryData) jswani.Value { return d.rootBounds }, zeroRect},
		{"intersectionRect", func(d *intersectionEntryData) jswani.Value { return d.intersectionRect }, zeroRect},
		{"time", func(d *intersectionEntryData) jswani.Value { return d.time }, func() jswani.Value { return vm.ToValue(0.0) }},
	}
	for _, attr := range attrs {
		_ = proto.DefineAccessorProperty(attr.name, getter(attr.field, attr.fallback),
			jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}

	// The constructor itself is a JS function (the DOMException
	// pattern): jswani's native constructors auto-construct when
	// called without new, while WebIDL requires a TypeError, which
	// only a new.target check in JS can express. The JS constructor
	// delegates the actual entry building to the Go make function.
	makeEntry := vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		data := &intersectionEntryData{
			target:             jswani.Null(),
			isIntersecting:     vm.ToValue(false),
			intersectionRatio:  vm.ToValue(0.0),
			boundingClientRect: zeroRect(),
			rootBounds:         zeroRect(),
			intersectionRect:   zeroRect(),
			time:               vm.ToValue(0.0),
		}
		if init, ok := call.Argument(0).AsObject(); ok && init != nil {
			if v := init.Get("target"); !v.IsZero() && !jswani.IsUndefined(v) {
				data.target = v
			}
			if v := init.Get("isIntersecting"); !v.IsZero() && !jswani.IsUndefined(v) {
				data.isIntersecting = vm.ToValue(v.ToBoolean())
			}
			if v := init.Get("intersectionRatio"); !v.IsZero() && !jswani.IsUndefined(v) {
				data.intersectionRatio = vm.ToValue(v.ToFloat())
			}
			if v := init.Get("boundingClientRect"); !v.IsZero() && !jswani.IsUndefined(v) {
				data.boundingClientRect = v
			}
			if v := init.Get("rootBounds"); !v.IsZero() && !jswani.IsUndefined(v) {
				data.rootBounds = v
			}
			if v := init.Get("intersectionRect"); !v.IsZero() && !jswani.IsUndefined(v) {
				data.intersectionRect = v
			}
			if v := init.Get("time"); !v.IsZero() && !jswani.IsUndefined(v) {
				data.time = vm.ToValue(v.ToFloat())
			}
		}
		return s.newIntersectionEntryObject(data).Val()
	})
	factory, err := vm.RunString(`(function(proto, make) {
		const NativeTypeError = TypeError;
		function IntersectionObserverEntry(init) {
			if (!new.target) {
				throw new NativeTypeError("Failed to construct 'IntersectionObserverEntry': Please use the 'new' operator, this DOM object constructor cannot be called as a function.");
			}
			return make(init);
		}
		IntersectionObserverEntry.prototype = proto;
		Object.defineProperty(IntersectionObserverEntry, "prototype", { writable: false });
		Object.defineProperty(proto, "constructor",
			{ value: IntersectionObserverEntry, writable: true, configurable: true, enumerable: false });
		return IntersectionObserverEntry;
	})`)
	if err != nil {
		panic(err)
	}
	ctorFn, ok := jswani.AssertFunction(factory)
	if !ok {
		panic("IntersectionObserverEntry factory is not a function")
	}
	ctor, err := ctorFn(jswani.Undefined(), proto.Val(), makeEntry)
	if err != nil {
		panic(err)
	}
	_ = vm.Set("IntersectionObserverEntry", ctor)
}

// newIntersectionEntryObject builds one entry object with the
// entry prototype and the given field values attached under
// ioEntrySym.
func (s *jswaniSession) newIntersectionEntryObject(data *intersectionEntryData) *jswani.Object {
	var object *jswani.Object
	if s.ioEntryProto != nil {
		object = s.vm.CreateObject(s.ioEntryProto)
	} else {
		object = s.vm.NewObject()
	}
	_ = object.DefineDataPropertySymbol(ioEntrySym, s.vm.ToValue(data),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
	return object
}

func (s *jswaniSession) intersectionEntryArray(entries []intersectionEntry) jswani.Value {
	values := make([]interface{}, len(entries))
	for i, entry := range entries {
		object := s.newIntersectionEntryObject(&intersectionEntryData{
			target:             s.b.wrap(entry.target),
			isIntersecting:     s.vm.ToValue(entry.isIntersecting),
			intersectionRatio:  s.vm.ToValue(entry.intersectionRatio),
			boundingClientRect: s.intersectionRectValue(entry.boundingClientRect),
			rootBounds:         s.intersectionRectValue(entry.rootBounds),
			intersectionRect:   s.intersectionRectValue(entry.intersectionRect),
			time:               s.vm.ToValue(entry.time),
		})
		// Delivered entries keep the legacy "type" own property for
		// code that read it before entries had a real interface;
		// constructor-made entries stay clean.
		_ = object.Set("type", "IntersectionObserverEntry")
		values[i] = object
	}
	return s.vm.NewArray(values...).Val()
}

func (s *jswaniSession) intersectionRectValue(rect intersectionRect) jswani.Value {
	object := s.vm.NewObject()
	_ = object.Set("x", rect.x)
	_ = object.Set("y", rect.y)
	_ = object.Set("top", rect.y)
	_ = object.Set("left", rect.x)
	_ = object.Set("right", rect.right())
	_ = object.Set("bottom", rect.bottom())
	_ = object.Set("width", rect.width)
	_ = object.Set("height", rect.height)
	return object.Val()
}
