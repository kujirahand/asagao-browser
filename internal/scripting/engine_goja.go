//go:build asagao_js

package scripting

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/dop251/goja"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// defaultTimeLimit bounds the total running time of one Run call.
const defaultTimeLimit = 5 * time.Second

// defaultMemLimit bounds the JS heap of one Run call. A watchdog polls
// the process heap and interrupts the runtime past the limit; the figure
// is approximate (it is the whole process heap, sampled), not a hard cap.
const defaultMemLimit = 256 << 20

// gojaEngine runs scripts on goja. It provides console, a read-only
// document (see dom_goja.go) and window, an alias of the global object.
type gojaEngine struct {
	// timeLimit is the budget for a whole Run call; tests shorten it.
	timeLimit time.Duration
	// memLimit is the heap budget for a whole Run call; tests lower it.
	memLimit uint64
}

func newEngine() Engine {
	return &gojaEngine{timeLimit: defaultTimeLimit, memLimit: defaultMemLimit}
}

func (*gojaEngine) Enabled() bool { return true }

func (e *gojaEngine) Run(doc *dom.Document, scripts []Script, log func(level, text string)) {
	vm := goja.New()
	console := vm.NewObject()
	for _, level := range []string{"log", "info", "warn", "error"} {
		level := level
		console.Set(level, func(call goja.FunctionCall) goja.Value {
			parts := make([]string, len(call.Arguments))
			for i, a := range call.Arguments {
				parts[i] = a.String()
			}
			log(level, strings.Join(parts, " "))
			return goja.Undefined()
		})
	}
	vm.Set("console", console)
	root := installDocument(vm, doc)
	// Scripts may remove or replace body and frameset; point the
	// document fields layout reads at the live tree when Run ends,
	// however it ends.
	defer resyncDocument(doc, root)

	timer := time.AfterFunc(e.timeLimit, func() { vm.Interrupt("time limit exceeded") })
	defer timer.Stop()
	if e.memLimit > 0 {
		done := make(chan struct{})
		defer close(done)
		go func() {
			tick := time.NewTicker(25 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-done:
					return
				case <-tick.C:
					var m runtime.MemStats
					runtime.ReadMemStats(&m)
					if m.HeapAlloc > e.memLimit {
						vm.Interrupt("memory limit exceeded")
						return
					}
				}
			}
		}()
	}

	for _, s := range scripts {
		_, err := vm.RunScript(s.Name, s.Source)
		if err == nil {
			continue
		}
		if _, ok := err.(*goja.InterruptedError); ok {
			log("error", fmt.Sprintf("%s: %v (remaining scripts skipped)", s.Name, err))
			return
		}
		log("error", fmt.Sprintf("%s: %v", s.Name, err))
	}
}
