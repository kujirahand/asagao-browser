//go:build asagao_js

package scripting

import (
	"net/url"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// defaultTimeLimit bounds the running time of one job (the initial
// scripts as a whole, one timer callback, or one event dispatch). The
// limit is enforced in stages: at the limit the job gets a catchable
// InterruptError so it can clean up; a job still running one more limit
// later is interrupted uncatchably (finally blocks still run), and after
// hardInterruptGrace more its cleanup is abandoned too.
const defaultTimeLimit = 5 * time.Second

// hardInterruptGrace is how long the second (uncatchable, finally-running)
// interrupt may take before the third stage abandons finally blocks. A
// job's total time is therefore bounded by limit + limit + hardGrace.
func hardInterruptGrace(limit time.Duration) time.Duration {
	return min(time.Second, limit)
}

// defaultMemLimit bounds the JS heap during one job. A watchdog polls
// the process heap and interrupts the runtime past the limit; the figure
// is approximate (it is the whole process heap, sampled), not a hard cap.
// Every job (initial scripts, timers, observers, events, network
// callbacks) is judged by the heap growth during the job against this
// budget, not by the absolute heap size, so a high process-wide
// baseline does not interrupt it (Issues #496, #779).
const defaultMemLimit = 256 << 20

// memCeilingFactor scales memLimit into an absolute heap ceiling for
// jobs (1GiB at the default). The per-job growth budget cannot
// stop a slow leak that adds just under the budget in every job, so the
// ceiling backs it up. It is an emergency backstop, not a working
// budget: measured on the Yahoo! News page, the heap kept growing past
// 700MiB even with a 1GiB cap.
const memCeilingFactor = 4

// jswaniEngine runs scripts on jswani. Its Run is a one-shot convenience over
// a Session: it runs the scripts, then closes the session.
type jswaniEngine struct {
	// timeLimit is the budget for one job; tests shorten it.
	timeLimit time.Duration
	// memLimit is the heap budget for one job; tests lower it.
	memLimit uint64
}

func newEngine() Engine {
	return &jswaniEngine{timeLimit: defaultTimeLimit, memLimit: defaultMemLimit}
}

func (*jswaniEngine) Enabled() bool { return true }

func (e *jswaniEngine) Run(doc *dom.Document, scripts []Script, log func(level, text string)) {
	s := startSession(doc, nil, nil, log, realClock{}, e.timeLimit, e.memLimit)
	defer s.close()
	s.run(scripts)
}

func newSession(doc *dom.Document, pageURL *url.URL, store *webstorage.Store, log func(level, text string)) sessionImpl {
	return startSession(doc, pageURL, store, log, realClock{}, defaultTimeLimit, defaultMemLimit)
}

func newSessionBookmarks(doc *dom.Document, pageURL *url.URL, store *webstorage.Store, log func(level, text string), bm BookmarksProvider) sessionImpl {
	s := startSession(doc, pageURL, store, log, realClock{}, defaultTimeLimit, defaultMemLimit)
	if bm != nil {
		s.bookmarks = bm
		s.installAsagao()
	}
	return s
}
