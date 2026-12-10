package browser

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// WaitOptions configures how headless commands (render, query) wait for a
// page to be ready after the initial load (Issue #650).
//
// When none of Selector, Script or Delay is set, WaitPage falls back to
// WaitSettle using Timeout and Settle. When at least one explicit wait
// condition is set, WaitPage evaluates them in order (Selector, then
// Script, then Delay) instead of waiting for script jobs to settle.
type WaitOptions struct {
	// Selector waits until at least one element in the document matches
	// this CSS selector.
	Selector string
	// Script waits until evaluating this JavaScript expression returns
	// a truthy value. Requires JavaScript.
	Script string
	// Delay sleeps for this fixed duration after any Selector / Script
	// conditions are satisfied.
	Delay time.Duration
	// WaitTimeout bounds Selector and Script waits. When zero, Timeout
	// is used.
	WaitTimeout time.Duration
	// Timeout bounds WaitSettle (and Selector / Script when WaitTimeout
	// is zero).
	Timeout time.Duration
	// Settle is the quiet period for WaitSettle.
	Settle time.Duration
}

// HasExplicitWait reports whether any explicit wait condition is set.
func (o WaitOptions) HasExplicitWait() bool {
	return o.Selector != "" || o.Script != "" || o.Delay > 0
}

// Validate checks the wait flags for invalid or incompatible values.
// runJS is whether the caller enabled JavaScript (not -nojs / -js=false).
func (o WaitOptions) Validate(runJS bool) error {
	if o.Timeout <= 0 {
		return errors.New("-timeout must be positive")
	}
	if o.Settle < 0 {
		return errors.New("-settle must not be negative")
	}
	if o.WaitTimeout < 0 {
		return errors.New("-wait-timeout must not be negative")
	}
	if o.Delay < 0 {
		return errors.New("-wait-ms must not be negative")
	}
	if o.Selector != "" {
		if _, ok := css.CompileSelector(o.Selector); !ok {
			return fmt.Errorf("unsupported or invalid -wait-selector %q", o.Selector)
		}
	}
	if o.Script != "" && !runJS {
		return errors.New("-wait-script requires JavaScript: do not pass -nojs or -js=false")
	}
	return nil
}

// WaitPage waits for the loaded page according to opts.
//
// Without explicit wait conditions it delegates to WaitSettleSession (when
// jsOn is true). With explicit conditions it checks Selector, then Script
// (both sharing the WaitTimeout / Timeout deadline), and finally sleeps for
// Delay.
func WaitPage(doc *dom.Document, sess *scripting.Session, jsOn bool, opts WaitOptions, warn func(string)) error {
	return WaitPageContext(context.Background(), doc, sess, jsOn, opts, warn)
}

// WaitPageContext is WaitPage bounded by ctx (Issue #706).
func WaitPageContext(ctx context.Context, doc *dom.Document, sess *scripting.Session, jsOn bool, opts WaitOptions, warn func(string)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !opts.HasExplicitWait() {
		if jsOn {
			WaitSettleSession(ctx, sess, opts.Timeout, opts.Settle, warn)
		}
		return nil
	}
	if opts.Script != "" && !jsOn {
		return errors.New("-wait-script requires a build with the asagao_js tag")
	}

	limit := opts.WaitTimeout
	if limit <= 0 {
		limit = opts.Timeout
	}
	deadline := time.Now().Add(limit)
	if opts.WaitTimeout <= 0 {
		if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
			deadline = dl
		}
	}

	if opts.Selector != "" {
		matcher, ok := css.CompileSelector(opts.Selector)
		if !ok {
			return fmt.Errorf("unsupported or invalid -wait-selector %q", opts.Selector)
		}
		for {
			found := false
			sess.Sync(func() {
				if doc != nil && doc.Body != nil {
					found = matchesAny(dom.RootOf(doc.Body), matcher)
				}
			})
			if found {
				break
			}
			if !jsOn {
				return fmt.Errorf("-wait-selector %q matched no element (JavaScript is disabled)", opts.Selector)
			}
			if !time.Now().Before(deadline) || ctx.Err() != nil {
				sess.Interrupt()
				return fmt.Errorf("-wait-selector %q timed out after %v", opts.Selector, limit)
			}
			sleepUntilPollContext(ctx, deadline)
		}
	}

	if opts.Script != "" {
		for {
			if ctx.Err() != nil || !time.Now().Before(deadline) {
				sess.Interrupt()
				return fmt.Errorf("-wait-script timed out after %v", limit)
			}
			ok, err := sess.EvalBool(opts.Script, "-wait-script")
			if err != nil {
				return fmt.Errorf("-wait-script: %w", err)
			}
			if ok {
				break
			}
			if !time.Now().Before(deadline) || ctx.Err() != nil {
				sess.Interrupt()
				return fmt.Errorf("-wait-script timed out after %v", limit)
			}
			sleepUntilPollContext(ctx, deadline)
		}
	}

	if opts.Delay > 0 {
		tm := time.NewTimer(opts.Delay)
		defer tm.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tm.C:
		}
	}
	return nil
}

// matchesAny reports whether any element at or below root matches matcher.
func matchesAny(root *dom.Node, matcher *css.Matcher) bool {
	if root == nil {
		return false
	}
	if !root.IsText() && matcher.Matches(root) {
		return true
	}
	for _, ch := range root.Children {
		if matchesAny(ch, matcher) {
			return true
		}
	}
	return false
}

func sleepUntilPollContext(ctx context.Context, deadline time.Time) {
	rem := time.Until(deadline)
	if rem <= 0 {
		return
	}
	if rem > PollInterval {
		rem = PollInterval
	}
	tm := time.NewTimer(rem)
	defer tm.Stop()
	select {
	case <-ctx.Done():
	case <-tm.C:
	}
}
