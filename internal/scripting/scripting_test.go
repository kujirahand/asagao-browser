package scripting

import "testing"

// Until J-1 introduces goja, the engine is disabled with or without the
// asagao_js tag.
func TestNewIsDisabled(t *testing.T) {
	if New().Enabled() {
		t.Error("New().Enabled() = true, want false")
	}
}
