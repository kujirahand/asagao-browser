// Package driver is the protocol-independent Selenium-style API for
// operating an asagao tab from a program (Issue #287): a Driver over
// internal/browser.Tab, Locators, Elements, explicit waits, and the
// Selenium-named error kinds. The JavaScript binding in
// internal/driver/jsbind is a thin skin over this package, and a
// future WebDriver server (stage 2) is expected to be another one.
package driver

import "fmt"

// Error names, matching Selenium's error kinds so scripts can branch
// on error.name exactly as they do with WebDriver.
const (
	NoSuchElementError          = "NoSuchElementError"
	StaleElementReferenceError  = "StaleElementReferenceError"
	TimeoutError                = "TimeoutError"
	ElementNotInteractableError = "ElementNotInteractableError"
	JavascriptError             = "JavascriptError"
	UnsupportedOperationError   = "UnsupportedOperationError"
	InvalidSelectorError        = "InvalidSelectorError"
	InvalidArgumentError        = "InvalidArgumentError"
	InvalidCookieDomainError    = "InvalidCookieDomainError"
	NoSuchWindowError           = "NoSuchWindowError"
	UnknownError                = "UnknownError"
)

// Error is a driver failure. Name is one of the Selenium-style names
// above; scripts see it as error.name.
type Error struct {
	Name string
	Msg  string
}

func (e *Error) Error() string {
	if e.Msg == "" {
		return e.Name
	}
	return e.Name + ": " + e.Msg
}

func newError(name, format string, args ...any) *Error {
	return &Error{Name: name, Msg: fmt.Sprintf(format, args...)}
}

func noSuchElement(loc Locator) *Error {
	return newError(NoSuchElementError, "no element found using %s", loc)
}

func staleElement() *Error {
	return newError(StaleElementReferenceError, "element is no longer attached to the current document")
}

func notInteractable(what string) *Error {
	return newError(ElementNotInteractableError, "%s is not interactable", what)
}

// ErrorName returns the Selenium-style name of err when it is (or
// wraps) a driver *Error, and UnknownError otherwise.
func ErrorName(err error) string {
	for err != nil {
		if e, ok := err.(*Error); ok {
			return e.Name
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			break
		}
		err = u.Unwrap()
	}
	return UnknownError
}
