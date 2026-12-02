//go:build !asagao_js

package scripting

// stubEngine is the engine used when the asagao_js tag is absent: scripting
// is always disabled.
type stubEngine struct{}

func newEngine() Engine { return stubEngine{} }

func (stubEngine) Enabled() bool { return false }

func (stubEngine) Run([]Script, func(level, text string)) {}
