//go:build asagao_js && quarantine

// Tests in this file are quarantined from the normal CI. The real-heap
// version of TestCallbackJobMemoryDeltaInterruptsOwnGrowth depends on the
// live heap size of the whole process and is unstable (Issue #562). A
// deterministic test with the same name runs in the normal CI; this one is
// kept as an integration check against the real heap and runs only via
// `just test-quarantine`.
package scripting

import (
	"strings"
	"testing"
	"time"
)

// TestCallbackJobMemoryDeltaInterruptsOwnGrowthRealHeap is an integration
// check that depends on the real process heap, so it is not run in the
// normal CI.
func TestCallbackJobMemoryDeltaInterruptsOwnGrowthRealHeap(t *testing.T) {
	ts := newMemTestSession(t, 32<<20)
	ts.run([]Script{{Name: "inline", Source: `
		setTimeout(function() {
			globalThis.keep = globalThis.keep || [];
			for (;;) { keep.push("x".repeat(1 << 20)); }
		}, 1);
		setTimeout(function() { globalThis.keep = null; console.log("after"); }, 2);`}})
	ts.waitJob(t)
	ts.clk.Advance(5 * time.Millisecond)
	ts.waitJob(t)
	ts.waitJob(t)
	out := ts.logs.String()
	if !strings.Contains(out, "memory limit exceeded") {
		t.Errorf("runaway job was not interrupted: %s", out)
	}
	if !strings.Contains(out, "after") {
		t.Errorf("later job did not run: %s", out)
	}
}
