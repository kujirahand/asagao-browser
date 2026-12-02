//go:build asagao_js

package scripting

// stubEngine is a placeholder: goja is introduced in J-1, so for now the
// asagao_js build still returns a disabled engine.
type stubEngine struct{}

func newEngine() Engine { return stubEngine{} }

func (stubEngine) Enabled() bool { return false }
