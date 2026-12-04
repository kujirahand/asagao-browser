package driver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// PollInterval is the wait / implicit-wait polling interval.
const PollInterval = 50 * time.Millisecond

// EnterKey is the Selenium Keys.ENTER code point (U+E007). Sending it
// through SendKeys triggers implicit form submission.
const EnterKey = "\ue007"

// Driver operates one browser tab through Selenium-style methods.
// All methods are synchronous.
type Driver struct {
	tab      *browser.Tab
	implicit time.Duration
	pageLoad time.Duration
	script   time.Duration
	closed   bool
}

// New returns a Driver over tab. The reported pageLoad timeout
// starts at the tab's effective timeout, so getTimeouts never
// disagrees with the actual wait.
func New(tab *browser.Tab) *Driver {
	pl := tab.Timeout
	if pl <= 0 {
		pl = browser.DefaultTimeout
	}
	return &Driver{tab: tab, pageLoad: pl}
}

// Tab returns the underlying tab.
func (d *Driver) Tab() *browser.Tab { return d.tab }

// SetTimeouts sets the implicit wait, the page load (settle) timeout
// and the script timeout. A negative value leaves that timeout alone;
// the implicit wait defaults to 0, as in Selenium.
func (d *Driver) SetTimeouts(implicit, pageLoad, script time.Duration) {
	if implicit >= 0 {
		d.implicit = implicit
	}
	if pageLoad > 0 {
		d.pageLoad = pageLoad
		d.tab.Timeout = pageLoad
	}
	if script >= 0 {
		d.script = script
	}
}

// Timeouts reports the current (implicit, pageLoad, script) timeouts.
func (d *Driver) Timeouts() (time.Duration, time.Duration, time.Duration) {
	return d.implicit, d.pageLoad, d.script
}

// Get loads url (an http(s) URL, a file: URL, or a local file path)
// and waits for its scripts to settle. When the page's scripts are
// still running after the page load timeout, Get returns a
// TimeoutError (Issue #305; earlier versions warned and continued).
func (d *Driver) Get(url string) error {
	d.tab.ResetSettleTimedOut()
	if err := d.tab.Get(url); err != nil {
		return err
	}
	if d.tab.SettleTimedOut() {
		// The load itself already spent the whole page load
		// timeout in its settle wait; AfterAction would only wait
		// the same timeout again (Codex Sol review).
		return d.navResult(nil)
	}
	return d.navResult(d.tab.AfterAction())
}

// navResult converts the tab's settle-timeout record into a
// TimeoutError for the navigation methods (Get, Back, Forward,
// Refresh), matching Selenium's page load timeout behaviour. Other
// actions (clicks, script execution) keep the warn-and-continue
// behaviour, so they do not call this.
func (d *Driver) navResult(err error) error {
	if err != nil {
		return err
	}
	if d.tab.SettleTimedOut() {
		return newError(TimeoutError, "page load timed out after %v", d.pageLoad)
	}
	return nil
}

// CurrentURL returns the current URL.
func (d *Driver) CurrentURL() string { return d.tab.CurrentURL() }

// Title returns the document title.
func (d *Driver) Title() string { return d.tab.Title() }

// PageSource returns the current DOM as HTML.
func (d *Driver) PageSource() string { return d.tab.PageSource() }

// Back goes back one history entry, then follows any navigation
// the landed page's scripts request, like Get does.
func (d *Driver) Back() error {
	d.tab.ResetSettleTimedOut()
	if err := d.tab.Back(); err != nil {
		return err
	}
	if d.tab.SettleTimedOut() {
		// The load itself already spent the whole page load
		// timeout in its settle wait; AfterAction would only wait
		// the same timeout again (Codex Sol review).
		return d.navResult(nil)
	}
	return d.navResult(d.tab.AfterAction())
}

// Forward goes forward one history entry, then follows any
// script-requested navigation, like Back.
func (d *Driver) Forward() error {
	d.tab.ResetSettleTimedOut()
	if err := d.tab.Forward(); err != nil {
		return err
	}
	if d.tab.SettleTimedOut() {
		// The load itself already spent the whole page load
		// timeout in its settle wait; AfterAction would only wait
		// the same timeout again (Codex Sol review).
		return d.navResult(nil)
	}
	return d.navResult(d.tab.AfterAction())
}

// Refresh reloads the current page, then follows any
// script-requested navigation, like Back.
func (d *Driver) Refresh() error {
	d.tab.ResetSettleTimedOut()
	if err := d.tab.Refresh(); err != nil {
		return err
	}
	if d.tab.SettleTimedOut() {
		// The load itself already spent the whole page load
		// timeout in its settle wait; AfterAction would only wait
		// the same timeout again (Codex Sol review).
		return d.navResult(nil)
	}
	return d.navResult(d.tab.AfterAction())
}

// Quit closes the tab.
func (d *Driver) Quit() {
	if d.closed {
		return
	}
	d.closed = true
	d.tab.Close()
}

// docRoot returns the current document root element inside a Sync.
func (d *Driver) docRoot() *dom.Node {
	doc := d.tab.Doc()
	if doc == nil || doc.Body == nil {
		return nil
	}
	return dom.RootOf(doc.Body)
}

// FindElement returns the first element matching loc, waiting up to
// the implicit timeout for one to appear.
func (d *Driver) FindElement(loc Locator) (*Element, error) {
	els, err := d.find(loc, nil, true)
	if err != nil {
		return nil, err
	}
	if len(els) == 0 {
		return nil, noSuchElement(loc)
	}
	return els[0], nil
}

// FindElements returns every element matching loc (possibly none),
// waiting up to the implicit timeout for at least one to appear.
func (d *Driver) FindElements(loc Locator) ([]*Element, error) {
	return d.find(loc, nil, false)
}

// find is the shared search. scope is nil for the whole document or
// the scoping element. When single is true the implicit wait applies
// until at least one match exists.
func (d *Driver) find(loc Locator, scope *Element, single bool) ([]*Element, error) {
	deadline := time.Now().Add(d.implicit)
	for {
		els, err := d.findOnce(loc, scope)
		if err != nil {
			return nil, err
		}
		if len(els) > 0 || time.Now().After(deadline) {
			return els, nil
		}
		time.Sleep(PollInterval)
	}
}

func (d *Driver) findOnce(loc Locator, scope *Element) ([]*Element, error) {
	if d.tab.Doc() == nil {
		return nil, newError(NoSuchWindowError, "no page is loaded")
	}
	var nodes []*dom.Node
	var err error
	gen := d.tab.Gen()
	d.tab.Session().Sync(func() {
		var root *dom.Node
		includeSelf := true
		if scope != nil {
			root = scope.node
			includeSelf = false
		} else {
			root = d.docRoot()
		}
		if root == nil {
			return
		}
		nodes, err = findAll(root, loc, includeSelf)
	})
	if err != nil {
		return nil, err
	}
	out := make([]*Element, len(nodes))
	for i, n := range nodes {
		out[i] = &Element{d: d, node: n, gen: gen}
	}
	return out, nil
}

// ExecuteScript runs src in the page (it may use return) with the
// given arguments and returns the result as a Go value (nil, bool,
// float64, string, []any or map[string]any). Arguments are
// JSON-round-trippable values; an *Element among them (also nested
// in slices and maps) is passed as the page's own element object,
// and a script that returns an element (or an array containing
// elements) yields *Element values back — see scriptargs.go for the
// marker bridging. A page exception becomes a JavascriptError. A
// script-requested navigation is followed before returning.
func (d *Driver) ExecuteScript(src string, args ...any) (any, error) {
	sess := d.tab.Session()
	if sess == nil {
		return nil, newError(NoSuchWindowError, "no page is loaded")
	}
	prep := &scriptPrep{d: d}
	argsExpr, err := prep.argsExpr(args)
	if err != nil {
		return nil, err
	}
	defer prep.unmark()
	v, has, err := sess.Eval(wrapScript(src, argsExpr), "executeScript")
	if err != nil {
		return nil, newError(JavascriptError, "%v", err)
	}
	var out any
	if has && v != "" && v != "undefined" {
		if err := json.Unmarshal([]byte(v), &out); err != nil {
			return nil, newError(JavascriptError, "script result is not JSON: %q", v)
		}
		out = prep.resolveValue(out)
	}
	if navErr := d.tab.AfterAction(); navErr != nil {
		return nil, navErr
	}
	return out, nil
}

// TakeScreenshot returns the current page as PNG bytes.
func (d *Driver) TakeScreenshot() ([]byte, error) {
	b, err := d.tab.ScreenshotPNG()
	if err != nil {
		return nil, err
	}
	return b, nil
}

// SaveScreenshot writes TakeScreenshot's PNG to path.
func (d *Driver) SaveScreenshot(path string) error {
	b, err := d.TakeScreenshot()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// wrapActivationError turns a browser activation failure into the
// Selenium-named kind scripts expect.
func wrapActivationError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, browser.ErrUnsupportedSubmit) {
		return newError(UnsupportedOperationError, "%v", err)
	}
	return err
}

// describe builds a short element description for error messages.
func describe(n *dom.Node) string {
	var sb strings.Builder
	sb.WriteString("<")
	sb.WriteString(n.Tag)
	if id := n.Attr["id"]; id != "" {
		fmt.Fprintf(&sb, " id=%q", id)
	}
	if name := n.Attr["name"]; name != "" {
		fmt.Fprintf(&sb, " name=%q", name)
	}
	sb.WriteString(">")
	return sb.String()
}
