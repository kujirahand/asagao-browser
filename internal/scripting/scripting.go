// Package scripting is the boundary between the browser and a JavaScript
// engine.
//
// Without a build tag the engine is always disabled. The build tag is
// asagao_js rather than js because js collides with GOOS=js (wasm). With
// asagao_js, a goja-backed engine will be used from J-1 onwards; until then
// the tag only selects a stub that is still disabled.
package scripting

// Engine is the interface the rest of the browser uses to run scripts.
// Methods for executing scripts are added in J-1.
type Engine interface {
	// Enabled reports whether scripts can actually run.
	Enabled() bool
}

// New returns the Engine selected by the build tags.
func New() Engine {
	return newEngine()
}
