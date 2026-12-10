package rendercmd

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"syscall"
)

// startCPUProfile starts a runtime/pprof CPU profile written to path
// (Issue #658). The returned stop function ends the profile and closes
// the file; it is safe to call more than once. The profile is opt-in:
// nothing here runs unless -cpuprofile is given.
func startCPUProfile(path string) (stop func(), err error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("-cpuprofile: %w", err)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("-cpuprofile: %w", err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			pprof.StopCPUProfile()
			f.Close()
		})
	}, nil
}

// exitOnSignal makes SIGINT and SIGTERM run finish and then exit with the
// conventional 128+signal status, so a run that is cut off (a timeout in
// a benchmark script, Ctrl-C on a slow page) still leaves its CPU profile
// and load breakdown behind. The returned cancel removes the handler; the
// normal return path of run calls it. cancel disarms the handler first, so
// a signal that was already delivered cannot make a normal exit os.Exit,
// and waits for the handler goroutine to finish.
func exitOnSignal(stderr io.Writer, finish func()) (cancel func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	exited := make(chan struct{})
	var disarmed atomic.Bool
	go func() {
		defer close(exited)
		select {
		case sig := <-ch:
			if disarmed.Load() {
				return
			}
			fmt.Fprintf(stderr, "interrupted (%v): writing profiles before exit\n", sig)
			finish()
			code := 130
			if sig == syscall.SIGTERM {
				code = 143
			}
			os.Exit(code)
		case <-done:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			disarmed.Store(true)
			signal.Stop(ch)
			close(done)
			<-exited
		})
	}
}
