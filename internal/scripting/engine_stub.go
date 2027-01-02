//go:build !asagao_js

package scripting

import (
	"context"
	"net/http"
	"net/url"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// stubEngine is the engine used when the asagao_js tag is absent: scripting
// is always disabled.
type stubEngine struct{}

func newEngine() Engine { return stubEngine{} }

func (stubEngine) Enabled() bool { return false }

func (stubEngine) Run(*dom.Document, []Script, func(level, text string)) {}

// stubSession is the Session implementation without scripting.
type stubSession struct{}

func newSession(*dom.Document, *url.URL, *webstorage.Store, func(level, text string)) sessionImpl {
	return stubSession{}
}

func newSessionBookmarks(*dom.Document, *url.URL, *webstorage.Store, func(level, text string), BookmarksProvider) sessionImpl {
	return stubSession{}
}

func (stubSession) run([]Script)                         {}
func (stubSession) runContext(context.Context, []Script) {}
func (stubSession) eval(string, string) (string, bool, error) {
	return "", false, ErrScriptingDisabled
}
func (stubSession) evalBool(string, string) (bool, error) {
	return false, ErrScriptingDisabled
}
func (stubSession) dispatchClick(*dom.Node) (bool, bool)         { return false, false }
func (stubSession) dispatchSubmit(*dom.Node) bool                { return false }
func (stubSession) dispatchEvent(string, *dom.Node) (bool, bool) { return false, false }
func (stubSession) dispatchMouse(string, *dom.Node, MouseData) (bool, bool) {
	return false, false
}
func (stubSession) dispatchKey(string, *dom.Node, KeyData) (bool, bool) { return false, false }
func (stubSession) focusElement(*dom.Node) bool                         { return false }
func (stubSession) blurElement(*dom.Node)                               {}
func (stubSession) focusedElement() *dom.Node                           { return nil }
func (stubSession) setControlValue(*dom.Node, string, bool, bool)       {}
func (stubSession) setEditableText(n *dom.Node, value string) {
	if dom.PlaintextEditor(n) {
		dom.SetTextContent(n, value)
	}
}
func (stubSession) dispatchToggle(*dom.Node, bool)                  {}
func (stubSession) requestCloseDialog(*dom.Node) bool               { return false }
func (stubSession) close()                                          {}
func (stubSession) setOnJobDone(func())                             {}
func (stubSession) setOnNavigate(func(string, bool, bool))          {}
func (stubSession) setOnSubmitForm(func(form, submitter *dom.Node)) {}
func (stubSession) setOnSameDocNavigate(func(SameDocNavigation))    {}
func (stubSession) setDialogHandler(DialogHandler)                  {}
func (stubSession) setHostWait(func(<-chan struct{}))               {}
func (stubSession) traverseHistory(int) bool                        { return false }
func (stubSession) setHTTPClient(*http.Client)                      {}
func (stubSession) setBaseDir(string)                               {}
func (stubSession) setGeometry(func(*dom.Node) Geometry)            {}
func (stubSession) setViewport(float64, float64)                    {}
func (stubSession) setReferrer(string)                              {}
func (stubSession) setUserAgent(string)                             {}
func (stubSession) setLanguages([]string)                           {}
func (stubSession) sync(fn func())                                  { fn() }
func (stubSession) republishFrames()                                {}
func (stubSession) document() *dom.Document                         { return nil }
func (stubSession) inFrame(n *dom.Node) bool                        { return false }
func (stubSession) frameSession(el *dom.Node) sessionImpl           { return nil }
func (stubSession) jobsDone() int64                                 { return 0 }
func (stubSession) dirtyJobs() int64                                { return 0 }
func (stubSession) mutatingJobs() int64                             { return 0 }
func (stubSession) busy() bool                                      { return false }
func (stubSession) interrupt()                                      {}
func (stubSession) jobLimitEvents() []JobLimitEvent                 { return nil }

func (stubSession) setClipboard(func(ClipboardRequest) bool) {}
