//go:build browser

package viewer

import (
	"fmt"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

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

// domKey maps a Gio key name to the DOM key value and code.
func domKey(n key.Name) (string, string) {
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
			return s, "Key" + s
		case r >= '0' && r <= '9':
			return s, "Digit" + s
		}
		return s, ""
	}
	if strings.HasPrefix(s, "F") {
		return s, s // F1 .. F12
	}
	return s, ""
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
	if st.page.parsed == nil || st.editorFocused(gtx) {
		return
	}
	event.Op(gtx.Ops, &st.keyTag)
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
			// Browser shortcuts with modifiers stay with the browser.
			if ke.Modifiers.Contain(key.ModAlt) {
				continue
			}
			if ke.Modifiers.Contain(key.ModCtrl|key.ModCommand) && (name == "R" || name == key.NameF5) {
				continue
			}
			typ := "keydown"
			if ke.State == key.Release {
				typ = "keyup"
			}
			keyVal, code := domKey(name)
			target := st.focusNode
			if target == nil && st.page.doc != nil && st.page.doc.DOM != nil {
				target = st.page.doc.DOM.Body
			}
			if target == nil {
				continue
			}
			data := scripting.KeyData{
				Key: keyVal, Code: code,
				Ctrl:  ke.Modifiers.Contain(key.ModCtrl),
				Alt:   ke.Modifiers.Contain(key.ModAlt),
				Shift: ke.Modifiers.Contain(key.ModShift),
				Meta:  ke.Modifiers.Contain(key.ModCommand | key.ModSuper),
			}
			if ran, _ := st.page.parsed.Session.DispatchKey(typ, target, data); ran {
				fmt.Printf("JS %s key=%q\n", strings.ToUpper(typ), keyVal)
			}
		}
	}
}
