package netload

import (
	"testing"
	"time"
)

// TestNewClientTimeoutLongEnoughForSlowAnswers pins the page-load
// timeout: DuckDuckGo's anti-bot challenge answer took about 100s
// (Issue #473), so the client timeout must stay comfortably above
// that or the challenge can never be completed in the browser.
func TestNewClientTimeoutLongEnoughForSlowAnswers(t *testing.T) {
	if got := NewClient().Timeout; got != 150*time.Second {
		t.Errorf("NewClient().Timeout = %v, want 150s", got)
	}
}
