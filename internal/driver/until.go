package driver

import (
	"strings"
	"time"
)

// Condition is a wait condition: it returns (value, true, nil) when
// satisfied — Wait then returns the value — and (nil, false, nil) to
// keep waiting. An error aborts the wait, except NoSuchElementError
// and StaleElementReferenceError, which mean "not yet".
type Condition func(d *Driver) (any, bool, error)

// Wait polls cond every PollInterval until it is satisfied or
// timeout passes, returning the condition's value. On timeout it
// returns a TimeoutError (with message when given).
func (d *Driver) Wait(cond Condition, timeout time.Duration, message string) (any, error) {
	deadline := time.Now().Add(timeout)
	for {
		v, ok, err := cond(d)
		if err != nil {
			switch ErrorName(err) {
			case NoSuchElementError, StaleElementReferenceError:
				// "not yet": keep waiting.
			default:
				return nil, err
			}
		}
		if ok {
			return v, nil
		}
		if time.Now().After(deadline) {
			msg := "condition was not met within " + timeout.String()
			if message != "" {
				msg = message + ": " + msg
			}
			return nil, newError(TimeoutError, "%s", msg)
		}
		time.Sleep(PollInterval)
	}
}

// ElementLocated is satisfied by the first element matching loc.
func ElementLocated(loc Locator) Condition {
	return func(d *Driver) (any, bool, error) {
		els, err := d.findOnce(loc, nil)
		if err != nil {
			return nil, false, err
		}
		if len(els) == 0 {
			return nil, false, nil
		}
		return els[0], true, nil
	}
}

// ElementIsVisible is satisfied by el once it is displayed; the
// value is el.
func ElementIsVisible(el *Element) Condition {
	return func(d *Driver) (any, bool, error) {
		vis, err := el.IsDisplayed()
		if err != nil {
			return nil, false, err
		}
		return el, vis, nil
	}
}

// ElementTextContains is satisfied when el's text contains s.
func ElementTextContains(el *Element, s string) Condition {
	return func(d *Driver) (any, bool, error) {
		text, err := el.Text()
		if err != nil {
			return nil, false, err
		}
		return el, strings.Contains(text, s), nil
	}
}

// TitleIs is satisfied when the title equals s exactly.
func TitleIs(s string) Condition {
	return func(d *Driver) (any, bool, error) {
		return s, d.Title() == s, nil
	}
}

// TitleContains is satisfied when the title contains s.
func TitleContains(s string) Condition {
	return func(d *Driver) (any, bool, error) {
		t := d.Title()
		return t, strings.Contains(t, s), nil
	}
}

// URLIs is satisfied when the current URL equals s exactly.
func URLIs(s string) Condition {
	return func(d *Driver) (any, bool, error) {
		return s, d.CurrentURL() == s, nil
	}
}

// URLContains is satisfied when the current URL contains s.
func URLContains(s string) Condition {
	return func(d *Driver) (any, bool, error) {
		u := d.CurrentURL()
		return u, strings.Contains(u, s), nil
	}
}

// StalenessOf is satisfied once el's handle has gone stale.
func StalenessOf(el *Element) Condition {
	return func(d *Driver) (any, bool, error) {
		err := el.checkStale()
		if err != nil {
			if ErrorName(err) == StaleElementReferenceError {
				return true, true, nil
			}
			return nil, false, err
		}
		return nil, false, nil
	}
}
