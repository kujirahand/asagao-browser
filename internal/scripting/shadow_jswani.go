//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// shadowState is the minimal Shadow DOM bookkeeping (Issue #541): a
// shadow root is a document fragment outside the host's Children. The
// cascade renders it in place of the host's light children (Issue #198).
type shadowState struct {
	roots     map[*dom.Node]*dom.Node // host element -> shadow root
	hosts     map[*dom.Node]*dom.Node // shadow root -> host element
	modes     map[*dom.Node]string    // host element -> "open" / "closed"
	clonable  map[*dom.Node]bool      // host element -> clonable (Issue #902)
	internals map[*dom.Node]*jswani.Object
	// manualOf maps a slottable to the slot whose ManualAssigned
	// holds it (slot.assign(), Issue #956).
	manualOf map[*dom.Node]*dom.Node
	// signal is each slot's last observed assignment, compared by
	// checkSlotSignals to detect slot changes (Issue #956).
	signal map[*dom.Node]slotSignalState
}

// slotSignalState is the snapshot of a slot that slotchange
// detection compares against (Issue #956): its manually assigned
// nodes (a copy of slot.ManualAssigned, the assign() list) and its
// effective assigned nodes (the DOM's "assigned nodes": the result of
// find slottables, without flattening). slotchange follows the
// effective assignment; in a manual-mode shadow root it also follows
// the manual list (see checkSlotSignals).
type slotSignalState struct {
	manual   []*dom.Node
	assigned []*dom.Node
}

// validShadowHostNames is the DOM spec's list of local names that
// may host a shadow root without being custom elements (Issue #954).
var validShadowHostNames = map[string]bool{
	"article": true, "aside": true, "blockquote": true, "body": true,
	"div": true, "footer": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "main": true,
	"nav": true, "p": true, "section": true, "span": true,
}

// installShadow defines attachShadow on Element.prototype (with the
// spec's host validation, Issue #954), shadowRoot, and attachInternals
// on HTMLElement.prototype. They live on the prototypes (not on each
// wrapper) so that libraries that save and wrap
// HTMLElement.prototype.attachShadow, such as GitHub's invoker
// polyfill, find an original to call. HTMLSlotElement's name,
// assignedNodes, assignedElements and assign live on its prototype as
// well (Issue #956); wrapAll builds their result arrays.
func installShadow(vm *jswani.Runtime, b *docBinding, ifaces *interfaceSet, wrapAll func([]*dom.Node) jswani.Value) {
	st := &shadowState{
		roots:     map[*dom.Node]*dom.Node{},
		hosts:     map[*dom.Node]*dom.Node{},
		modes:     map[*dom.Node]string{},
		clonable:  map[*dom.Node]bool{},
		internals: map[*dom.Node]*jswani.Object{},
		manualOf:  map[*dom.Node]*dom.Node{},
		signal:    map[*dom.Node]slotSignalState{},
	}
	b.shadow = st
	hostOf := func(this jswani.Value, method string) *dom.Node {
		n := b.nodeOf(this)
		if n == nil || n.IsText() || n.Tag == fragmentTag || n.Tag == commentTag {
			panic(vm.NewTypeError(method + ": illegal invocation"))
		}
		return n
	}
	ifaces.element.Set("attachShadow", func(call jswani.FunctionCall) jswani.Value {
		n := hostOf(call.This, "attachShadow")
		init, _ := call.Argument(0).AsObject()
		if init == nil {
			panic(vm.NewTypeError("attachShadow: a ShadowRootInit dictionary with a mode is required"))
		}
		mode := ""
		if m := init.Get("mode"); !m.IsZero() && !jswani.IsUndefined(m) {
			mode = m.String()
		}
		if mode != "open" && mode != "closed" {
			panic(vm.NewTypeError("attachShadow: mode must be \"open\" or \"closed\""))
		}
		// slotAssignment is a WebIDL enum defaulting to "named"; any
		// other value is a TypeError (Issue #956).
		manual := false
		if sa := init.Get("slotAssignment"); !sa.IsZero() && !jswani.IsUndefined(sa) {
			switch sa.String() {
			case "manual":
				manual = true
			case "named":
			default:
				panic(vm.NewTypeError("attachShadow: slotAssignment must be \"manual\" or \"named\""))
			}
		}
		// The "attach a shadow root" steps (Issue #954): the host
		// must be an HTML-namespace element whose local name is a
		// valid shadow host name or a valid custom element name,
		// and it must not already host a shadow root. All three
		// failures are NotSupportedError DOMExceptions.
		if n.NS != nsXHTML {
			panic(b.domExc("NotSupportedError", "Failed to execute 'attachShadow' on 'Element': this element is not in the HTML namespace."))
		}
		local := n.Tag
		if n.Prefix != "" {
			local = n.Tag[len(n.Prefix)+1:]
		}
		if !validShadowHostNames[local] && !validCustomElementName(local) {
			panic(b.domExc("NotSupportedError", "Failed to execute 'attachShadow' on 'Element': this element is not a valid shadow host."))
		}
		if st.roots[n] != nil {
			panic(b.domExc("NotSupportedError", "Failed to execute 'attachShadow' on 'Element': this element already hosts a shadow root."))
		}
		root := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
		if manual {
			root.SlotAssignment = "manual"
		}
		st.roots[n], st.hosts[root], st.modes[n] = root, n, mode
		// A clonable root is copied along with its host by cloneNode
		// (Issue #902).
		if c := init.Get("clonable"); !c.IsZero() && c.ToBoolean() {
			st.clonable[n] = true
		}
		n.ShadowRoot, root.ShadowHost = root, n
		return b.wrap(root)
	})
	ifaces.element.DefineAccessorProperty("shadowRoot", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		n := b.nodeOf(call.This)
		if n == nil || st.modes[n] != "open" {
			return jswani.Null()
		}
		return b.wrap(st.roots[n])
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	ifaces.htmlElem.Set("attachInternals", func(call jswani.FunctionCall) jswani.Value {
		n := hostOf(call.This, "attachInternals")
		if o, ok := st.internals[n]; ok {
			return o.Val()
		}
		o := vm.NewObject()
		o.DefineAccessorProperty("shadowRoot", vm.ToValue(func() jswani.Value {
			if r := st.roots[n]; r != nil {
				return b.wrap(r)
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		st.internals[n] = o
		return o.Val()
	})
	if slotProto := ifaces.byTag["slot"]; slotProto != nil {
		installSlotPrototype(vm, b, slotProto, wrapAll)
	}
}

// installSlotPrototype defines HTMLSlotElement.prototype's name,
// assignedNodes, assignedElements and assign (Issue #956).
func installSlotPrototype(vm *jswani.Runtime, b *docBinding, proto *jswani.Object, wrapAll func([]*dom.Node) jswani.Value) {
	st := b.shadow
	slotOf := func(this jswani.Value, method string) *dom.Node {
		n := b.nodeOf(this)
		if n == nil || n.Tag != "slot" {
			panic(vm.NewTypeError("Failed to execute '" + method + "' on 'HTMLSlotElement': Illegal invocation"))
		}
		return n
	}
	// HTMLSlotElement.name reflects the name attribute.
	proto.DefineAccessorProperty("name", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		return vm.ToValue(slotOf(call.This, "name").Attr["name"])
	}), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		b.setAttrMutating(slotOf(call.This, "name"), "name", call.Argument(0).String())
		return jswani.Undefined()
	}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// flattenOpt reads the optional AssignedNodesOptions dictionary:
	// null, undefined, an omitted argument, or an object without
	// "flatten" all mean false (Get returns an invalid Value for a
	// missing property, Issue #925).
	flattenOpt := func(call jswani.FunctionCall) bool {
		arg := call.Argument(0)
		if arg.IsZero() || jswani.IsUndefined(arg) || jswani.IsNull(arg) {
			return false
		}
		oo, ok := arg.AsObject()
		if !ok {
			return false
		}
		v := oo.Get("flatten")
		if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
			return false
		}
		return v.ToBoolean()
	}
	assigned := func(call jswani.FunctionCall, method string) []*dom.Node {
		n := slotOf(call.This, method)
		if flattenOpt(call) {
			return b.flattenedSlottables(n)
		}
		return b.findSlottables(n)
	}
	// assignedNodes() lists the slot's assigned nodes (first slot of
	// a name wins in named mode, the assign() list in manual mode);
	// {flatten: true} expands nested slots and falls back to the
	// slot's own children.
	proto.Set("assignedNodes", func(call jswani.FunctionCall) jswani.Value {
		return wrapAll(assigned(call, "assignedNodes"))
	})
	// assignedElements() returns the assigned nodes that are elements
	// (comments and text are both excluded).
	proto.Set("assignedElements", func(call jswani.FunctionCall) jswani.Value {
		var out []*dom.Node
		for _, c := range assigned(call, "assignedElements") {
			if isElementNode(c) {
				out = append(out, c)
			}
		}
		return wrapAll(out)
	})
	// assign(...nodes) sets the slot's manually assigned nodes. Each
	// argument must be an Element or a Text node (a sequence is not
	// accepted); duplicates keep their first occurrence, and a node
	// assigned to another slot moves to this one.
	proto.Set("assign", func(call jswani.FunctionCall) jswani.Value {
		slot := slotOf(call.This, "assign")
		var list []*dom.Node
		seen := map[*dom.Node]bool{}
		for i, arg := range call.Arguments {
			nd := b.nodeOf(arg)
			if nd == nil || !isSlottable(nd) {
				panic(vm.NewTypeError("Failed to execute 'assign' on 'HTMLSlotElement': parameter %d is not of type '(Element or Text)'.", i+1))
			}
			if !seen[nd] {
				seen[nd] = true
				list = append(list, nd)
			}
		}
		affected := []*dom.Node{slot}
		for _, nd := range list {
			if old := st.manualOf[nd]; old != nil && old != slot {
				dup := false
				for _, a := range affected {
					if a == old {
						dup = true
						break
					}
				}
				if !dup {
					affected = append(affected, old)
				}
			}
		}
		for _, nd := range slot.ManualAssigned {
			if !seen[nd] && st.manualOf[nd] == slot {
				delete(st.manualOf, nd)
			}
		}
		for _, nd := range list {
			if old := st.manualOf[nd]; old != nil && old != slot {
				kept := make([]*dom.Node, 0, len(old.ManualAssigned))
				for _, m := range old.ManualAssigned {
					if m != nd {
						kept = append(kept, m)
					}
				}
				old.ManualAssigned = kept
			}
		}
		if list == nil {
			list = []*dom.Node{}
		}
		slot.ManualAssigned = list
		for _, nd := range list {
			st.manualOf[nd] = slot
		}
		b.checkSlotSignals(treeOrderedSlots(affected), nil)
		return jswani.Undefined()
	})
}

// decorateShadowRoot gives a shadow root wrapper its host accessor.
func (b *docBinding) decorateShadowRoot(vm *jswani.Runtime, o *jswani.Object, n *dom.Node) {
	if b.shadow == nil {
		return
	}
	host, ok := b.shadow.hosts[n]
	if !ok {
		return
	}
	o.DefineAccessorProperty("host", vm.ToValue(func() jswani.Value { return b.wrap(host) }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// ShadowRoot.slotAssignment: "manual" or "named" (Issue #956).
	o.DefineAccessorProperty("slotAssignment", vm.ToValue(func() string {
		if n.SlotAssignment == "manual" {
			return "manual"
		}
		return "named"
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}

// --- Slot distribution (Issue #956) ----------------------------------

// isSlottable reports whether n can be assigned to a slot: an
// element or a text node (not a comment, processing instruction,
// doctype, fragment or document).
func isSlottable(n *dom.Node) bool {
	if n == nil {
		return false
	}
	if n.IsText() {
		return true
	}
	return isElementNode(n) && n.Tag != "#document"
}

// slotNameOf is the name a slottable is matched by in named mode:
// "" for a text node, the slot attribute for an element.
func slotNameOf(n *dom.Node) string {
	if n.IsText() {
		return ""
	}
	return n.Attr["slot"]
}

// shadowRootOf returns the shadow root whose tree contains n (n
// itself when n is a shadow root), or nil.
func shadowRootOf(n *dom.Node) *dom.Node {
	for a := n; a != nil; a = a.Parent {
		if a.ShadowHost != nil {
			return a
		}
	}
	return nil
}

// rootContext is the shadow root whose slots a change at n can
// affect: n's own shadow root when n is a host, otherwise the root of
// n's tree.
func rootContext(n *dom.Node) *dom.Node {
	if n.ShadowRoot != nil {
		return n.ShadowRoot
	}
	return shadowRootOf(n)
}

// slotsInTreeOrder collects the slot elements under root in tree
// order.
func slotsInTreeOrder(root *dom.Node) []*dom.Node {
	var out []*dom.Node
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		for _, c := range x.Children {
			if c.Tag == "slot" && isElementNode(c) {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(root)
	return out
}

// findSlottables is the DOM "find slottables" for slot: in manual
// mode the assign() list filtered to the host's children, in named
// mode the host's children whose slot name matches, provided slot is
// the first slot of that name in its tree.
func (b *docBinding) findSlottables(slot *dom.Node) []*dom.Node {
	root := shadowRootOf(slot)
	if root == nil {
		return nil
	}
	host := root.ShadowHost
	var out []*dom.Node
	if root.SlotAssignment == "manual" {
		for _, m := range slot.ManualAssigned {
			if m.Parent == host {
				out = append(out, m)
			}
		}
		return out
	}
	name := slot.Attr["name"]
	for _, s := range slotsInTreeOrder(root) {
		if s.Attr["name"] == name {
			if s != slot {
				return nil
			}
			break
		}
	}
	for _, c := range host.Children {
		if isSlottable(c) && slotNameOf(c) == name {
			out = append(out, c)
		}
	}
	return out
}

// flattenedSlottables is the DOM "find flattened slottables": the
// assigned nodes (or the slot's children as fallback), with every
// slot in a shadow tree replaced by its own flattened slottables. A
// slot whose root is not a shadow root has none. The fallback is the
// slot's slottable children (elements and text nodes) only, so
// comments and other nodes never appear (Issue #956).
func (b *docBinding) flattenedSlottables(slot *dom.Node) []*dom.Node {
	if shadowRootOf(slot) == nil {
		return nil
	}
	return b.flattenSlot(slot, map[*dom.Node]bool{})
}

func (b *docBinding) flattenSlot(slot *dom.Node, active map[*dom.Node]bool) []*dom.Node {
	active[slot] = true
	defer delete(active, slot)
	base := b.findSlottables(slot)
	if len(base) == 0 {
		for _, c := range slot.Children {
			if isSlottable(c) {
				base = append(base, c)
			}
		}
	}
	var out []*dom.Node
	for _, nd := range base {
		if nd.Tag == "slot" && isElementNode(nd) && shadowRootOf(nd) != nil && !active[nd] {
			out = append(out, b.flattenSlot(nd, active)...)
			continue
		}
		out = append(out, nd)
	}
	return out
}

// findAssignedSlot is the DOM "find a slot" for n (open or closed):
// the slot of n's parent host's shadow tree n is assigned to, or nil.
func (b *docBinding) findAssignedSlot(n *dom.Node) *dom.Node {
	p := n.Parent
	if p == nil || p.ShadowRoot == nil || !isSlottable(n) {
		return nil
	}
	root := p.ShadowRoot
	if root.SlotAssignment == "manual" {
		if b.shadow == nil {
			return nil
		}
		if s := b.shadow.manualOf[n]; s != nil && shadowRootOf(s) == root {
			return s
		}
		return nil
	}
	name := slotNameOf(n)
	for _, s := range slotsInTreeOrder(root) {
		if s.Attr["name"] == name {
			return s
		}
	}
	return nil
}

// --- slotchange detection (Issue #956) -------------------------------

func (b *docBinding) signalStateOf(slot *dom.Node) slotSignalState {
	return slotSignalState{
		manual:   append([]*dom.Node(nil), slot.ManualAssigned...),
		assigned: b.findSlottables(slot),
	}
}

func sameNodes(a, c []*dom.Node) bool {
	if len(a) != len(c) {
		return false
	}
	for i := range a {
		if a[i] != c[i] {
			return false
		}
	}
	return true
}

// treeOrderedSlots orders slots per shadow tree in tree order:
// the DOM runs "assign slottables for a tree" in tree order, so
// when one operation changes several slots of a tree their
// slotchange signals are appended in tree order, not in the order
// the operation listed them (Issue #956). Roots are visited in
// the order they first appear in slots; slots outside any shadow
// tree keep their input order and go last.
func treeOrderedSlots(slots []*dom.Node) []*dom.Node {
	var out []*dom.Node
	done := map[*dom.Node]bool{}
	var roots []*dom.Node
	for _, s := range slots {
		if r := shadowRootOf(s); r != nil && !done[r] {
			done[r] = true
			roots = append(roots, r)
		}
	}
	inSet := map[*dom.Node]bool{}
	for _, s := range slots {
		inSet[s] = true
	}
	for _, r := range roots {
		for _, s := range slotsInTreeOrder(r) {
			if inSet[s] {
				out = append(out, s)
			}
		}
	}
	for _, s := range slots {
		if shadowRootOf(s) == nil {
			out = append(out, s)
		}
	}
	return out
}

// checkSlotSignals compares each slot with its last snapshot and
// signals a slot change (through slotChanged) for the ones that
// differ: the DOM's "assign slottables for a slot", which signals
// when find slottables no longer matches the stored assigned nodes.
// That general rule — slotchange follows the effective assignment —
// is the DOM's "assign slottables for a slot" behaviour. The manual
// list part is narrower: in a shadow root whose slot assignment is
// "manual" the manually assigned nodes are also compared, so a change
// in the assign() list signals even when the effective assignment
// stays the same, and a slot that gains a node through assign() fires
// before that node is a child of its host. That is the behaviour WPT
// imperative-slot-api-cross-shadow-root.html pins down (Issue #956).
// For a slot whose root is not a manual-mode shadow root (a
// named-mode root, or no shadow tree at all) the manual list is
// ignored, because named distribution never reads it; assign() on
// such a slot therefore never fires. That part follows from the
// distribution rules, not from the WPT case. A slot seen for the
// first time compares against the zero state (empty lists). Slots outside any shadow tree are only signalled when
// they were just removed from one.
func (b *docBinding) checkSlotSignals(slots []*dom.Node, removed map[*dom.Node]bool) {
	st := b.shadow
	if st == nil {
		return
	}
	for _, slot := range slots {
		cur := b.signalStateOf(slot)
		prev := st.signal[slot]
		root := shadowRootOf(slot)
		changed := !sameNodes(prev.assigned, cur.assigned)
		if root != nil && root.SlotAssignment == "manual" && !sameNodes(prev.manual, cur.manual) {
			changed = true
		}
		st.signal[slot] = cur
		if changed && (root != nil || removed[slot]) && b.slotChanged != nil {
			b.slotChanged(slot)
		}
	}
}

// noteSlotChange looks at one DOM mutation and checks the slots whose
// assignment it can change: the slots of the affected shadow tree and
// the slots removed by it. Separately, inserting into or removing from
// a slot in a shadow tree whose stored assigned nodes are empty
// changes its fallback content and signals the slot unconditionally
// (the DOM insert and remove algorithms).
func (b *docBinding) noteSlotChange(ev *mutationEvent) {
	st := b.shadow
	if st == nil || len(st.roots) == 0 || ev == nil || ev.Target == nil {
		return
	}
	var roots []*dom.Node
	// With nested shadow trees a change can affect the slots of both
	// the target's own root context and the shadow root of the tree
	// containing it (Issue #956).
	addRoots := func(t *dom.Node) {
		for _, r := range []*dom.Node{rootContext(t), shadowRootOf(t)} {
			if r == nil {
				continue
			}
			dup := false
			for _, x := range roots {
				if x == r {
					dup = true
					break
				}
			}
			if !dup {
				roots = append(roots, r)
			}
		}
	}
	var removedSlots []*dom.Node
	var removed map[*dom.Node]bool
	switch ev.Type {
	case "childList":
		if t := ev.Target; t.Tag == "slot" && isElementNode(t) && shadowRootOf(t) != nil &&
			len(st.signal[t].assigned) == 0 && b.slotChanged != nil {
			b.slotChanged(t)
		}
		addRoots(ev.Target)
		for _, rm := range ev.Removed {
			var walk func(x *dom.Node)
			walk = func(x *dom.Node) {
				if x.Tag == "slot" && isElementNode(x) {
					if removed == nil {
						removed = map[*dom.Node]bool{}
					}
					removed[x] = true
					removedSlots = append(removedSlots, x)
				}
				for _, c := range x.Children {
					walk(c)
				}
			}
			walk(rm)
		}
	case "attributes":
		switch {
		case ev.AttrName == "slot":
			if p := ev.Target.Parent; p != nil && p.ShadowRoot != nil {
				roots = append(roots, p.ShadowRoot)
			}
		case ev.AttrName == "name" && ev.Target.Tag == "slot" && isElementNode(ev.Target):
			addRoots(ev.Target)
		}
	default:
		return
	}
	var slots []*dom.Node
	inSet := map[*dom.Node]bool{}
	add := func(s *dom.Node) {
		if !inSet[s] {
			inSet[s] = true
			slots = append(slots, s)
		}
	}
	for _, r := range roots {
		for _, s := range slotsInTreeOrder(r) {
			add(s)
		}
	}
	for _, s := range removedSlots {
		add(s)
	}
	if len(slots) > 0 {
		b.checkSlotSignals(slots, removed)
	}
}

// snapshotSlotSignals records the current assignment of every slot in
// every shadow tree as the baseline, without signalling.
func (b *docBinding) snapshotSlotSignals() {
	st := b.shadow
	if st == nil {
		return
	}
	for _, root := range st.roots {
		for _, s := range slotsInTreeOrder(root) {
			st.signal[s] = b.signalStateOf(s)
		}
	}
}

// attachDeclarativeShadowRoots turns each parsed <template
// shadowrootmode="open|closed"> under root into a shadow root of its
// parent element, as the HTML parser does for declarative shadow
// roots (Issue #902). The template's contents become the root's
// children and the template itself leaves the tree. A template with an
// invalid mode, a non-element parent, or a parent that already has a
// shadow root stays an ordinary template. shadowrootclonable is
// recorded; shadowrootserializable and shadowrootdelegatesfocus are
// ignored.
func (b *docBinding) attachDeclarativeShadowRoots(root *dom.Node) {
	st := b.shadow
	if st == nil || root == nil {
		return
	}
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		if isHTMLTemplate(x) {
			for _, c := range b.ensureContent(x).Children {
				walk(c)
			}
			return
		}
		for i := 0; i < len(x.Children); {
			c := x.Children[i]
			mode, ok := c.Attr["shadowrootmode"]
			mode = strings.ToLower(mode)
			if c.Tag != "template" || !ok || (mode != "open" && mode != "closed") ||
				!isElementNode(x) || st.roots[x] != nil {
				walk(c)
				i++
				continue
			}
			sr := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
			f := b.ensureContent(c)
			for _, k := range f.Children {
				k.Parent = sr
			}
			sr.Children, f.Children = f.Children, nil
			x.Children = append(x.Children[:i:i], x.Children[i+1:]...)
			c.Parent = nil
			st.roots[x], st.hosts[sr], st.modes[x] = sr, x, mode
			if _, ok := c.Attr["shadowrootclonable"]; ok {
				st.clonable[x] = true
			}
			x.ShadowRoot, sr.ShadowHost = sr, x
			// Nested declarative templates inside the new root.
			for _, k := range sr.Children {
				walk(k)
			}
		}
	}
	walk(root)
}
