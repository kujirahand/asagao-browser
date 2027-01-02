//go:build asagao_js

package scripting

import (
	"testing"
	"time"
)

// Only the goroutine that registered the wait uses it, for every call that
// waits for the loop, and results still come back (Issue #1004).
func TestHostWait(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	waits := 0
	ts.setHostWait(func(done <-chan struct{}) {
		waits++
		<-done
	})
	ran := false
	ts.sync(func() { ran = true })
	if !ran || waits != 1 {
		t.Fatalf("sync: ran = %v, waits = %d; want true, 1", ran, waits)
	}
	if v, _, err := ts.eval("1+1", "t"); err != nil || v != "2" || waits != 2 {
		t.Fatalf("eval = %q, %v, waits = %d; want 2, nil, 2", v, err, waits)
	}
	other := make(chan struct{})
	go func() {
		defer close(other)
		ts.sync(func() {})
	}()
	select {
	case <-other:
	case <-time.After(5 * time.Second):
		t.Fatal("sync from another goroutine did not return")
	}
	if waits != 2 {
		t.Errorf("another goroutine used the host wait")
	}
	ts.close()
	if waits != 3 {
		t.Errorf("waits after close = %d, want 3", waits)
	}
	if ts.submit(func() {}) {
		t.Error("submit to a closed session reported true")
	}
}
