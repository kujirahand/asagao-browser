//go:build !asagao_js

package scripting

import "github.com/kujirahand/html2pdf-go/internal/dom"

// stubEngine is the engine used when the asagao_js tag is absent: scripting
// is always disabled.
type stubEngine struct{}

func newEngine() Engine { return stubEngine{} }

func (stubEngine) Enabled() bool { return false }

func (stubEngine) Run(*dom.Document, []Script, func(level, text string)) {}
