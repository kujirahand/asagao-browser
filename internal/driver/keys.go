package driver

import "github.com/kujirahand/asagao-browser/internal/scripting"

// WebDriver key codes: the private-use code points of the W3C
// WebDriver "keyboard actions" table, which are also Selenium's
// Keys values. A control script (stage 1) or a WebDriver client
// (stage 2) sends them inside the sendKeys text; Element.SendKeys
// interprets them as follows:
//
//   - Enter / Return: implicit form submission (as in stage 1).
//   - Backspace: deletes the last character of the value, with
//     keydown/keyup events. Delete: key events only — the caret
//     model of this driver is "always at the end", so there is
//     nothing to forward-delete.
//   - Tab: key events, then focus moves to the next focusable
//     element (the scripting session has a real focus model).
//   - Clear: key events, then the value is emptied.
//   - Shift / Control / Alt / Meta: held modifiers. The keydown
//     fires when the code arrives; subsequent special keys carry
//     the modifier flags until the Null code (U+E000) or the end
//     of the sendKeys call releases them with keyup events.
//   - Space and the numpad / punctuation codes type their
//     character, like ordinary text.
//   - Everything else (arrows, Home/End, PageUp/PageDown, Escape,
//     function keys, ...): keydown/keyup events only.
//
// Ordinary (non-PUA) characters keep the stage 1 behaviour: they
// are appended to the value and fire input/change, with no key
// events.
type keyKind int

const (
	keyDispatch keyKind = iota // keydown/keyup only
	keyText                    // types text (the info's text)
	keyModifier                // held modifier (the info's mod field)
	keyEnter
	keyBackspace
	keyDelete
	keyTab
	keyClear
	keyRelease // Null: release all held modifiers
)

type keyInfo struct {
	key  string // KeyboardEvent.key
	code string // KeyboardEvent.code
	kind keyKind
	text string // for keyText
	mod  string // for keyModifier: "ctrl", "alt", "shift" or "meta"
}

var keyTable = map[rune]keyInfo{
	'\uE000': {key: "", code: "", kind: keyRelease},
	'\uE001': {key: "Cancel", code: "Cancel", kind: keyDispatch},
	'\uE002': {key: "Help", code: "Help", kind: keyDispatch},
	'\uE003': {key: "Backspace", code: "Backspace", kind: keyBackspace},
	'\uE004': {key: "Tab", code: "Tab", kind: keyTab},
	'\uE005': {key: "Clear", code: "Clear", kind: keyClear},
	'\uE006': {key: "Enter", code: "Enter", kind: keyEnter},
	'\uE007': {key: "Enter", code: "Enter", kind: keyEnter},
	'\uE008': {key: "Shift", code: "ShiftLeft", kind: keyModifier, mod: "shift"},
	'\uE009': {key: "Control", code: "ControlLeft", kind: keyModifier, mod: "ctrl"},
	'\uE00A': {key: "Alt", code: "AltLeft", kind: keyModifier, mod: "alt"},
	'\uE00B': {key: "Pause", code: "Pause", kind: keyDispatch},
	'\uE00C': {key: "Escape", code: "Escape", kind: keyDispatch},
	'\uE00D': {key: " ", code: "Space", kind: keyText, text: " "},
	'\uE00E': {key: "PageUp", code: "PageUp", kind: keyDispatch},
	'\uE00F': {key: "PageDown", code: "PageDown", kind: keyDispatch},
	'\uE010': {key: "End", code: "End", kind: keyDispatch},
	'\uE011': {key: "Home", code: "Home", kind: keyDispatch},
	'\uE012': {key: "ArrowLeft", code: "ArrowLeft", kind: keyDispatch},
	'\uE013': {key: "ArrowUp", code: "ArrowUp", kind: keyDispatch},
	'\uE014': {key: "ArrowRight", code: "ArrowRight", kind: keyDispatch},
	'\uE015': {key: "ArrowDown", code: "ArrowDown", kind: keyDispatch},
	'\uE016': {key: "Insert", code: "Insert", kind: keyDispatch},
	'\uE017': {key: "Delete", code: "Delete", kind: keyDelete},
	'\uE018': {key: ";", code: "Semicolon", kind: keyText, text: ";"},
	'\uE019': {key: "=", code: "Equal", kind: keyText, text: "="},
	'\uE01A': {key: "0", code: "Numpad0", kind: keyText, text: "0"},
	'\uE01B': {key: "1", code: "Numpad1", kind: keyText, text: "1"},
	'\uE01C': {key: "2", code: "Numpad2", kind: keyText, text: "2"},
	'\uE01D': {key: "3", code: "Numpad3", kind: keyText, text: "3"},
	'\uE01E': {key: "4", code: "Numpad4", kind: keyText, text: "4"},
	'\uE01F': {key: "5", code: "Numpad5", kind: keyText, text: "5"},
	'\uE020': {key: "6", code: "Numpad6", kind: keyText, text: "6"},
	'\uE021': {key: "7", code: "Numpad7", kind: keyText, text: "7"},
	'\uE022': {key: "8", code: "Numpad8", kind: keyText, text: "8"},
	'\uE023': {key: "9", code: "Numpad9", kind: keyText, text: "9"},
	'\uE024': {key: "*", code: "NumpadMultiply", kind: keyText, text: "*"},
	'\uE025': {key: "+", code: "NumpadAdd", kind: keyText, text: "+"},
	'\uE026': {key: ",", code: "NumpadComma", kind: keyText, text: ","},
	'\uE027': {key: "-", code: "NumpadSubtract", kind: keyText, text: "-"},
	'\uE028': {key: ".", code: "NumpadDecimal", kind: keyText, text: "."},
	'\uE029': {key: "/", code: "NumpadDivide", kind: keyText, text: "/"},
	'\uE031': {key: "F1", code: "F1", kind: keyDispatch},
	'\uE032': {key: "F2", code: "F2", kind: keyDispatch},
	'\uE033': {key: "F3", code: "F3", kind: keyDispatch},
	'\uE034': {key: "F4", code: "F4", kind: keyDispatch},
	'\uE035': {key: "F5", code: "F5", kind: keyDispatch},
	'\uE036': {key: "F6", code: "F6", kind: keyDispatch},
	'\uE037': {key: "F7", code: "F7", kind: keyDispatch},
	'\uE038': {key: "F8", code: "F8", kind: keyDispatch},
	'\uE039': {key: "F9", code: "F9", kind: keyDispatch},
	'\uE03A': {key: "F10", code: "F10", kind: keyDispatch},
	'\uE03B': {key: "F11", code: "F11", kind: keyDispatch},
	'\uE03C': {key: "F12", code: "F12", kind: keyDispatch},
	'\uE03D': {key: "Meta", code: "MetaLeft", kind: keyModifier, mod: "meta"},
	'\uE040': {key: "Meta", code: "MetaLeft", kind: keyModifier, mod: "meta"},
}

// dispatchKey fires keydown and keyup for info at the element's
// node, carrying the currently held modifier flags.
func (e *Element) dispatchKey(info keyInfo, mods scripting.KeyData) {
	d := scripting.KeyData{
		Key: info.key, Code: info.code,
		Ctrl: mods.Ctrl, Alt: mods.Alt, Shift: mods.Shift, Meta: mods.Meta,
	}
	sess := e.d.tab.Session()
	sess.DispatchKey("keydown", e.node, d)
	sess.DispatchKey("keyup", e.node, d)
}

// dispatchKeyPhase fires a single phase ("keydown" or "keyup"),
// used for held modifiers whose press and release are separated
// by the rest of the sendKeys text.
func (e *Element) dispatchKeyPhase(phase string, info keyInfo, mods scripting.KeyData) {
	d := scripting.KeyData{
		Key: info.key, Code: info.code,
		Ctrl: mods.Ctrl, Alt: mods.Alt, Shift: mods.Shift, Meta: mods.Meta,
	}
	e.d.tab.Session().DispatchKey(phase, e.node, d)
}

func setMod(mods *scripting.KeyData, mod string, on bool) {
	switch mod {
	case "ctrl":
		mods.Ctrl = on
	case "alt":
		mods.Alt = on
	case "shift":
		mods.Shift = on
	case "meta":
		mods.Meta = on
	}
}
