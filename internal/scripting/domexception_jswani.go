//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// installDOMException exposes the global DOMException constructor
// (Issue #569). It is defined in JS so that instanceof, the prototype
// chain (Error.prototype) and Symbol.toStringTag behave like the
// browser's; the legacy code table is the WebIDL one.
func (s *jswaniSession) installDOMException() {
	v, err := s.vm.RunString(`(function() {
	var legacy = {
		INDEX_SIZE_ERR: 1, DOMSTRING_SIZE_ERR: 2, HIERARCHY_REQUEST_ERR: 3,
		WRONG_DOCUMENT_ERR: 4, INVALID_CHARACTER_ERR: 5, NO_DATA_ALLOWED_ERR: 6,
		NO_MODIFICATION_ALLOWED_ERR: 7, NOT_FOUND_ERR: 8, NOT_SUPPORTED_ERR: 9,
		INUSE_ATTRIBUTE_ERR: 10, INVALID_STATE_ERR: 11, SYNTAX_ERR: 12,
		INVALID_MODIFICATION_ERR: 13, NAMESPACE_ERR: 14, INVALID_ACCESS_ERR: 15,
		VALIDATION_ERR: 16, TYPE_MISMATCH_ERR: 17, SECURITY_ERR: 18,
		NETWORK_ERR: 19, ABORT_ERR: 20, URL_MISMATCH_ERR: 21,
		QUOTA_EXCEEDED_ERR: 22, TIMEOUT_ERR: 23, INVALID_NODE_TYPE_ERR: 24,
		DATA_CLONE_ERR: 25
	};
	var codes = {
		IndexSizeError: 1, HierarchyRequestError: 3, WrongDocumentError: 4,
		InvalidCharacterError: 5, NoModificationAllowedError: 7, NotFoundError: 8,
		NotSupportedError: 9, InUseAttributeError: 10, InvalidStateError: 11,
		SyntaxError: 12, InvalidModificationError: 13, NamespaceError: 14,
		InvalidAccessError: 15, TypeMismatchError: 17, SecurityError: 18,
		NetworkError: 19, AbortError: 20, URLMismatchError: 21,
		QuotaExceededError: 22, TimeoutError: 23, InvalidNodeTypeError: 24,
		DataCloneError: 25
	};
	function DOMException(message, name) {
		if (!new.target) {
			throw new TypeError("Failed to construct 'DOMException': Please use the 'new' operator, this DOM object constructor cannot be called as a function.");
		}
		this.message = message === undefined ? "" : String(message);
		this.name = name === undefined ? "Error" : String(name);
		this.code = Object.prototype.hasOwnProperty.call(codes, this.name) ? codes[this.name] : 0;
	}
	Object.setPrototypeOf(DOMException.prototype, Error.prototype);
	Object.defineProperty(DOMException.prototype, "constructor",
		{value: DOMException, writable: true, configurable: true, enumerable: false});
	Object.defineProperty(DOMException.prototype, Symbol.toStringTag,
		{value: "DOMException", writable: false, enumerable: false, configurable: true});
	Object.keys(legacy).forEach(function(k) {
		var d = {value: legacy[k], writable: false, enumerable: true, configurable: false};
		Object.defineProperty(DOMException, k, d);
		Object.defineProperty(DOMException.prototype, k, d);
	});
	return DOMException;
})()`)
	if err != nil {
		panic(err)
	}
	_ = s.vm.Set("DOMException", v)
	hv, err := s.vm.RunString(`(function(m, n) { return new DOMException(m, n); })`)
	if err != nil {
		panic(err)
	}
	if fn, ok := jswani.AssertFunction(hv); ok {
		s.domExcMake = fn
	}
}

// domException builds a real DOMException instance, for use as a
// promise rejection or thrown error, so page-side
// `e instanceof DOMException` checks behave as in browsers. Before
// installDOMException has run it falls back to namedError.
func (s *jswaniSession) domException(name, msg string) jswani.Value {
	if s.domExcMake != nil {
		if v, err := s.domExcMake(jswani.Undefined(),
			s.vm.ToValue(msg), s.vm.ToValue(name)); err == nil {
			return v
		}
	}
	return s.namedError(name, msg)
}
