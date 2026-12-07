//go:build asagao_js

package driver_test

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

func mustGet(t *testing.T, d *driver.Driver, url string) {
	t.Helper()
	if err := d.Get(url); err != nil {
		t.Fatalf("Get(%s): %v", url, err)
	}
}

func mustFind(t *testing.T, d *driver.Driver, loc driver.Locator) *driver.Element {
	t.Helper()
	el, err := d.FindElement(loc)
	if err != nil {
		t.Fatalf("FindElement(%s): %v", loc, err)
	}
	return el
}

func TestLoginE2E(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/login.html"))
	if got := d.Title(); got != "Login" {
		t.Errorf("title = %q", got)
	}
	if err := mustFind(t, d, driver.Name("user")).SendKeys("alice"); err != nil {
		t.Fatal(err)
	}
	if err := mustFind(t, d, driver.Name("pass")).SendKeys("s3cret"); err != nil {
		t.Fatal(err)
	}
	btn := mustFind(t, d, driver.CSS("form#login button[type=submit]"))
	if err := btn.Click(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/home") {
		t.Fatalf("url after login = %q", d.CurrentURL())
	}
	v, err := d.Wait(driver.URLContains("/home"), 5*time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	_ = v
	wel, err := d.Wait(driver.ElementLocated(driver.CSS(".welcome")), 5*time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	text, err := wel.(*driver.Element).Text()
	if err != nil {
		t.Fatal(err)
	}
	if text != "ようこそ alice さん" {
		t.Errorf("welcome = %q", text)
	}
	login, _, _, _ := s.counts()
	if login != 1 {
		t.Errorf("login POSTs = %d, want 1", login)
	}
}

func TestPreventDefaultStopsSubmission(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/prevent.html"))
	before := d.CurrentURL()
	if err := mustFind(t, d, driver.CSS("input[type=submit]")).Click(); err != nil {
		t.Fatal(err)
	}
	if d.CurrentURL() != before {
		t.Errorf("url changed to %q although the submit was prevented", d.CurrentURL())
	}
	_, prevent, _, _ := s.counts()
	if prevent != 0 {
		t.Errorf("prevent-target POSTs = %d, want 0", prevent)
	}
}

func TestClickPreventDefaultStopsSubmission(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/clickprevent.html"))
	before := d.CurrentURL()
	if err := mustFind(t, d, driver.ID("b")).Click(); err != nil {
		t.Fatal(err)
	}
	if d.CurrentURL() != before {
		t.Errorf("url changed to %q although the click was prevented", d.CurrentURL())
	}
	_, prevent, _, _ := s.counts()
	if prevent != 0 {
		t.Errorf("prevent-target POSTs = %d, want 0", prevent)
	}
}

func TestJSNavigationIsFollowed(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/jsnav.html"))
	if err := mustFind(t, d, driver.ID("go")).Click(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/home") || !strings.Contains(d.CurrentURL(), "user=jsnav") {
		t.Errorf("url = %q, want the JS navigation to be followed", d.CurrentURL())
	}
}

func TestWaitForDelayedElementAndTimeout(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/delayed.html"))
	el, err := d.Wait(driver.ElementLocated(driver.ID("late")), 5*time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	text, err := el.(*driver.Element).Text()
	if err != nil || text != "late arrival" {
		t.Errorf("late text = %q, %v", text, err)
	}
	// A condition that never holds times out with TimeoutError.
	_, err = d.Wait(driver.ElementLocated(driver.ID("never")), 300*time.Millisecond, "custom message")
	if err == nil || driver.ErrorName(err) != driver.TimeoutError {
		t.Errorf("err = %v, want TimeoutError", err)
	}
	if err != nil && !strings.Contains(err.Error(), "custom message") {
		t.Errorf("timeout error lacks the message: %v", err)
	}
}

func TestGetSettleTimeoutIsTimeoutError(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	d.SetTimeouts(0, 300*time.Millisecond, 0)
	err := d.Get(s.url("/busy.html"))
	if err == nil || driver.ErrorName(err) != driver.TimeoutError {
		t.Fatalf("err = %v, want TimeoutError", err)
	}
	// The page itself did load; only the settle wait timed out.
	if d.Title() != "Busy" {
		t.Errorf("title = %q, want Busy (the page loaded, its scripts never settled)", d.Title())
	}
	// A later ordinary navigation is unaffected by the record.
	d.SetTimeouts(0, 10*time.Second, 0)
	mustGet(t, d, s.url("/home"))
}

func TestGetSettleTimeoutWaitsOnce(t *testing.T) {
	s := newTestSite(t)
	tab := browser.NewTab(&netload.Loader{Client: s.srv.Client()})
	warns := 0
	tab.Warn = func(string) { warns++ }
	d := driver.New(tab)
	t.Cleanup(d.Quit)
	d.SetTimeouts(0, 300*time.Millisecond, 0)
	if err := d.Get(s.url("/busy.html")); err == nil || driver.ErrorName(err) != driver.TimeoutError {
		t.Fatalf("err = %v, want TimeoutError", err)
	}
	// The settle timeout warning fires once per timed-out wait:
	// exactly one wait may consume the page load timeout (the
	// AfterAction re-wait is skipped once the load timed out).
	if warns != 1 {
		t.Errorf("settle warnings = %d, want 1", warns)
	}
}

func TestImplicitWait(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	d.SetTimeouts(3*time.Second, -1, -1)
	mustGet(t, d, s.url("/delayed.html"))
	el, err := d.FindElement(driver.ID("late"))
	if err != nil {
		t.Fatalf("implicit wait FindElement: %v", err)
	}
	if el == nil {
		t.Fatal("nil element")
	}
	d.SetTimeouts(0, -1, -1)
	_, err = d.FindElement(driver.ID("never"))
	if err == nil || driver.ErrorName(err) != driver.NoSuchElementError {
		t.Errorf("err = %v, want NoSuchElementError", err)
	}
}

func TestJSWrittenValueIsSubmitted(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/jsvalue.html"))
	if err := mustFind(t, d, driver.CSS("button[type=submit]")).Click(); err != nil {
		t.Fatal(err)
	}
	_, _, _, body := s.counts()
	if body != "v=from-js" {
		t.Errorf("submitted body = %q, want v=from-js (the page script's input.value write)", body)
	}
}

func TestLinkTextAndHistory(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/links.html"))
	if err := mustFind(t, d, driver.LinkText("Exact Link")).Click(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/home") {
		t.Fatalf("url = %q", d.CurrentURL())
	}
	if err := d.Back(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/links.html") {
		t.Fatalf("after back url = %q", d.CurrentURL())
	}
	if err := d.Forward(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/home") {
		t.Fatalf("after forward url = %q", d.CurrentURL())
	}
	if err := d.Back(); err != nil {
		t.Fatal(err)
	}
	el, err := d.FindElement(driver.PartialLinkText("Another Page"))
	if err != nil {
		t.Fatal(err)
	}
	if err := el.Click(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/other") {
		t.Errorf("url = %q", d.CurrentURL())
	}
}

func TestFragmentJumpDoesNotStale(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/links.html"))
	sec := mustFind(t, d, driver.ID("sec"))
	if err := mustFind(t, d, driver.LinkText("Fragment")).Click(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(d.CurrentURL(), "#sec") {
		t.Errorf("url = %q, want a #sec fragment", d.CurrentURL())
	}
	if _, err := sec.Text(); err != nil {
		t.Errorf("element staled by a fragment jump: %v", err)
	}
}

func TestHiddenElementIsNotInteractable(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/hidden.html"))
	ghost := mustFind(t, d, driver.ID("ghost"))
	if vis, err := ghost.IsDisplayed(); err != nil || vis {
		t.Errorf("ghost IsDisplayed = %v, %v; want false", vis, err)
	}
	if err := ghost.Click(); err == nil || driver.ErrorName(err) != driver.ElementNotInteractableError {
		t.Errorf("ghost click err = %v, want ElementNotInteractableError", err)
	}
	real := mustFind(t, d, driver.ID("real"))
	if vis, err := real.IsDisplayed(); err != nil || !vis {
		t.Errorf("real IsDisplayed = %v, %v; want true", vis, err)
	}
}

func TestStaleAfterReloadAndNotAfterPushState(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/push.html"))
	keep := mustFind(t, d, driver.ID("keep"))
	if err := mustFind(t, d, driver.ID("push")).Click(); err != nil {
		t.Fatal(err)
	}
	if _, err := keep.Text(); err != nil {
		t.Errorf("pushState staled the element: %v", err)
	}
	if err := d.Refresh(); err != nil {
		t.Fatal(err)
	}
	if _, err := keep.Text(); err == nil || driver.ErrorName(err) != driver.StaleElementReferenceError {
		t.Errorf("after refresh err = %v, want StaleElementReferenceError", err)
	}
	// stalenessOf becomes true for the old handle.
	v, err := d.Wait(driver.StalenessOf(keep), 2*time.Second, "")
	if err != nil || v != true {
		t.Errorf("StalenessOf = %v, %v", v, err)
	}
}

func TestEventOrderClickThenSubmit(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/order.html"))
	// The page records click and submit events into window.__log and
	// prevents the submission, so the log survives and can be read
	// back: the order must be click first, then submit.
	if err := mustFind(t, d, driver.ID("b")).Click(); err != nil {
		t.Fatal(err)
	}
	v, err := d.ExecuteScript("return window.__log.join(',')")
	if err != nil {
		t.Fatal(err)
	}
	if v != "click,submit" {
		t.Errorf("event order = %v, want click,submit", v)
	}
	login, _, _, _ := s.counts()
	if login != 0 {
		t.Errorf("login POSTs = %d, want 0 (the submit was prevented after the events)", login)
	}
}

func TestRadioPreventedClickRestoresGroup(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/radio.html"))
	a := mustFind(t, d, driver.CSS("input[value=a]"))
	b := mustFind(t, d, driver.ID("rb"))
	c := mustFind(t, d, driver.ID("rc"))
	// B's click is prevented by the page: the group must stay on A.
	if err := b.Click(); err != nil {
		t.Fatal(err)
	}
	if sel, _ := a.IsSelected(); !sel {
		t.Error("A lost its selection after B's prevented click")
	}
	if sel, _ := b.IsSelected(); sel {
		t.Error("B stayed selected although its click was prevented")
	}
	// C's click is not prevented: the group moves to C.
	if err := c.Click(); err != nil {
		t.Fatal(err)
	}
	if sel, _ := c.IsSelected(); !sel {
		t.Error("C was not selected after its click")
	}
	if sel, _ := a.IsSelected(); sel {
		t.Error("A stayed selected after C's click")
	}
}

func TestBackFollowsJSRedirect(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/links.html"))
	mustGet(t, d, s.url("/trap.html")) // JS-redirects to /home?user=trap
	if !strings.Contains(d.CurrentURL(), "user=trap") {
		t.Fatalf("url = %q, want the trap redirect followed", d.CurrentURL())
	}
	if err := d.Back(); err != nil {
		t.Fatal(err)
	}
	// Back lands on the trap page again, whose script redirects
	// again: Back must follow it instead of returning on the trap.
	if !strings.Contains(d.CurrentURL(), "user=trap") {
		t.Errorf("after Back url = %q, want the re-run trap redirect followed", d.CurrentURL())
	}
	if got := d.Title(); got != "Home" {
		t.Errorf("after Back title = %q, want Home", got)
	}
}

func TestPushStateEntersTabHistory(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/push.html"))
	if err := mustFind(t, d, driver.ID("push")).Click(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(d.CurrentURL(), "/pushed") {
		t.Fatalf("url = %q, want /pushed after pushState", d.CurrentURL())
	}
	if err := d.Back(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(d.CurrentURL(), "/push.html") {
		t.Errorf("after Back url = %q, want /push.html (the pushState entry must be in the tab history)", d.CurrentURL())
	}
	if err := d.Forward(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/pushed") && !strings.Contains(d.CurrentURL(), "/push.html") {
		t.Errorf("after Forward url = %q", d.CurrentURL())
	}
}

func TestExecuteScript(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/home?user=exec"))
	v, err := d.ExecuteScript("return document.querySelectorAll('li').length")
	if err != nil {
		t.Fatal(err)
	}
	if v != float64(3) {
		t.Errorf("li count = %v (%T), want 3", v, v)
	}
	v, err = d.ExecuteScript("return arguments[0] + arguments[1]", "foo", 2)
	if err != nil {
		t.Fatal(err)
	}
	if v != "foo2" {
		t.Errorf("args round trip = %v", v)
	}
	// A function result is not JSON-able: it comes back as nil.
	v, err = d.ExecuteScript("return function () { return 1; }")
	if err != nil {
		t.Fatal(err)
	}
	if v != nil {
		t.Errorf("function result = %v, want nil", v)
	}
	// A page exception is a JavascriptError.
	_, err = d.ExecuteScript("throw new Error('boom')")
	if err == nil || driver.ErrorName(err) != driver.JavascriptError {
		t.Errorf("err = %v, want JavascriptError", err)
	}
	if err != nil && !strings.Contains(err.Error(), "boom") {
		t.Errorf("JavascriptError lacks the page message: %v", err)
	}
}

func TestPageCannotSeeDriverGlobals(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/home?user=sec"))
	for _, name := range []string{"driver", "By", "until", "Key"} {
		v, err := d.ExecuteScript("return typeof " + name)
		if err != nil {
			t.Fatal(err)
		}
		if v != "undefined" {
			t.Errorf("page sees typeof %s = %v, want undefined", name, v)
		}
	}
	v, err := d.ExecuteScript("return typeof asagao")
	if err != nil {
		t.Fatal(err)
	}
	// window.asagao exists only on the internal bookmarks page; on a
	// normal page the driver's argument global must not appear either.
	if v != "undefined" {
		t.Errorf("page sees typeof asagao = %v, want undefined", v)
	}
}

func TestScreenshot(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/home?user=shot"))
	b, err := d.TakeScreenshot()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("screenshot is not a PNG (%d bytes)", len(b))
	}
}

func TestEnterKeyImplicitSubmit(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/enter.html"))
	in := mustFind(t, d, driver.Name("user"))
	if err := in.SendKeys("carol" + driver.EnterKey); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.CurrentURL(), "/home") || !strings.Contains(d.CurrentURL(), "user=carol") {
		t.Errorf("url = %q, want implicit submission to /home", d.CurrentURL())
	}
}

func TestSendKeysAppendsAndClear(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/login.html"))
	in := mustFind(t, d, driver.Name("user"))
	if err := in.SendKeys("al"); err != nil {
		t.Fatal(err)
	}
	if err := in.SendKeys("ice"); err != nil {
		t.Fatal(err)
	}
	v, err := in.Property("value")
	if err != nil || v != "alice" {
		t.Errorf("value = %v, %v; want alice", v, err)
	}
	if err := in.Clear(); err != nil {
		t.Fatal(err)
	}
	v, err = in.Property("value")
	if err != nil || v != "" {
		t.Errorf("after clear value = %v, %v", v, err)
	}
	// sendKeys to a non-editable element is not interactable.
	btn := mustFind(t, d, driver.CSS("button[type=submit]"))
	if err := btn.SendKeys("x"); err == nil || driver.ErrorName(err) != driver.ElementNotInteractableError {
		t.Errorf("button sendKeys err = %v", err)
	}
}

func TestLocatorEscapingAndKinds(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/login.html"))
	// By.name with a quote in the value must not break matching (it
	// simply finds nothing here, without an InvalidSelectorError).
	_, err := d.FindElement(driver.Name(`a"b`))
	if err == nil || driver.ErrorName(err) != driver.NoSuchElementError {
		t.Errorf("quoted name err = %v, want NoSuchElementError", err)
	}
	els, err := d.FindElements(driver.TagName("input"))
	if err != nil || len(els) != 2 {
		t.Errorf("inputs = %d, %v; want 2", len(els), err)
	}
	els, err = d.FindElements(driver.ClassName("welcome"))
	if err != nil || len(els) != 0 {
		t.Errorf("welcome on login page = %d, want 0", len(els))
	}
	form, err := d.FindElement(driver.TagName("form"))
	if err != nil {
		t.Fatal(err)
	}
	child, err := form.FindElement(driver.Name("pass"))
	if err != nil {
		t.Fatalf("scoped find: %v", err)
	}
	if tag, _ := child.TagName(); tag != "input" {
		t.Errorf("scoped child tag = %q", tag)
	}
	if _, err := d.FindElement(driver.CSS(":::bad")); err == nil || driver.ErrorName(err) != driver.InvalidSelectorError {
		t.Errorf("bad selector err = %v, want InvalidSelectorError", err)
	}
}

func TestLabelClickFiresControlEvents(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/labelclick.html"))
	// Clicking the label text activates the labeled checkbox: the
	// control receives the click (and change) event and toggles.
	if err := mustFind(t, d, driver.ID("lab")).Click(); err != nil {
		t.Fatal(err)
	}
	cb := mustFind(t, d, driver.ID("cb"))
	if sel, _ := cb.IsSelected(); !sel {
		t.Error("checkbox not checked after label click")
	}
	v, err := d.ExecuteScript("return window.__log.join(',')")
	if err != nil {
		t.Fatal(err)
	}
	if v != "cb-click,cb-change" {
		t.Errorf("event log = %v, want cb-click,cb-change", v)
	}
	// A prevented click on the labeled control leaves it unchecked.
	if err := mustFind(t, d, driver.ID("lab2")).Click(); err != nil {
		t.Fatal(err)
	}
	cb2 := mustFind(t, d, driver.ID("cb2"))
	if sel, _ := cb2.IsSelected(); sel {
		t.Error("checkbox checked although its click was prevented")
	}
	v, err = d.ExecuteScript("return window.__log.join(',')")
	if err != nil {
		t.Fatal(err)
	}
	if v != "cb-click,cb-change,cb2-click" {
		t.Errorf("event log = %v, want cb-click,cb-change,cb2-click", v)
	}
}

func countBlueRingPixels(t *testing.T, pngBytes []byte) int {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r>>8 == 0x39 && g>>8 == 0x69 && bl>>8 == 0xef {
				n++
			}
		}
	}
	return n
}

// Issue #484: the DuckDuckGo tile's selection feedback is a box-shadow
// ring shown only while the checkbox is :checked. Clicking the label
// must make the ring appear in a fresh screenshot, and clicking again
// must remove it.
func TestLabelClickShowsBoxShadowRing(t *testing.T) {
	s := newTestSite(t)
	d := s.newDriver(t)
	mustGet(t, d, s.url("/shadow.html"))
	before, err := d.TakeScreenshot()
	if err != nil {
		t.Fatal(err)
	}
	if n := countBlueRingPixels(t, before); n != 0 {
		t.Fatalf("ring pixels before click = %d, want 0", n)
	}
	if err := mustFind(t, d, driver.ID("tile")).Click(); err != nil {
		t.Fatal(err)
	}
	after, err := d.TakeScreenshot()
	if err != nil {
		t.Fatal(err)
	}
	if n := countBlueRingPixels(t, after); n == 0 {
		t.Error("no box-shadow ring pixels after label click")
	}
	if err := mustFind(t, d, driver.ID("tile")).Click(); err != nil {
		t.Fatal(err)
	}
	again, err := d.TakeScreenshot()
	if err != nil {
		t.Fatal(err)
	}
	if n := countBlueRingPixels(t, again); n != 0 {
		t.Errorf("ring pixels after second click = %d, want 0", n)
	}
}
