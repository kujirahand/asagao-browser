//go:build asagao_js

package scripting

// functionFallbackSrc wraps the global Function constructor.
//
// MediaWiki's startup script decides whether the browser is capable with
// new Function('try { async function* x() {} } catch {}'). Sobek cannot parse
// async generators and throws "SyntaxError: Async generators are not
// supported yet", so MediaWiki treats the page as incompatible and reverts
// <html> from client-js to client-nojs (Issue #518, Wikipedia's table of
// contents stops working).
//
// The wrapper delegates to the original constructor and returns what it
// returns. Only a SyntaxError whose message says the syntax is "not
// supported" (an engine limitation, not a mistake in the source) yields an
// empty function instead. Every other exception, including a genuine
// SyntaxError such as new Function('!!!'), is rethrown unchanged.
//
// A plain function used with new returns its explicit object result, so one
// body serves both Function(...) and new Function(...). The wrapper shares
// the original prototype, so instanceof Function and fn.constructor keep
// working.
const functionFallbackSrc = `(function () {
  var Orig = Function;
  var Wrapped = function Function(p) {
    try {
      return Orig.apply(undefined, arguments);
    } catch (e) {
      if (e && e.name === 'SyntaxError' && /not supported/i.test(String(e.message))) {
        return Orig();
      }
      throw e;
    }
  };
  Object.setPrototypeOf(Wrapped, Orig);
  Wrapped.prototype = Orig.prototype;
  Object.defineProperty(Orig.prototype, 'constructor', {value: Wrapped, writable: true, configurable: true, enumerable: false});
  Object.defineProperty(globalThis, 'Function', {value: Wrapped, writable: true, configurable: true, enumerable: false});
})();`

// installFunctionFallback replaces the global Function constructor with the
// wrapper above.
func (s *sobekSession) installFunctionFallback() {
	if _, err := s.vm.RunString(functionFallbackSrc); err != nil {
		s.log("error", "Function fallback: "+err.Error())
	}
}
