//go:build asagao_js

package scripting

// functionFallbackSrc wraps the global Function constructor.
//
// MediaWiki's startup script decides whether the browser is capable with
// new Function('try { async function* x() {} } catch {}'). Jswani cannot parse
// async generators and throws "SyntaxError: Async generators are not
// supported yet", so MediaWiki treats the page as incompatible and reverts
// <html> from client-js to client-nojs (Issue #518, Wikipedia's table of
// contents stops working).
//
// The wrapper delegates to the original constructor and returns what it
// returns. Only the one known engine limitation — a SyntaxError whose
// message says async generators are not supported, for a source that
// actually contains an async generator — yields an empty function
// instead. Every other exception, including a genuine SyntaxError such
// as new Function('!!!') or a malformed async generator, is rethrown
// unchanged. The fallback exists for feature-detection probes (the
// returned function is never called by them); code that really calls
// an async generator still does not work.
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
      var src = arguments.length ? String(arguments[arguments.length - 1]) : '';
      if (e && e.name === 'SyntaxError' &&
          /async generators are not supported/i.test(String(e.message)) &&
          /(^|[^\w$])async\s+(function\s*)?\*/.test(src)) {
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
func (s *jswaniSession) installFunctionFallback() {
	if _, err := s.vm.RunString(functionFallbackSrc); err != nil {
		s.log("error", "Function fallback: "+err.Error())
	}
}
