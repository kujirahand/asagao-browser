//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// Issue #569: the global DOMException constructor. Pages reference
// the bare identifier in error-handling paths (idb wrappers, storage
// quota checks), so its absence turned the original error into a
// ReferenceError.
func TestDOMExceptionGlobal(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, ``), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		console.log("typeof", typeof DOMException);
		var d0 = new DOMException();
		console.log("defaults", JSON.stringify(d0.message), d0.name, d0.code);
		var d1 = new DOMException("boom", "AbortError");
		console.log("abort", d1.message, d1.name, d1.code);
		console.log("codes",
			new DOMException("x", "QuotaExceededError").code,
			new DOMException("x", "NotFoundError").code,
			new DOMException("x", "InvalidStateError").code,
			new DOMException("x", "DataCloneError").code,
			new DOMException("x", "NoSuchName").code);
		console.log("instanceof", d1 instanceof DOMException);
		console.log("tostring", Object.prototype.toString.call(d1));
		console.log("statics", DOMException.INDEX_SIZE_ERR, DOMException.ABORT_ERR,
			DOMException.QUOTA_EXCEEDED_ERR, DOMException.DATA_CLONE_ERR);
		console.log("proto-statics", d1.INDEX_SIZE_ERR, d1.ABORT_ERR);
		try { DOMException("x", "AbortError"); console.log("nonew", "no-throw"); }
		catch (e) { console.log("nonew", e.name, e instanceof TypeError); }
		try { throw new DOMException("thrown", "SecurityError"); }
		catch (e) { console.log("caught", e.name, e.code, e instanceof DOMException); }
	`}})
	s.sync(func() {})
	want := strings.Join([]string{
		"log: typeof function",
		`log: defaults "" Error 0`,
		"log: abort boom AbortError 20",
		"log: codes 22 8 11 25 0",
		"log: instanceof true",
		"log: tostring [object DOMException]",
		"log: statics 1 20 22 25",
		"log: proto-statics 1 20",
		"log: nonew TypeError true",
		"log: caught SecurityError 18 true",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
