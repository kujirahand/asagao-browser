//go:build asagao_js

package scripting

import (
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// defaultTimeLimit bounds the total running time of one Run call.
const defaultTimeLimit = 5 * time.Second

// gojaEngine runs scripts on goja. There is no DOM yet (J-2), so document
// and window are undefined; only console is provided.
type gojaEngine struct {
	// timeLimit is the budget for a whole Run call; tests shorten it.
	timeLimit time.Duration
}

func newEngine() Engine { return &gojaEngine{timeLimit: defaultTimeLimit} }

func (*gojaEngine) Enabled() bool { return true }

func (e *gojaEngine) Run(scripts []Script, log func(level, text string)) {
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

	timer := time.AfterFunc(e.timeLimit, func() { vm.Interrupt("time limit exceeded") })
	defer timer.Stop()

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
