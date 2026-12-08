//go:build asagao_js

package scripting

// MEASURE-MERCARI (temporary, branch measure/mercari-messageport):
// instrumentation for the Mercari MessagePort time-limit
// investigation. Enabled by ASAGAO_MEASURE_MP=1; lines go to stderr
// so they do not mix with the page console. ASAGAO_TIME_LIMIT_SEC
// overrides the per-job time limit for causal experiments (does the
// page body appear when the budget is larger?).

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var measureMPEnabled = os.Getenv("ASAGAO_MEASURE_MP") == "1"

var (
	mpChannels   atomic.Int64
	mpPosts      atomic.Int64
	mpDeliveries atomic.Int64
	mtRuns       atomic.Int64
	drainCalls   atomic.Int64
	mpStartNano  atomic.Int64
)

func measureMPStart() {
	mpStartNano.CompareAndSwap(0, time.Now().UnixNano())
}

func measureMPElapsed() time.Duration {
	t := mpStartNano.Load()
	if t == 0 {
		return 0
	}
	return time.Since(time.Unix(0, t))
}

func measureMPLog(format string, args ...any) {
	if !measureMPEnabled {
		return
	}
	fmt.Fprintf(os.Stderr, "[measure-mp +%s] %s\n",
		measureMPElapsed().Round(time.Millisecond), fmt.Sprintf(format, args...))
}

func measureMPCounters() string {
	return fmt.Sprintf("channels=%d posts=%d deliveries=%d microtasks=%d drains=%d",
		mpChannels.Load(), mpPosts.Load(), mpDeliveries.Load(), mtRuns.Load(), drainCalls.Load())
}

// measureMPPatchSource rewrites the React Scheduler chunk (the one
// defining unstable_IdlePriority) to log, via console.log: every
// 1000th executed task with its callback name/source head, every
// 2000th performWorkUntilDeadline turn, and every 1000th task
// continuation. MEASURE-MERCARI only; a no-op unless enabled and the
// distinctive minified fragments are present.
func measureMPPatchSource(name, src string) string {
	if !measureMPEnabled || !strings.Contains(src, "unstable_IdlePriority") {
		return src
	}
	orig := src
	src = strings.Replace(src,
		`var s=o(m.expirationTime<=e)`,
		`var s=(window.__mt&&window.__mt(o),o(m.expirationTime<=e))`, -1)
	src = strings.Replace(src,
		`m.callback=s,S(e),t=!0;break t`,
		`m.callback=s,window.__mc&&window.__mc(),S(e),t=!0;break t`, -1)
	src = strings.Replace(src,
		`function I(){if(b=!1,E)`,
		`function I(){if(window.__mi&&window.__mi(),b=!1,E)`, -1)
	if src == orig {
		measureMPLog("scheduler chunk found in %s but no patch site matched", name)
		return src
	}
	measureMPLog("patched scheduler chunk in script %s (len %d)", name, len(src))
	prologue := `window.__mtc=0;window.__mic=0;window.__mcc=0;` +
		`window.__mt=function(o){var n=++window.__mtc;if(n%1000===1){console.log("MT-TASK #"+n+" continuations="+window.__mcc+" cbName="+(o.name||"")+" cbSrc="+String(o).slice(0,110))}};` +
		`window.__mi=function(){var n=++window.__mic;if(n%2000===1){var m=document.querySelector("main");console.log("MT-TURN #"+n+" tasks="+window.__mtc+" els="+document.getElementsByTagName("*").length+" mainKids="+(m?m.childElementCount:-1)+" bodyTextLen="+(document.body?document.body.textContent.length:-1))}};` +
		`window.__mc=function(){window.__mcc++};`
	return prologue + src
}

// effectiveTimeLimit returns the per-job time limit for new sessions.
// MEASURE-MERCARI: ASAGAO_TIME_LIMIT_SEC overrides the default so the
// limit can be varied experimentally without rebuilding.
func effectiveTimeLimit() time.Duration {
	if v := os.Getenv("ASAGAO_TIME_LIMIT_SEC"); v != "" {
		if sec, err := strconv.ParseFloat(v, 64); err == nil && sec > 0 {
			return time.Duration(sec * float64(time.Second))
		}
	}
	return defaultTimeLimit
}
