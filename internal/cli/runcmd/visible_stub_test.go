//go:build !browser

package runcmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunVisibleStub(t *testing.T) {
	var stderr bytes.Buffer
	ran := false
	code := runVisible(func() int { ran = true; return 0 }, nil, &stderr, func() {})
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if ran {
		t.Error("the stub must not run the script")
	}
	if !strings.Contains(stderr.String(), "-visible needs the browser build") {
		t.Errorf("stderr = %q", stderr.String())
	}
}
