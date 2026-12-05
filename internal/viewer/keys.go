//go:build browser

package viewer

import (
	"fmt"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Keyboard forwarding to page scripts (Issue #286).
//
// pollKeys forwards key presses and releases to the page session
// as keydown / keyup on the element that holds script focus (or on
// body when none does). The browser's own shortcuts are polled
// before this in the frame loop and keep working: Alt+Left/Right,
// Ctrl/Cmd+R, F5 and Escape are not forwarded (Escape closes an
// open select dropdown, and the others navigate or reload).
//
// Text editors (the Gio Editor widgets of input / textarea, and
// the toolbar's URL field) consume keys themselves, so while one
// of them is focused nothing is forwarded: the page still learns
// about the edit through the input / change events pollEdits
// dispatches, and about focus through the focus / blur events.

var forwardKeyNames []key.Name

func init() {
	add := func(n key.Name) { forwardKeyNames = append(forwardKeyNames, n) }
	for r := 'A'; r <= 'Z'; r++ {
		add(key.Name(string(r)))
	}
	for _, s := range []string{
		"0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
		"-", "=", "[", "]", "\\", ";", "'", ",", ".", "/", "`",
		"!", "@", "#", "$", "%", "^", "&", "*", "(", ")",
		"_", "+", "{", "}", "|", ":", "\"", "<", ">", "?", "~",
	} {
		add(key.Name(s))
	}
	for _, n := range []key.Name{
		key.NameReturn, key.NameEnter, key.NameTab, key.NameSpace,
		key.NameDeleteBackward, key.NameDeleteForward,
		key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
		key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown,
		key.NameF1, key.NameF2, key.NameF3, key.NameF4, key.NameF6,
		key.NameF7, key.NameF8, key.NameF9, key.NameF10, key.NameF11, key.NameF12,
	} {
		add(n)
	}
}

// domKey maps a Gio key name to the DOM key value and code. Gio
// reports letter keys by their upper-case name regardless of
// Shift, so the key value of a letter is lower-cased unless Shift
// is held (a browser reports "a" for a plain press of the A key);
// the code always names the physical key ("KeyA").
func domKey(n key.Name, shift bool) (string, string) {
	switch n {
	case key.NameReturn, key.NameEnter:
		return "Enter", "Enter"
	case key.NameTab:
		return "Tab", "Tab"
	case key.NameSpace:
		return " ", "Space"
	case key.NameDeleteBackward:
		return "Backspace", "Backspace"
	case key.NameDeleteForward:
		return "Delete", "Delete"
	case key.NameLeftArrow:
		return "ArrowLeft", "ArrowLeft"
	case key.NameRightArrow:
		return "ArrowRight", "ArrowRight"
	case key.NameUpArrow:
		return "ArrowUp", "ArrowUp"
	case key.NameDownArrow:
		return "ArrowDown", "ArrowDown"
	case key.NameHome:
		return "Home", "Home"
	case key.NameEnd:
		return "End", "End"
	case key.NamePageUp:
		return "PageUp", "PageUp"
	case key.NamePageDown:
		return "PageDown", "PageDown"
	}
	s := string(n)
	if len(s) == 1 {
		r := rune(s[0])
		switch {
		case r >= 'A' && r <= 'Z':
			if !shift {
				s = strings.ToLower(s)
			}
			return s, "Key" + string(r)
		case r >= '0' && r <= '9':
			return s, "Digit" + s
		}
		if code, ok := punctKeyCodes[s]; ok {
			return s, code
		}
		return s, ""
	}
	if strings.HasPrefix(s, "F") {
		return s, s // F1 .. F12
	}
	return s, ""
}

// punctKeyCodes maps a punctuation character to the DOM code of
// its physical key on a US layout; the shifted characters share
// the code of the key that produces them.
var punctKeyCodes = map[string]string{
	"-": "Minus", "=": "Equal", "[": "BracketLeft", "]": "BracketRight",
	"\\": "Backslash", ";": "Semicolon", "'": "Quote", ",": "Comma",
	".": "Period", "/": "Slash", "`": "Backquote",
	"!": "Digit1", "@": "Digit2", "#": "Digit3", "$": "Digit4",
	"%": "Digit5", "^": "Digit6", "&": "Digit7", "*": "Digit8",
	"(": "Digit9", ")": "Digit0", "_": "Minus", "+": "Equal",
	"{": "BracketLeft", "}": "BracketRight", "|": "Backslash",
	":": "Semicolon", "\"": "Quote", "<": "Comma", ">": "Period",
	"?": "Slash", "~": "Backquote",
}

// editorFocused reports whether a text editor (a page control or
// the toolbar URL field) currently holds keyboard focus.
func (st *browserState) editorFocused(gtx layout.Context) bool {
	if st.toolbar != nil && st.toolbar.urlEd != nil && gtx.Focused(st.toolbar.urlEd) {
		return true
	}
	for _, w := range st.widgets {
		if gtx.Focused(w.ed) {
			return true
		}
	}
	return false
}

// pollKeys forwards this frame's key events to the page session.
func (st *browserState) pollKeys(gtx layout.Context) {
	if st.page.parsed == nil || st.editorFocused(gtx) || st.currentDialog() != nil {
		return
	}
	// Global key.Filters (Focus == nil) do not need event.Op; calling
	// event.Op here would register an opaque pointer hit area over the
	// window and block widgets laid out earlier (such as the toolbar).
	// The session is the authority on script focus: a script may
	// have moved or dropped it (blur(), removing the element)
	// since the viewer's last own focus change, so st.focusNode
	// alone can be stale. Ask once per frame.
	var target *dom.Node
	if f := st.page.parsed.Session.FocusedElement(); f != nil {
		target = f
	} else if st.page.doc != nil && st.page.doc.DOM != nil {
		target = st.page.doc.DOM.Body
	}
	if target == nil {
		return
	}
	const optional = key.ModCtrl | key.ModShift | key.ModAlt | key.ModCommand | key.ModSuper
	for _, name := range forwardKeyNames {
		for {
			ev, ok := gtx.Event(key.Filter{Name: name, Optional: optional})
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok {
				continue
			}
			// Modifier tests are bitmask tests: Gio's
			// Modifiers.Contain reports whether *all* the given
			// bits are set, which would make a Ctrl-only or
			// Cmd-only press slip through the checks below.
			ctrlOrCmd := ke.Modifiers&(key.ModCtrl|key.ModCommand) != 0
			// Browser shortcuts with modifiers stay with the browser.
			if ke.Modifiers.Contain(key.ModAlt) {
				continue
			}
			if ctrlOrCmd && (name == "R" || name == key.NameF5) {
				continue
			}
			typ := "keydown"
			if ke.State == key.Release {
				typ = "keyup"
			}
			shift := ke.Modifiers&key.ModShift != 0
			keyVal, code := domKey(name, shift)
			data := scripting.KeyData{
				Key: keyVal, Code: code,
				Ctrl:  ke.Modifiers.Contain(key.ModCtrl),
				Alt:   ke.Modifiers.Contain(key.ModAlt),
				Shift: shift,
				Meta:  ke.Modifiers&(key.ModCommand|key.ModSuper) != 0,
			}
			if ran, _ := st.page.parsed.Session.DispatchKey(typ, target, data); ran {
				fmt.Printf("JS %s key=%q\n", strings.ToUpper(typ), keyVal)
			}
		}
	}
}

func kioskEscape(gtx layout.Context) bool {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return false
		}
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			return true
		}
	}
}
