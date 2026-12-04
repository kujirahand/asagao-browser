//go:build !asagao_js

// Package jsbind binds a driver.Driver to a dedicated JavaScript
// runtime for control scripts (Issue #287). This stub is compiled
// without the asagao_js tag: there is no JavaScript engine, Enabled
// reports false, and RunFile/RunScript always fail.
package jsbind

import (
	"errors"
	"io"

	"github.com/kujirahand/asagao-browser/internal/driver"
)

// ErrDisabled is returned by the stub binding's run methods.
var ErrDisabled = errors.New("jsbind: JavaScript is disabled in this build")

// Binding is the no-JavaScript binding.
type Binding struct{}

// Enabled reports whether this build can run control scripts.
func Enabled() bool { return false }

// New returns a stub binding.
func New(d *driver.Driver, args []string, stdout, stderr io.Writer) *Binding {
	return &Binding{}
}

// SetDriverFactory is a no-op in the stub binding.
func (b *Binding) SetDriverFactory(f func() (*driver.Driver, error)) {}

// RunScript always fails without a JavaScript engine.
func (b *Binding) RunScript(name, source string) error { return ErrDisabled }

// RunFile always fails without a JavaScript engine.
func (b *Binding) RunFile(path string) error { return ErrDisabled }
