//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Trusted Types (Issue #958): the trustedTypes factory
// (TrustedTypePolicyFactory), policies (TrustedTypePolicy), the
// TrustedHTML / TrustedScript / TrustedScriptURL string types and the
// opaque TrustedHTMLParserOptions, and their use by the HTML sinks.
//
// Whether a sink requires trusted types is a CSP question in the spec
// (require-trusted-types-for 'script'). asagao has no CSP engine, so
// the session decides once, at install time, from the document's
// <meta http-equiv="Content-Security-Policy"> elements; a meta can
// only express an enforcing policy, so the disposition is always
// "enforce". HTTP-header CSP and metas inserted later are out of
// scope. Without such a meta every sink keeps its behaviour from
// before Trusted Types: the compliant-* algorithms return at once
// (a TrustedHTMLParserOptions argument is still honoured).
//
// The sinks:
//
//   - the safe HTML insertion methods (setHTML, appendHTML, ...,
//     Document.parseHTML) run no compliant-* algorithm and never call a
//     default policy: they only take a sanitizer config from the
//     options, a TrustedHTMLParserOptions contributing its stored
//     configuration (in any document, required or not);
//   - the Unsafe variants (and Document.parseHTMLUnsafe) run "get
//     trusted type compliant input" with the author's options;
//   - the legacy sinks (innerHTML, outerHTML, insertAdjacentHTML,
//     Range.createContextualFragment) run it too, with UA-built initial
//     options ({runScripts: false}, or true for a contextual fragment)
//     and optionsFromAuthor false. In an XML document only the
//     compliant string applies to them.
//
// When the resolved options are a TrustedHTMLParserOptions, the markup
// is the stringified input (a default policy's createHTML is skipped),
// and its stored sanitizer configuration and runScripts decide the
// parse: the safe methods clone the configuration and remove unsafe
// content from it (the "default" preset without one), the others use
// it as is (no sanitizing without one). The stored configuration is a
// copy, so changing the dictionary or Sanitizer a policy returned has
// no effect afterwards (WPT sethtml-with-trustedtypes-immutable.html).
//
// Policy callback exceptions propagate to the caller unchanged.
// getPropertyType / getAttributeType and the trusted-types CSP
// directive (policy name allow-lists) are not implemented.

const (
	ttKindHTML          = "TrustedHTML"
	ttKindScript        = "TrustedScript"
	ttKindScriptURL     = "TrustedScriptURL"
	ttKindParserOptions = "TrustedHTMLParserOptions"
)

// ttState is a session's Trusted Types state.
type ttState struct {
	// required is set when the document requires trusted types (an
	// enforcing require-trusted-types-for 'script' meta).
	required bool
	// def is the default policy (nil until one named "default" is
	// created) and defObj its JS object.
	def    *ttPolicy
	defObj jswani.Value
	// emptyHTML / emptyScript are trustedTypes.emptyHTML / emptyScript.
	emptyHTML   jswani.Value
	emptyScript jswani.Value
	// protoOptions is TrustedHTMLParserOptions.prototype; protos are
	// the string types' prototypes by kind.
	protoOptions *jswani.Object
	protos       map[string]*jswani.Object
	// sanProto is Sanitizer.prototype, for the Sanitizer objects of a
	// createParserOptions callback argument.
	sanProto *jswani.Object
}

// ttPolicy is a TrustedTypePolicy: its name and the options'
// callbacks (undefined when absent).
type ttPolicy struct {
	name                string
	createHTML          jswani.Value
	createScript        jswani.Value
	createScriptURL     jswani.Value
	createParserOptions jswani.Value
}

// ttString is the data of a TrustedHTML, TrustedScript or
// TrustedScriptURL; kind is the interface name.
type ttString struct{ kind, data string }

// ttOptions is the internal state of a TrustedHTMLParserOptions: the
// sanitizer configuration (a copy; nil when hasSan is false) and
// runScripts.
type ttOptions struct {
	hasSan     bool
	cfg        *sanitizerConfig
	runScripts bool
}

func ttAbsent(v jswani.Value) bool { return sanAbsent(v) || jswani.IsNull(v) }

// ttMethodFor is the policy callback member (and policy method) that
// creates kind.
func ttMethodFor(kind string) string {
	switch kind {
	case ttKindHTML:
		return "createHTML"
	case ttKindScript:
		return "createScript"
	case ttKindScriptURL:
		return "createScriptURL"
	}
	return "createParserOptions"
}

func (p *ttPolicy) callback(kind string) jswani.Value {
	switch kind {
	case ttKindHTML:
		return p.createHTML
	case ttKindScript:
		return p.createScript
	case ttKindScriptURL:
		return p.createScriptURL
	}
	return p.createParserOptions
}

// ttValidPolicyName checks a name against the policy-name grammar:
// one or more of ALPHA / DIGIT / "-#=_/@.%".
func ttValidPolicyName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		case strings.IndexByte("-#=_/@.%", c) >= 0:
		default:
			return false
		}
	}
	return true
}

// ttSinkCtx is the TypeError prefix for a sink name such as
// "Element setHTML".
func ttSinkCtx(sink string) string {
	if i := strings.IndexByte(sink, ' '); i >= 0 {
		return "Failed to execute '" + sink[i+1:] + "' on '" + sink[:i] + "': "
	}
	return "Failed to execute '" + sink + "': "
}

// sanitizerConfigEmpty reports whether a SanitizerConfig dictionary,
// as read and before canonicalization, has no members: {} (or null)
// needs no vetting.
func sanitizerConfigEmpty(c *sanitizerConfig) bool {
	return !c.elements.ok && !c.removeElements.ok && !c.replaceWithChildrenElements.ok &&
		!c.processingInstructions.ok && !c.removeProcessingInstructions.ok &&
		!c.attributes.ok && !c.removeAttributes.ok &&
		!c.comments.ok && !c.dataAttributes.ok && !c.javascriptURLs.ok
}

// ttRequiredByMeta reports whether the tree under root has a
// <meta http-equiv="Content-Security-Policy"> whose content has a
// require-trusted-types-for directive listing 'script'.
func ttRequiredByMeta(root *dom.Node) bool {
	found := false
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if found || n == nil {
			return
		}
		if isElementNode(n) && n.Tag == "meta" {
			var equiv, content string
			for _, a := range n.AttrEntries() {
				switch {
				case strings.EqualFold(a.Name, "http-equiv"):
					equiv = a.Value
				case strings.EqualFold(a.Name, "content"):
					content = a.Value
				}
			}
			if strings.EqualFold(strings.TrimSpace(equiv), "content-security-policy") {
				for _, d := range strings.Split(content, ";") {
					f := strings.Fields(d)
					if len(f) == 0 || strings.ToLower(f[0]) != "require-trusted-types-for" {
						continue
					}
					for _, tok := range f[1:] {
						if strings.EqualFold(tok, "'script'") {
							found = true
							return
						}
					}
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return found
}

// ttDocumentRoot is the root of the session document's tree.
func (s *jswaniSession) ttDocumentRoot() *dom.Node {
	if s.b != nil && s.b.root != nil {
		return s.b.root
	}
	if s.doc == nil || s.doc.Body == nil {
		return nil
	}
	r := s.doc.Body
	for r.Parent != nil {
		r = r.Parent
	}
	return r
}

// --- objects --------------------------------------------------------

func (s *jswaniSession) ttNewString(kind, data string) jswani.Value {
	o := s.vm.NewObject()
	_ = o.SetPrototype(s.tt.protos[kind])
	s.setHandle(o, &ttString{kind: kind, data: data})
	return o.Val()
}

func (s *jswaniSession) ttNewOptions(h *ttOptions) jswani.Value {
	o := s.vm.NewObject()
	_ = o.SetPrototype(s.tt.protoOptions)
	s.setHandle(o, h)
	return o.Val()
}

// ttNewSanitizer wraps cfg as a Sanitizer object.
func (s *jswaniSession) ttNewSanitizer(cfg *sanitizerConfig) jswani.Value {
	o := s.vm.NewObject()
	if s.tt.sanProto != nil {
		_ = o.SetPrototype(s.tt.sanProto)
	}
	s.setHandle(o, cfg)
	return o.Val()
}

func (s *jswaniSession) ttStringOf(v jswani.Value) *ttString {
	h, _ := s.handleOf(v).(*ttString)
	return h
}

func (s *jswaniSession) ttOptionsOf(v jswani.Value) *ttOptions {
	h, _ := s.handleOf(v).(*ttOptions)
	return h
}

func (s *jswaniSession) ttPolicyOf(v jswani.Value) *ttPolicy {
	h, _ := s.handleOf(v).(*ttPolicy)
	return h
}

// --- the interfaces -------------------------------------------------

// installTrustedTypes defines the Trusted Types interfaces and the
// trustedTypes factory (Issue #958), decides whether the document
// requires trusted types and hands the sink hooks to the document
// binding. It runs after installSanitizer, whose Sanitizer prototype
// it uses.
func (s *jswaniSession) installTrustedTypes() {
	vm := s.vm
	tt := &ttState{protos: map[string]*jswani.Object{}}
	s.tt = tt
	tagFn, err := vm.RunString(`(function (p, tag) {
  Object.defineProperty(p, Symbol.toStringTag,
    { value: tag, writable: false, enumerable: false, configurable: true });
})`)
	if err != nil {
		panic(err)
	}
	setTag, _ := jswani.AssertFunction(tagFn)
	for _, kind := range []string{ttKindHTML, ttKindScript, ttKindScriptURL} {
		proto := s.illegalConstructor(kind)
		tt.protos[kind] = proto
		// The stringifier (and toJSON) return the data.
		data := func(call jswani.FunctionCall) jswani.Value {
			ts := s.ttStringOf(call.This)
			if ts == nil || ts.kind != kind {
				panic(vm.NewTypeError("Illegal invocation"))
			}
			return vm.ToValue(ts.data)
		}
		_ = proto.Set("toString", data)
		_ = proto.Set("toJSON", data)
		if _, err := setTag(jswani.Undefined(), proto.Val(), vm.ToValue(kind)); err != nil {
			panic(err)
		}
	}
	// TrustedHTMLParserOptions is opaque: its prototype keeps only the
	// constructor.
	tt.protoOptions = s.illegalConstructor(ttKindParserOptions)
	if c, ok := vm.GlobalObject().Get("Sanitizer").AsObject(); ok {
		tt.sanProto, _ = c.Get("prototype").AsObject()
	}

	f := vm.NewObject()
	_ = f.Set("createPolicy", func(call jswani.FunctionCall) jswani.Value {
		return s.ttCreatePolicy(call)
	})
	for name, kind := range map[string]string{"isHTML": ttKindHTML, "isScript": ttKindScript, "isScriptURL": ttKindScriptURL} {
		_ = f.Set(name, func(call jswani.FunctionCall) jswani.Value {
			ts := s.ttStringOf(call.Argument(0))
			return vm.ToValue(ts != nil && ts.kind == kind)
		})
	}
	tt.emptyHTML = s.ttNewString(ttKindHTML, "")
	tt.emptyScript = s.ttNewString(ttKindScript, "")
	_ = f.DefineDataProperty("emptyHTML", tt.emptyHTML, jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	_ = f.DefineDataProperty("emptyScript", tt.emptyScript, jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	_ = f.DefineAccessorProperty("defaultPolicy", vm.ToValue(func() jswani.Value {
		if tt.def == nil {
			return jswani.Null()
		}
		return tt.defObj
	}), jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	// window is the global object, so this is window.trustedTypes too.
	_ = vm.Set("trustedTypes", f)

	tt.required = ttRequiredByMeta(s.ttDocumentRoot())
	if s.b != nil {
		s.b.ttHTML = s.ttHTMLSink
		s.b.ttStream = s.ttStreamSink
		s.b.ttLegacy = s.ttLegacySink
	}
}

// ttCreatePolicy is trustedTypes.createPolicy(policyName, policyOptions)
// ("create a trusted type policy"). Without CSP trusted-types directive
// support every name is allowed, duplicates included; only a second
// "default" policy is refused.
func (s *jswaniSession) ttCreatePolicy(call jswani.FunctionCall) jswani.Value {
	vm := s.vm
	const ctx = "Failed to execute 'createPolicy' on 'TrustedTypePolicyFactory': "
	r := sanitizerReader{s: s, ctx: ctx}
	if len(call.Arguments) < 1 {
		r.fail("1 argument required, but only 0 present.")
	}
	// The arguments convert first: the name, then the options
	// dictionary, its members in lexicographic order.
	name := call.Argument(0).String()
	o := r.dict(call.Argument(1), "TrustedTypePolicyOptions")
	p := &ttPolicy{name: name}
	member := func(key string) jswani.Value {
		v := sanMember(o, key)
		if ttAbsent(v) {
			return jswani.Undefined()
		}
		if _, ok := jswani.AssertFunction(v); !ok {
			r.fail("Failed to read the '" + key + "' property from 'TrustedTypePolicyOptions': The provided value is not a function.")
		}
		return v
	}
	p.createHTML = member("createHTML")
	p.createParserOptions = member("createParserOptions")
	p.createScript = member("createScript")
	p.createScriptURL = member("createScriptURL")
	if name == "default" && s.tt.def != nil {
		r.fail("Policy with name \"default\" already exists.")
	}
	if !ttValidPolicyName(name) {
		r.fail("Policy name \"" + name + "\" is not a valid policy name.")
	}

	po := vm.NewObject()
	_ = po.DefineDataProperty("name", vm.ToValue(name), jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	for _, kind := range []string{ttKindHTML, ttKindScript, ttKindScriptURL} {
		method := ttMethodFor(kind)
		_ = po.Set(method, func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 1 {
				panic(vm.NewTypeError("%s", "Failed to execute '"+method+"' on 'TrustedTypePolicy': 1 argument required, but only 0 present."))
			}
			// "Create a trusted type": a null or undefined policy value
			// is the empty string.
			input := vm.ToValue(call.Argument(0).String())
			v, _ := s.ttPolicyValue(p, kind, input, call.Arguments[1:], true)
			data := ""
			if !ttAbsent(v) {
				data = v.String()
			}
			return s.ttNewString(kind, data)
		})
	}
	_ = po.Set("createParserOptions", func(call jswani.FunctionCall) jswani.Value {
		var args []jswani.Value
		if len(call.Arguments) > 1 {
			args = call.Arguments[1:]
		}
		v, _ := s.ttPolicyValue(p, ttKindParserOptions, call.Argument(0), args, true)
		return s.ttNewOptions(s.ttWrapOptions(v, "Failed to execute 'createParserOptions' on 'TrustedTypePolicy': "))
	})
	s.setHandle(po, p)
	if name == "default" {
		s.tt.def = p
		s.tt.defObj = po.Val()
	}
	return po.Val()
}

// --- the algorithms -------------------------------------------------

// ttPolicyValue is "get trusted type policy value": it calls p's
// callback for kind with value and args, converting value with "create
// a parser options callback argument" first for parser options.
// present is false when p has no such callback and throwIfMissing is
// unset; with throwIfMissing set that is a TypeError. Exceptions from
// the callback propagate.
func (s *jswaniSession) ttPolicyValue(p *ttPolicy, kind string, value jswani.Value, args []jswani.Value, throwIfMissing bool) (result jswani.Value, present bool) {
	method := ttMethodFor(kind)
	cb := p.callback(kind)
	if ttAbsent(cb) {
		if throwIfMissing {
			panic(s.vm.NewTypeError("%s", "Failed to execute '"+method+"' on 'TrustedTypePolicy': Policy \""+p.name+"\" does not specify a '"+method+"' callback."))
		}
		return jswani.Value{}, false
	}
	if kind == ttKindParserOptions {
		value = s.ttCallbackArgument(value, "Failed to execute '"+method+"' on 'TrustedTypePolicy': ")
	}
	fn, _ := jswani.AssertFunction(cb)
	res, err := fn(jswani.Undefined(), append([]jswani.Value{value}, args...)...)
	if err != nil {
		panic(err)
	}
	return res, true
}

// ttCallbackArgument is "create a parser options callback argument":
// a fresh {runScripts, sanitizer} object whose Sanitizer is a new one
// over a copy of the options' configuration, so the policy cannot
// change the caller's objects through it.
func (s *jswaniSession) ttCallbackArgument(options jswani.Value, ctx string) jswani.Value {
	o := sanitizerReader{s: s, ctx: ctx}.dict(options, "SetHTMLUnsafeOptions")
	arg := s.vm.NewObject()
	run := sanMember(o, "runScripts")
	_ = arg.Set("runScripts", !sanAbsent(run) && run.ToBoolean())
	if spec := sanMember(o, "sanitizer"); !sanAbsent(spec) {
		_ = arg.Set("sanitizer", s.ttNewSanitizer(s.sanitizerConfigFrom(spec, true, ctx)))
	}
	return arg.Val()
}

// ttNeedsVetting is "parser options need vetting": runScripts true,
// or a sanitizer that is not an empty configuration (a Sanitizer
// instance and the "default" preset always count).
func (s *jswaniSession) ttNeedsVetting(options jswani.Value, ctx string) bool {
	if ttAbsent(options) {
		return false
	}
	o, ok := options.AsObject()
	if !ok {
		return false
	}
	if run := o.Get("runScripts"); !sanAbsent(run) && run.ToBoolean() {
		return true
	}
	spec := o.Get("sanitizer")
	if sanAbsent(spec) {
		return false
	}
	if _, ok := s.handleOf(spec).(*sanitizerConfig); ok {
		return true
	}
	if sanIsPrimitive(spec) {
		return true
	}
	return !sanitizerConfigEmpty(sanitizerReader{s: s, ctx: ctx}.config(spec))
}

// ttWrapOptions builds a TrustedHTMLParserOptions' state from a
// policy's createParserOptions result: a copy of its sanitizer's
// configuration and its runScripts. A null, undefined or non-object
// result is a TypeError.
func (s *jswaniSession) ttWrapOptions(v jswani.Value, ctx string) *ttOptions {
	if ttAbsent(v) {
		panic(s.vm.NewTypeError("%s", ctx+"The policy's createParserOptions returned null or undefined."))
	}
	if h := s.ttOptionsOf(v); h != nil {
		c := *h
		if c.cfg != nil {
			c.cfg = c.cfg.clone()
		}
		return &c
	}
	o, ok := v.AsObject()
	if !ok {
		panic(s.vm.NewTypeError("%s", ctx+"The policy's createParserOptions did not return an object."))
	}
	h := &ttOptions{}
	if run := o.Get("runScripts"); !sanAbsent(run) {
		h.runScripts = run.ToBoolean()
	}
	if spec := o.Get("sanitizer"); !sanAbsent(spec) {
		h.hasSan = true
		h.cfg = s.sanitizerConfigFrom(spec, true, ctx)
	}
	return h
}

// ttCompliantParserOptions is "get trusted type compliant parser
// options": a TrustedHTMLParserOptions is returned as is, and so are
// the options when trusted types are not required. Otherwise the
// default policy's createParserOptions, if any, turns them into a new
// TrustedHTMLParserOptions; author options that need vetting without
// such a policy, and a null or undefined policy value, are TypeErrors
// (the disposition is always "enforce").
func (s *jswaniSession) ttCompliantParserOptions(options jswani.Value, sink string, optionsFromAuthor bool) jswani.Value {
	if s.ttOptionsOf(options) != nil || !s.tt.required {
		return options
	}
	ctx := ttSinkCtx(sink)
	requirePolicy := optionsFromAuthor && s.ttNeedsVetting(options, ctx)
	def := s.tt.def
	if def == nil || ttAbsent(def.createParserOptions) {
		if requirePolicy {
			panic(s.vm.NewTypeError("%s", ctx+"This document requires 'TrustedHTMLParserOptions' for these options."))
		}
		return options
	}
	result, _ := s.ttPolicyValue(def, ttKindParserOptions, options,
		[]jswani.Value{s.vm.ToValue(ttKindParserOptions), s.vm.ToValue(sink)}, false)
	if ttAbsent(result) {
		panic(s.vm.NewTypeError("%s", ctx+"The default policy's createParserOptions returned null or undefined."))
	}
	return s.ttNewOptions(s.ttWrapOptions(result, ctx))
}

// ttCompliantString is "get trusted type compliant string" for
// TrustedHTML: str is input stringified. A TrustedHTML gives its data;
// when trusted types are required any other value goes through the
// default policy's createHTML, and no policy (or callback) or a null
// or undefined result is a TypeError.
func (s *jswaniSession) ttCompliantString(input jswani.Value, str, sink string) string {
	if ts := s.ttStringOf(input); ts != nil && ts.kind == ttKindHTML {
		return ts.data
	}
	if !s.tt.required {
		return str
	}
	ctx := ttSinkCtx(sink)
	def := s.tt.def
	if def == nil || ttAbsent(def.createHTML) {
		panic(s.vm.NewTypeError("%s", ctx+"This document requires 'TrustedHTML' assignment."))
	}
	result, _ := s.ttPolicyValue(def, ttKindHTML, s.vm.ToValue(str),
		[]jswani.Value{s.vm.ToValue(ttKindHTML), s.vm.ToValue(sink)}, false)
	if ttAbsent(result) {
		panic(s.vm.NewTypeError("%s", ctx+"This document requires 'TrustedHTML' assignment."))
	}
	return result.String()
}

// ttCompliantInput is "get trusted type compliant input": for an HTML
// document, compliant parser options that are a
// TrustedHTMLParserOptions win at once, with the stringified input as
// the markup; otherwise the markup is the compliant string and the
// options stay the original ones. str is input stringified.
func (s *jswaniSession) ttCompliantInput(input jswani.Value, str string, options jswani.Value, sink string, optionsFromAuthor, xml bool) (markup string, resolved jswani.Value) {
	if !xml {
		resolved := s.ttCompliantParserOptions(options, sink, optionsFromAuthor)
		if s.ttOptionsOf(resolved) != nil {
			if ts := s.ttStringOf(input); ts != nil && ts.kind == ttKindHTML {
				str = ts.data
			}
			return str, resolved
		}
	}
	return s.ttCompliantString(input, str, sink), options
}

// ttSafeConfig is the configuration a safe method sanitizes with under
// a TrustedHTMLParserOptions: a copy of its configuration, or the
// "default" preset without one, with unsafe content removed.
func (s *jswaniSession) ttSafeConfig(h *ttOptions, ctx string) *sanitizerConfig {
	var c *sanitizerConfig
	if h.hasSan {
		c = h.cfg.clone()
	} else {
		c = s.sanitizerConfigFrom(jswani.Undefined(), false, ctx)
	}
	c.removeUnsafe()
	return c
}

// --- the sink hooks -------------------------------------------------

// ttHTMLSink is docBinding.ttHTML: the Trusted Types step of an HTML
// insertion method (method, e.g. "setHTMLUnsafe") at sink (e.g.
// "Element setHTMLUnsafe"). markup is its first argument stringified.
// A TrustedHTMLParserOptions argument is honoured in any document; the
// safe methods consult no policy at all.
func (s *jswaniSession) ttHTMLSink(call jswani.FunctionCall, markup string, unsafe bool, method, sink string) (string, *sanitizerConfig, bool, bool) {
	raw, options := call.Argument(0), call.Argument(1)
	h := s.ttOptionsOf(options)
	if !unsafe {
		if h != nil {
			return markup, s.ttSafeConfig(h, "Failed to execute '"+method+"': "), false, true
		}
		return markup, nil, false, false
	}
	if h != nil {
		return markup, h.cfg, h.runScripts, true
	}
	if !s.tt.required {
		return markup, nil, false, false
	}
	m, resolved := s.ttCompliantInput(raw, markup, options, sink, true, false)
	if h := s.ttOptionsOf(resolved); h != nil {
		return m, h.cfg, h.runScripts, true
	}
	return m, nil, false, false
}

// ttStreamSink is docBinding.ttStream: the Trusted Types step of a
// streaming insertion method (Issue #972), whose options are its first
// argument. Like ttHTMLSink, except that with no markup there is no
// string to vet: in an enforcing document an Unsafe method needs
// options that resolve to a TrustedHTMLParserOptions, and throws at
// call time otherwise, before the target is touched.
func (s *jswaniSession) ttStreamSink(call jswani.FunctionCall, unsafe bool, method, sink string) (*sanitizerConfig, bool, bool) {
	options := call.Argument(0)
	h := s.ttOptionsOf(options)
	if !unsafe {
		if h != nil {
			return s.ttSafeConfig(h, "Failed to execute '"+method+"': "), false, true
		}
		return nil, false, false
	}
	if h != nil {
		return h.cfg, h.runScripts, true
	}
	if !s.tt.required {
		return nil, false, false
	}
	resolved := s.ttCompliantParserOptions(options, sink, true)
	if h := s.ttOptionsOf(resolved); h != nil {
		return h.cfg, h.runScripts, true
	}
	panic(s.vm.NewTypeError("%s", ttSinkCtx(sink)+"This document requires 'TrustedHTMLParserOptions' for these options."))
}

// ttLegacySink is docBinding.ttLegacy: the Trusted Types step of a
// legacy sink whose value raw (str stringified) is parsed in n's
// context. runDefault is the UA-built options' runScripts.
func (s *jswaniSession) ttLegacySink(b *docBinding, raw jswani.Value, str string, n *dom.Node, sink string, runDefault bool) (string, *sanitizerConfig, bool, bool) {
	if !s.tt.required {
		return str, nil, runDefault, false
	}
	init := s.vm.NewObject()
	_ = init.Set("runScripts", runDefault)
	m, resolved := s.ttCompliantInput(raw, str, init.Val(), sink, false, b.inXMLDoc(n))
	if h := s.ttOptionsOf(resolved); h != nil {
		return m, h.cfg, h.runScripts, true
	}
	return m, nil, runDefault, true
}
