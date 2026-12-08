//go:build asagao_js

package scripting

import (
	"net/url"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// defaultTimeLimit bounds the running time of one job (the initial
// scripts as a whole, one timer callback, or one event dispatch).
const defaultTimeLimit = 5 * time.Second

// defaultMemLimit bounds the JS heap during one job. A watchdog polls
// the process heap and interrupts the runtime past the limit; the figure
// is approximate (it is the whole process heap, sampled), not a hard cap.
// Initial scripts are judged against the absolute heap size; callback
// jobs (timers, observers, events, network callbacks) are judged by the
// heap growth during the job against the same budget (Issue #496).
const defaultMemLimit = 256 << 20

// memCeilingFactor scales memLimit into an absolute heap ceiling for
// callback jobs (1GiB at the default). The per-job growth budget cannot
// stop a slow leak that adds just under the budget in every job, so the
// ceiling backs it up. It is an emergency backstop, not a working
// budget: measured on the Yahoo! News page, the heap kept growing past
// 700MiB even with a 1GiB cap.
const memCeilingFactor = 4

// sobekEngine runs scripts on sobek. Its Run is a one-shot convenience over
// a Session: it runs the scripts, then closes the session.
type sobekEngine struct {
	// timeLimit is the budget for one job; tests shorten it.
	timeLimit time.Duration
	// memLimit is the heap budget for one job; tests lower it.
	memLimit uint64
}

func newEngine() Engine {
	return &sobekEngine{timeLimit: effectiveTimeLimit(), memLimit: defaultMemLimit}
}

func (*sobekEngine) Enabled() bool { return true }

func (e *sobekEngine) Run(doc *dom.Document, scripts []Script, log func(level, text string)) {
	s := startSession(doc, nil, nil, log, realClock{}, e.timeLimit, e.memLimit)
	defer s.close()
	s.run(scripts)
}

func newSession(doc *dom.Document, pageURL *url.URL, store *webstorage.Store, log func(level, text string)) sessionImpl {
	return startSession(doc, pageURL, store, log, realClock{}, effectiveTimeLimit(), defaultMemLimit)
}

func newSessionBookmarks(doc *dom.Document, pageURL *url.URL, store *webstorage.Store, log func(level, text string), bm BookmarksProvider) sessionImpl {
	s := startSession(doc, pageURL, store, log, realClock{}, effectiveTimeLimit(), defaultMemLimit)
	if bm != nil {
		s.bookmarks = bm
		s.installAsagao()
	}
	return s
}
