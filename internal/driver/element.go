package driver

import (
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Element is a handle to one DOM node of one document generation.
// Using it after a full document load, or after the node was removed
// from the document, fails with StaleElementReferenceError — the
// Selenium semantics. Same-document changes (pushState, fragment
// jumps) do not stale a handle.
type Element struct {
	d    *Driver
	node *dom.Node
	gen  uint64
}

// Node returns the underlying DOM node (for tests and other Go
// callers; JavaScript scripts never see it).
func (e *Element) Node() *dom.Node { return e.node }

// checkStale verifies the handle is still usable.
func (e *Element) checkStale() error {
	if e.gen != e.d.tab.Gen() {
		return staleElement()
	}
	doc := e.d.tab.Doc()
	if doc == nil || doc.Body == nil {
		return staleElement()
	}
	var attached bool
	e.d.tab.Session().Sync(func() {
		top := e.node
		for top.Parent != nil {
			top = top.Parent
		}
		attached = top == dom.RootOf(doc.Body)
	})
	if !attached {
		return staleElement()
	}
	return nil
}

// sync runs fn against the element's node inside the session's Sync.
func (e *Element) sync(fn func(n *dom.Node)) {
	e.d.tab.Session().Sync(func() { fn(e.node) })
}

// describe returns the short element description used in error
// messages, read inside a Sync.
func (e *Element) describe() string {
	var s string
	e.sync(func(n *dom.Node) { s = describe(n) })
	return s
}

// TagName returns the element's tag name.
func (e *Element) TagName() (string, error) {
	if err := e.checkStale(); err != nil {
		return "", err
	}
	var tag string
	e.sync(func(n *dom.Node) { tag = n.Tag })
	return tag, nil
}

// Text returns the element's normalized text.
func (e *Element) Text() (string, error) {
	if err := e.checkStale(); err != nil {
		return "", err
	}
	var text string
	e.sync(func(n *dom.Node) { text = NodeText(n) })
	return text, nil
}

// Attribute returns the element's attribute value; ok is false when
// the attribute is absent.
func (e *Element) Attribute(name string) (string, bool, error) {
	if err := e.checkStale(); err != nil {
		return "", false, err
	}
	var (
		v  string
		ok bool
	)
	e.sync(func(n *dom.Node) { v, ok = n.Attr[name] })
	return v, ok, nil
}

// Property returns a live property: "value" and "checked" are
// supported in stage 1.
func (e *Element) Property(name string) (any, error) {
	if err := e.checkStale(); err != nil {
		return nil, err
	}
	var out any
	var supported bool
	e.sync(func(n *dom.Node) {
		switch name {
		case "value":
			out, supported = form.ControlValue(n), true
		case "checked":
			out, supported = form.Checked(n), true
		}
	})
	if !supported {
		return nil, newError(UnsupportedOperationError, "property %q is not supported in stage 1", name)
	}
	return out, nil
}

// IsEnabled reports whether the element is not disabled.
func (e *Element) IsEnabled() (bool, error) {
	if err := e.checkStale(); err != nil {
		return false, err
	}
	var dis bool
	e.sync(func(n *dom.Node) { dis = form.Disabled(n) })
	return !dis, nil
}

// IsSelected reports the checkedness of a checkbox/radio, or the
// selectedness of an option.
func (e *Element) IsSelected() (bool, error) {
	if err := e.checkStale(); err != nil {
		return false, err
	}
	var sel bool
	e.sync(func(n *dom.Node) {
		switch n.Tag {
		case "option":
			sel = form.OptionSelected(n)
		default:
			sel = form.Checked(n)
		}
	})
	return sel, nil
}

// IsDisplayed reports whether the layout produced a box for the
// element. Hidden inputs and non-rendered elements are not displayed.
func (e *Element) IsDisplayed() (bool, error) {
	if err := e.checkStale(); err != nil {
		return false, err
	}
	var tag, typ string
	e.sync(func(n *dom.Node) { tag, typ = n.Tag, n.Attr["type"] })
	if tag == "input" && strings.EqualFold(typ, "hidden") {
		return false, nil
	}
	switch tag {
	case "head", "script", "style", "title", "meta", "link", "template":
		return false, nil
	}
	_, ok := e.d.tab.ElementBox(e.node)
	return ok, nil
}

// Rect returns the element's layout rectangle.
func (e *Element) Rect() (browser.Rect, error) {
	if err := e.checkStale(); err != nil {
		return browser.Rect{}, err
	}
	r, _ := e.d.tab.ElementBox(e.node)
	return r, nil
}

// Click clicks the element: the click event is dispatched (with the
// checkbox/radio pre-activation toggle), then the default action
// runs — a submit button submits, a link navigates — and any
// script-requested navigation is followed before Click returns.
func (e *Element) Click() error {
	if err := e.checkStale(); err != nil {
		return err
	}
	displayed, err := e.IsDisplayed()
	if err != nil {
		return err
	}
	if !displayed {
		return notInteractable(e.describe())
	}
	enabled, err := e.IsEnabled()
	if err != nil {
		return err
	}
	if !enabled {
		return nil // a disabled control does not even fire events
	}
	// Pre-activation: toggle checkboxes, select radios. The whole
	// group's prior state is snapshotted first, because a prevented
	// click must restore it exactly — for a radio that includes the
	// group member that was selected before (Codex Sol review).
	var kind string
	e.sync(func(n *dom.Node) {
		if n.Tag == "input" {
			kind = strings.ToLower(strings.TrimSpace(n.Attr["type"]))
		}
	})
	var snapshot map[*dom.Node]bool
	if kind == "checkbox" || kind == "radio" {
		e.sync(func(n *dom.Node) {
			snapshot = snapshotChecked(e.d.tab.Doc(), n, kind)
			form.NewState(e.d.tab.Doc()).Click(n)
		})
	}
	_, prevented := e.d.tab.Session().DispatchClick(e.node)
	if prevented {
		if snapshot != nil {
			e.sync(func(n *dom.Node) {
				for node, checked := range snapshot {
					v := checked
					node.FormChecked = &v
				}
			})
		}
		return e.d.tab.AfterAction()
	}
	if _, err := e.d.tab.Activate(e.node); err != nil {
		return wrapActivationError(err)
	}
	return e.d.tab.AfterAction()
}

// SendKeys appends text to a text input or textarea and dispatches
// input and change events. WebDriver key codes in the text (the
// private-use code points of keys.go) act as special keys: the
// EnterKey sentinel triggers implicit submission of the enclosing
// form, Backspace deletes, Tab moves focus, modifiers are held
// until released, and the rest fire key events. On a file input the
// text is instead the path of the file to choose (see sendKeysFile).
func (e *Element) SendKeys(text string) error {
	if err := e.checkStale(); err != nil {
		return err
	}
	var tag, typ string
	e.sync(func(n *dom.Node) { tag, typ = n.Tag, strings.ToLower(strings.TrimSpace(n.Attr["type"])) })
	if tag == "input" && typ == "file" {
		return e.sendKeysFile(text)
	}
	editable := tag == "textarea" || (tag == "input" && isTextType(typ))
	if !editable {
		return notInteractable(e.describe())
	}
	enabled, err := e.IsEnabled()
	if err != nil {
		return err
	}
	if !enabled {
		return notInteractable(e.describe())
	}

	// cur is the element the rest of the sequence acts on: it
	// starts as e and follows focus when Tab moves it, so text
	// typed after a Tab lands in the newly focused control, as in
	// a real browser.
	cur := e
	editableCur := func() bool {
		var tag, typ string
		cur.sync(func(n *dom.Node) { tag, typ = n.Tag, strings.ToLower(strings.TrimSpace(n.Attr["type"])) })
		return tag == "textarea" || (tag == "input" && isTextType(typ))
	}

	var mods scripting.KeyData
	var held []keyInfo // modifiers currently held, for keyup
	releaseMods := func() {
		for i := len(held) - 1; i >= 0; i-- {
			cur.dispatchKeyPhase("keyup", held[i], mods)
			setMod(&mods, held[i].mod, false)
		}
		held = nil
	}
	// buf accumulates ordinary text; it is appended to the value
	// (with input/change events) before the next special key acts,
	// so the value a key handler reads is up to date. Text that
	// reaches a non-editable target (after a Tab onto a button,
	// say) goes nowhere, as in a browser.
	var buf []rune
	flush := func() {
		if len(buf) == 0 {
			return
		}
		s := string(buf)
		buf = buf[:0]
		if !editableCur() {
			return
		}
		cur.sync(func(n *dom.Node) {
			v := form.ControlValue(n) + s
			n.FormValue = &v
		})
		cur.d.tab.Session().DispatchEvent("input", cur.node)
		cur.d.tab.Session().DispatchEvent("change", cur.node)
	}
	setValue := func(v string) {
		cur.sync(func(n *dom.Node) { n.FormValue = &v })
		cur.d.tab.Session().DispatchEvent("input", cur.node)
		cur.d.tab.Session().DispatchEvent("change", cur.node)
	}

	for _, r := range text {
		info, ok := keyTable[r]
		if !ok {
			buf = append(buf, r)
			continue
		}
		switch info.kind {
		case keyText:
			buf = append(buf, []rune(info.text)...)
		case keyEnter:
			flush()
			releaseMods()
			if err := cur.implicitSubmit(); err != nil {
				return err
			}
		case keyBackspace:
			flush()
			cur.dispatchKey(info, mods)
			var changed bool
			cur.sync(func(n *dom.Node) {
				v := []rune(form.ControlValue(n))
				if len(v) > 0 {
					nv := string(v[:len(v)-1])
					n.FormValue = &nv
					changed = true
				}
			})
			if changed {
				cur.d.tab.Session().DispatchEvent("input", cur.node)
				cur.d.tab.Session().DispatchEvent("change", cur.node)
			}
		case keyDelete:
			flush()
			cur.dispatchKey(info, mods) // caret is at the end: nothing to delete
		case keyClear:
			flush()
			cur.dispatchKey(info, mods)
			setValue("")
		case keyTab:
			flush()
			cur.dispatchKey(info, mods)
			if node := cur.focusNext(); node != nil {
				cur = &Element{d: e.d, node: node, gen: e.gen}
			}
		case keyModifier:
			flush()
			setMod(&mods, info.mod, true)
			held = append(held, info)
			cur.dispatchKeyPhase("keydown", info, mods)
		case keyRelease:
			flush()
			releaseMods()
		default: // keyDispatch
			flush()
			cur.dispatchKey(info, mods)
		}
	}
	flush()
	releaseMods()
	return e.d.tab.AfterAction()
}

// sendKeysFile chooses a file for a file input: text is the path of
// a local file, whose contents are sent with the next submission of
// the input's form (through form.Edits.Files, held by the tab).
// WebDriver allows several newline-separated paths for multiple
// file inputs; the form layer holds one file per input, so more
// than one path is refused rather than silently dropped.
func (e *Element) sendKeysFile(text string) error {
	enabled, err := e.IsEnabled()
	if err != nil {
		return err
	}
	if !enabled {
		return notInteractable(e.describe())
	}
	var paths []string
	for _, ln := range strings.Split(text, "\n") {
		if ln = strings.TrimSpace(ln); ln != "" {
			paths = append(paths, ln)
		}
	}
	if len(paths) == 0 {
		return newError(InvalidArgumentError, "sendKeys on a file input needs a file path")
	}
	if len(paths) > 1 {
		return newError(UnsupportedOperationError, "choosing multiple files is not supported: the form layer holds one file per input")
	}
	data, err := readUploadFile(paths[0])
	if err != nil {
		return newError(InvalidArgumentError, "cannot read the file to upload: %v", err)
	}
	e.d.tab.SetFileData(e.node, form.FileData{
		Filename:    filepath.Base(paths[0]),
		ContentType: mime.TypeByExtension(filepath.Ext(paths[0])),
		Data:        data,
	})
	e.d.tab.Session().DispatchEvent("input", e.node)
	e.d.tab.Session().DispatchEvent("change", e.node)
	return e.d.tab.AfterAction()
}

// maxUploadFileSize caps the size of a file chosen through a file
// input. A variable so tests can lower it.
var maxUploadFileSize int64 = 32 << 20

// readUploadFile reads the file a file input uploads. It mirrors
// filex's defences: the path must name a regular file — checked with
// os.Stat before opening and again on the open file — and the read
// is bounded by maxUploadFileSize, so a special file or a huge file
// cannot hang or exhaust memory. The open itself is non-blocking
// (see openUploadFile), so a FIFO swapped in between the Stat and
// the open cannot block the open either; the post-open Stat then
// rejects it.
// statUploadFile is os.Stat, replaced by tests to simulate a path
// swapped between the pre-open check and the open.
var statUploadFile = os.Stat

func readUploadFile(path string) ([]byte, error) {
	if fi, err := statUploadFile(path); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := openUploadFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxUploadFileSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxUploadFileSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, maxUploadFileSize)
	}
	return data, nil
}

// focusNext moves script focus to the next focusable element in
// document order after this one (the Tab key's default action)
// and returns the element that took focus (nil when none did).
// Focusability itself is decided by the session's FocusElement.
func (e *Element) focusNext() *dom.Node {
	doc := e.d.tab.Doc()
	if doc == nil || doc.Body == nil {
		return nil
	}
	var candidates []*dom.Node
	e.d.tab.Session().Sync(func() {
		seen := false
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			if n == e.node {
				seen = true
			} else if seen && focusableCandidate(n) {
				candidates = append(candidates, n)
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(doc.Body)
	})
	sess := e.d.tab.Session()
	for _, c := range candidates {
		if sess.FocusElement(c) {
			return c
		}
	}
	return nil
}

// focusableCandidate is a generous pre-filter for focusNext: the
// naturally focusable elements plus anything carrying a tabindex.
// The session's FocusElement makes the final decision.
func focusableCandidate(n *dom.Node) bool {
	if n.IsText() {
		return false
	}
	if _, ok := n.Attr["tabindex"]; ok {
		return true
	}
	switch n.Tag {
	case "button", "select", "textarea":
		return !form.Disabled(n)
	case "input":
		return !form.Disabled(n) && !strings.EqualFold(strings.TrimSpace(n.Attr["type"]), "hidden")
	case "a":
		_, ok := n.Attr["href"]
		return ok
	}
	return false
}

// snapshotChecked records the effective checkedness of n and, for
// a radio, of every member of its group (same name and form owner),
// so a prevented click can restore the exact prior state. Called
// inside a Sync.
func snapshotChecked(doc *dom.Document, n *dom.Node, kind string) map[*dom.Node]bool {
	out := map[*dom.Node]bool{n: form.Checked(n)}
	if kind != "radio" || doc == nil || doc.Body == nil {
		return out
	}
	name := n.Attr["name"]
	owner := form.Owner(doc, n)
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		if x.Tag == "input" && strings.EqualFold(strings.TrimSpace(x.Attr["type"]), "radio") &&
			x.Attr["name"] == name && form.Owner(doc, x) == owner {
			out[x] = form.Checked(x)
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	return out
}

// isTextType reports whether an input type accepts typed text in
// stage 1.
func isTextType(typ string) bool {
	switch typ {
	case "", "text", "password", "email", "search", "tel", "url", "number", "date", "time", "datetime-local", "month", "week":
		return true
	}
	return false
}

// implicitSubmit submits the element's form the way pressing Enter
// does: through the default button when there is one (a full click),
// otherwise submitter-less.
func (e *Element) implicitSubmit() error {
	doc := e.d.tab.Doc()
	var formNode, defBtn *dom.Node
	e.sync(func(n *dom.Node) {
		formNode = form.Owner(doc, n)
		if formNode == nil {
			return
		}
		defBtn = findDefaultButton(doc, formNode)
	})
	if formNode == nil {
		return nil
	}
	if defBtn != nil {
		btn := &Element{d: e.d, node: defBtn, gen: e.gen}
		return btn.Click()
	}
	if _, err := e.d.tab.SubmitForm(formNode); err != nil {
		return wrapActivationError(err)
	}
	return e.d.tab.AfterAction()
}

// findDefaultButton returns the first submit button of f in document
// order. Called inside a Sync.
func findDefaultButton(doc *dom.Document, f *dom.Node) *dom.Node {
	var out *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if out != nil {
			return
		}
		if form.IsSubmitButton(n) && !form.Disabled(n) && form.Owner(doc, n) == f {
			out = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	return out
}

// Clear empties a text input or textarea and dispatches input and
// change events.
func (e *Element) Clear() error {
	if err := e.checkStale(); err != nil {
		return err
	}
	e.sync(func(n *dom.Node) {
		v := ""
		n.FormValue = &v
	})
	e.d.tab.Session().DispatchEvent("input", e.node)
	e.d.tab.Session().DispatchEvent("change", e.node)
	return e.d.tab.AfterAction()
}

// Submit submits the element's form (or the element itself when it is
// a form), with no submitter.
func (e *Element) Submit() error {
	if err := e.checkStale(); err != nil {
		return err
	}
	doc := e.d.tab.Doc()
	var f *dom.Node
	e.sync(func(n *dom.Node) {
		if n.Tag == "form" {
			f = n
		} else {
			f = form.Owner(doc, n)
		}
	})
	if f == nil {
		return newError(UnsupportedOperationError, "element has no form to submit")
	}
	if _, err := e.d.tab.SubmitForm(f); err != nil {
		return wrapActivationError(err)
	}
	return e.d.tab.AfterAction()
}

// FindElement returns the first matching descendant.
func (e *Element) FindElement(loc Locator) (*Element, error) {
	if err := e.checkStale(); err != nil {
		return nil, err
	}
	els, err := e.d.find(loc, e, true)
	if err != nil {
		return nil, err
	}
	if len(els) == 0 {
		return nil, noSuchElement(loc)
	}
	return els[0], nil
}

// FindElements returns every matching descendant.
func (e *Element) FindElements(loc Locator) ([]*Element, error) {
	if err := e.checkStale(); err != nil {
		return nil, err
	}
	return e.d.find(loc, e, false)
}
