//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// ResizeObserver (Issue #492). Yahoo! News' article bundle creates
// one in componentDidMount, and the ReferenceError for the missing
// constructor killed the React tree even after document.styleSheets
// was implemented (Issue #490). This implements the core of the API
// — observe / unobserve / disconnect / takeRecords — following the
// IntersectionObserver delivery pattern (Issue #374): an initial
// delivery after observe(), then re-evaluation after mutation
// deliveries and on viewport changes, reporting only targets whose
// size changed.
//
// Simplifications against the spec:
//   - Sizes come from the layout geometry the host installs
//     (Session.SetGeometry): borderBoxSize is the geometry size and
//     contentBoxSize its client size. The headless renderer installs
//     no geometry, so targets report 0×0 there — the honest answer
//     for a render with no layout provider, and enough for code
//     that only needs the observer to exist and fire once.
//   - The resize loop detection of the spec ("ResizeObserver loop
//     completed with undelivered notifications") is not modeled.
//   - Entry rects are in document space, like the
//     IntersectionObserver entries.

// roStateSym keys the observer state of a ResizeObserver object.
var roStateSym = jswani.NewSymbol("asagao.resizeObserver")

type resizeSize struct {
	width, height float64
	reported      bool
}

type resizeEntry struct {
	target      *dom.Node
	borderBox   resizeSize
	contentBox  resizeSize
	contentRect intersectionRect
}

type resizeObserver struct {
	callback jswani.Callable
	obj      *jswani.Object

	targets map[*dom.Node]resizeSize // last reported content-box size
	boxes   map[*dom.Node]string     // observe() box option per target
	order   []*dom.Node
	pending []resizeEntry
	// scheduled is true while a delivery microtask is queued;
	// evaluationScheduled does the same for the post-observe
	// evaluation.
	scheduled           bool
	evaluationScheduled bool
}

func (s *jswaniSession) installResizeObserver() {
	vm := s.vm
	proto := vm.NewObject()
	_ = proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("ResizeObserver"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.roProto = proto

	stateOf := func(v jswani.Value) *resizeObserver {
		if o, ok := v.AsObject(); ok && o != nil {
			if sv := o.GetSymbol(roStateSym); !sv.IsZero() {
				if ob, ok := sv.Export().(*resizeObserver); ok {
					return ob
				}
			}
		}
		panic(vm.NewTypeError("Illegal invocation"))
	}
	method := func(name string, f func(jswani.FunctionCall, *resizeObserver) jswani.Value) {
		_ = proto.Set(name, func(call jswani.FunctionCall) jswani.Value {
			return f(call, stateOf(call.This))
		})
	}

	method("observe", func(call jswani.FunctionCall, ob *resizeObserver) jswani.Value {
		target := s.resizeTarget(call.Argument(0))
		box := "content-box"
		if opts := call.Argument(1); !opts.IsZero() && !jswani.IsUndefined(opts) && !jswani.IsNull(opts) {
			if bv := opts.ToObject(vm).Get("box"); !bv.IsZero() && !jswani.IsUndefined(bv) {
				box = bv.String()
			}
		}
		switch box {
		case "content-box", "border-box", "device-pixel-content-box":
		default:
			panic(vm.NewTypeError("ResizeObserver.observe: invalid box option"))
		}
		if _, ok := ob.targets[target]; !ok {
			ob.targets[target] = resizeSize{}
			ob.order = append(ob.order, target)
		}
		ob.boxes[target] = box
		if !ob.registeredIn(s) {
			s.roObservers = append(s.roObservers, ob)
		}
		s.queueResizeEvaluation(ob)
		return jswani.Undefined()
	})
	method("unobserve", func(call jswani.FunctionCall, ob *resizeObserver) jswani.Value {
		target := s.resizeTarget(call.Argument(0))
		delete(ob.targets, target)
		delete(ob.boxes, target)
		for i, t := range ob.order {
			if t == target {
				ob.order = append(ob.order[:i], ob.order[i+1:]...)
				break
			}
		}
		if len(ob.targets) == 0 {
			s.unregisterResizeObserver(ob)
		}
		return jswani.Undefined()
	})
	method("disconnect", func(call jswani.FunctionCall, ob *resizeObserver) jswani.Value {
		ob.targets = make(map[*dom.Node]resizeSize)
		ob.boxes = make(map[*dom.Node]string)
		ob.order = nil
		ob.pending = nil
		s.unregisterResizeObserver(ob)
		return jswani.Undefined()
	})
	method("takeRecords", func(call jswani.FunctionCall, ob *resizeObserver) jswani.Value {
		entries := s.resizeEntryArray(ob.pending)
		ob.pending = nil
		return entries
	})

	ctor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		callback, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("ResizeObserver: callback is not a function"))
		}
		o := call.This
		ob := &resizeObserver{
			callback: callback,
			obj:      o,
			targets:  make(map[*dom.Node]resizeSize),
			boxes:    make(map[*dom.Node]string),
		}
		_ = o.DefineDataPropertySymbol(roStateSym, vm.ToValue(ob),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
		return o
	}).ToObject(vm)
	_ = ctor.Set("prototype", proto)
	_ = proto.Set("constructor", ctor)
	_ = vm.Set("ResizeObserver", ctor)
}

// resizeTarget resolves an observe() argument to an element node,
// with a ResizeObserver-flavoured error (mutationTarget's message
// names MutationObserver).
func (s *jswaniSession) resizeTarget(v jswani.Value) *dom.Node {
	if n := s.b.nodeOf(v); n != nil && n.Tag != "" && !n.IsText() {
		return n
	}
	panic(s.vm.NewTypeError("ResizeObserver.observe: target is not an Element"))
}

func (ob *resizeObserver) registeredIn(s *jswaniSession) bool {
	for _, x := range s.roObservers {
		if x == ob {
			return true
		}
	}
	return false
}

func (s *jswaniSession) unregisterResizeObserver(ob *resizeObserver) {
	for i, x := range s.roObservers {
		if x == ob {
			s.roObservers = append(s.roObservers[:i:i], s.roObservers[i+1:]...)
			return
		}
	}
}

// queueResizeEvaluation schedules the asynchronous evaluation the
// spec runs after observe().
func (s *jswaniSession) queueResizeEvaluation(ob *resizeObserver) {
	if ob.evaluationScheduled {
		return
	}
	ob.evaluationScheduled = true
	s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
		ob.evaluationScheduled = false
		if ob.registeredIn(s) {
			s.evaluateResizeObserver(ob)
		}
		return jswani.Undefined(), nil
	})
}

// evaluateResizeObservers recomputes every registered observer's
// targets. It runs after mutation deliveries and on viewport
// changes, alongside the IntersectionObserver evaluation.
func (s *jswaniSession) evaluateResizeObservers() {
	for _, ob := range s.roObservers {
		s.evaluateResizeObserver(ob)
	}
}

func (s *jswaniSession) evaluateResizeObserver(ob *resizeObserver) {
	if s.b.geometry != nil {
		resyncDocument(s.b.document, s.b.root)
	}
	for _, target := range ob.order {
		last, ok := ob.targets[target]
		if !ok {
			continue
		}
		var border, content resizeSize
		if s.b.geometry != nil && connectedTo(target, s.b.root) {
			g := s.b.geometry(target)
			border = resizeSize{width: g.Width, height: g.Height, reported: true}
			content = resizeSize{width: g.ClientWidth, height: g.ClientHeight, reported: true}
		}
		// The reported size follows the box the target was
		// observed with; the entry always carries every box.
		// The stored value is the last *reported* size, so it is
		// marked reported even when no geometry produced it
		// (headless 0x0): otherwise every re-evaluation would
		// deliver the same size again (Sol review, Issue #492).
		reported := content
		if ob.boxes[target] == "border-box" {
			reported = border
		}
		reported.reported = true
		if last.reported && last.width == reported.width && last.height == reported.height {
			continue
		}
		ob.targets[target] = reported
		ob.pending = append(ob.pending, resizeEntry{
			target:     target,
			borderBox:  border,
			contentBox: content,
			contentRect: intersectionRect{
				width: content.width, height: content.height,
			},
		})
		s.queueResizeDelivery(ob)
	}
}

func (s *jswaniSession) queueResizeDelivery(ob *resizeObserver) {
	if ob.scheduled {
		return
	}
	ob.scheduled = true
	s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
		ob.scheduled = false
		if len(ob.pending) == 0 {
			return jswani.Undefined(), nil
		}
		entries := ob.pending
		ob.pending = nil
		s.call("ResizeObserver callback", ob.callback, ob.obj.Val(),
			s.resizeEntryArray(entries), ob.obj.Val())
		return jswani.Undefined(), nil
	})
}

func (s *jswaniSession) resizeEntryArray(entries []resizeEntry) jswani.Value {
	values := make([]interface{}, len(entries))
	for i, entry := range entries {
		object := s.vm.NewObject()
		_ = object.Set("target", s.b.wrap(entry.target))
		_ = object.Set("contentRect", s.intersectionRectValue(entry.contentRect))
		_ = object.Set("borderBoxSize", s.resizeSizeArray(entry.borderBox))
		_ = object.Set("contentBoxSize", s.resizeSizeArray(entry.contentBox))
		_ = object.Set("devicePixelContentBoxSize", s.resizeSizeArray(entry.contentBox))
		values[i] = object
	}
	return s.vm.NewArray(values...).Val()
}

func (s *jswaniSession) resizeSizeArray(size resizeSize) jswani.Value {
	box := s.vm.NewObject()
	_ = box.Set("inlineSize", size.width)
	_ = box.Set("blockSize", size.height)
	return s.vm.NewArray(box).Val()
}
