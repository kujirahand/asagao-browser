package scripting

// DialogKind identifies a browser dialog type.
type DialogKind int

const (
	// DialogAlert is an alert dialog.
	DialogAlert DialogKind = iota
	// DialogConfirm is a confirmation dialog.
	DialogConfirm
	// DialogPrompt is a prompt dialog.
	DialogPrompt
)

// String returns the dialog type name.
func (k DialogKind) String() string {
	switch k {
	case DialogAlert:
		return "alert"
	case DialogConfirm:
		return "confirm"
	case DialogPrompt:
		return "prompt"
	default:
		return "unknown"
	}
}

// DialogRequest describes a dialog requested by a script. Default is the
// prompt's default value.
type DialogRequest struct {
	Kind    DialogKind
	Message string
	Default string
}

// DialogHandler handles dialogs requested by scripts. It is called
// synchronously on the JS loop goroutine and blocks script execution until it
// returns, exactly like a modal dialog in a real browser; ok=false means the
// user dismissed/cancelled. For alert, return values are ignored. For confirm,
// ok=true means OK/yes. For prompt, ok=true means OK with text as the entered
// value.
type DialogHandler interface {
	ShowDialog(req DialogRequest) (text string, ok bool)
}

// DialogHandlerFunc adapts a function to a DialogHandler.
type DialogHandlerFunc func(DialogRequest) (string, bool)

// ShowDialog implements DialogHandler.
func (f DialogHandlerFunc) ShowDialog(req DialogRequest) (string, bool) {
	return f(req)
}
