//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// loadLivePage loads a page with a control, a label, a link and an image.
func loadLivePage(t *testing.T, script string) loadedPage {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.html")
	src := `<!doctype html><title>T</title><form><label for=c>L</label><input id=c type=checkbox checked><input name=q value=v><input type=submit></form><a href=x>link</a><img src=i.png>` + script
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(p, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	return lp
}

// Showing a page neither reads its DOM nor waits for its session: a job
// edits the tree for as long as apply runs (Issue #1003). Under -race any
// read is reported; a wait never ends and trips the timeout.
func TestApplyWhileScriptEditsDOM(t *testing.T) {
	if !scripting.New().Enabled() {
		t.Skip("needs JavaScript")
	}
	lp := loadLivePage(t, "")
	st := newTabState(newToolbar())
	started, stop, edited := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(edited)
		lp.parsed.Session.Sync(func() {
			doc := lp.parsed.Doc
			body, kids := doc.Body, doc.Body.Children
			for i := 0; ; i++ {
				doc.Body = body
				body.Children = kids[:len(kids)-i%2]
				for _, n := range kids {
					if n.Attr != nil {
						n.Attr["data-x"] = "y"
					}
				}
				if i == 0 {
					close(started)
				}
				select {
				case <-stop:
					return
				default:
				}
			}
		})
	}()
	<-started
	done := make(chan struct{})
	go func() { st.apply(lp); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("apply waits for the running script")
	}
	close(stop)
	<-edited
	<-done
	if len(st.widgets) != 1 || len(st.checkables) != 1 || len(st.submits) != 1 || len(st.labels) != 1 || len(st.page.clicks) != 1 || len(st.elemBoxes) == 0 {
		t.Errorf("widgets=%d checks=%d submits=%d labels=%d links=%d boxes=%d", len(st.widgets), len(st.checkables), len(st.submits), len(st.labels), len(st.page.clicks), len(st.elemBoxes))
	}
	if !st.checks.Checked(st.checkables[0].ctrl.Node) {
		t.Error("initial checked state lost")
	}
	st.closeNow()
}

// A change a script made between the load and apply still causes a
// relayout.
func TestApplyNoticesEarlierJobs(t *testing.T) {
	if !scripting.New().Enabled() {
		t.Skip("needs JavaScript")
	}
	lp := loadLivePage(t, `<script>setTimeout(function(){document.body.appendChild(document.createElement("textarea"))},30)</script>`)
	for deadline := time.Now().Add(10 * time.Second); lp.parsed.Session.DirtyJobs() == lp.jobsAtLoad; {
		if time.Now().After(deadline) {
			t.Fatal("timer did not run")
		}
		time.Sleep(5 * time.Millisecond)
	}
	st := newTabState(newToolbar())
	defer st.closeNow()
	st.apply(lp)
	if lp.parsed.Session.DirtyJobs() == st.jobsLaidOut {
		t.Fatal("the change would never be shown")
	}
	st.relayout()
	if len(st.widgets) != 2 {
		t.Errorf("widgets = %d, want the added textarea too", len(st.widgets))
	}
}
