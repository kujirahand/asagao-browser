// Package runcmd implements "gao run script.js [args...]": it runs a
// user JavaScript program that drives a headless asagao tab through
// the Selenium-style API of internal/driver (Issue #287, stage 1).
// With -e (Issue #319) the program comes from the command line
// instead of a file: "gao run -e 'console.log(3+5)'" prints 8, and
// any positional arguments are passed to the program as script
// arguments (asagao.args), not treated as a script file.
//
// The control script runs in its own JavaScript runtime (see
// internal/driver/jsbind), strictly separate from the page's
// runtime: page scripts never see the driver globals. The command
// needs a JavaScript build (the asagao_js tag); without one it
// reports that and exits 1.
//
// Profiles: by default the run uses a throwaway profile — cookies,
// the HTTP cache and Web Storage live in a temporary directory that
// is deleted when the run ends, so the user's own stores are never
// touched. -profile dir keeps them in dir instead.
package runcmd

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/driver/jsbind"
)

// stringValues collects a repeatable string flag. Registering the
// same value under two names (-e and -eval) makes them aliases that
// append to one list, in command-line order.
type stringValues []string

func (v *stringValues) String() string {
	if v == nil || len(*v) == 0 {
		return ""
	}
	return (*v)[len(*v)-1]
}

func (v *stringValues) Set(s string) error {
	*v = append(*v, s)
	return nil
}

// Run executes the run command and returns the process exit code:
// 0 on success, 1 on a script or navigation failure, 2 on usage
// errors.
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	lg := clog.NewAuto(stderr)
	timeout := fs.Duration("timeout", browser.DefaultTimeout, "longest time to wait for scripts to settle after a load")
	settle := fs.Duration("settle", browser.DefaultSettle, "the page counts as settled when no script job has run for this long")
	profile := fs.String("profile", "", "profile directory for cookies, cache and Web Storage (default: a temporary directory, deleted at the end)")
	var evals stringValues
	visible := fs.Bool("visible", false, "show the driven page in a window (browser build only)")
	fs.Var(&evals, "e", "run the given JavaScript code in the control runtime (repeatable; positional arguments become asagao.args)")
	fs.Var(&evals, "eval", "alias for -e")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: run [flags] script.js [args...]")
		fmt.Fprintln(stderr, "       run [flags] -e code [args...]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	var script string
	var scriptArgs []string
	if len(evals) > 0 {
		// Eval mode: every positional argument is a script
		// argument, never a script file name.
		scriptArgs = rest
	} else {
		if len(rest) == 0 {
			fs.Usage()
			return 2
		}
		script, scriptArgs = rest[0], rest[1:]
	}

	if !jsbind.Enabled() {
		lg.Errorf("run: this build has no JavaScript (build with -tags asagao_js)\n")
		return 1
	}

	// cleanup undoes the setup below in reverse order. It runs when
	// Run returns; with -visible the window may end the process
	// before that, so the window code calls it too (it is idempotent).
	var cleanups []func()
	cleanup := sync.OnceFunc(func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	})
	defer cleanup()

	profileDir := *profile
	if profileDir == "" {
		tmp, err := os.MkdirTemp("", "asagao-run-profile-")
		if err != nil {
			lg.Errorf("run: %v\n", err)
			return 1
		}
		cleanups = append(cleanups, func() { os.RemoveAll(tmp) })
		profileDir = tmp
	} else if err := os.MkdirAll(profileDir, 0o700); err != nil {
		lg.Errorf("run: %v\n", err)
		return 1
	} else {
		// MkdirAll leaves an existing directory's mode untouched;
		// tighten a profile an older version created looser. The
		// directory is the explicit -profile choice, so chmod is
		// safe here.
		if err := os.Chmod(profileDir, 0o700); err != nil {
			lg.Warnf("run: warning: cannot tighten permissions of profile directory %s: %v\n", profileDir, err)
		}
	}
	// Web Storage has no per-loader setting; its store path comes
	// from the environment. Point it into the profile unless the
	// user already chose a location.
	if _, ok := os.LookupEnv("ASAGAO_STORAGE_FILE"); !ok {
		os.Setenv("ASAGAO_STORAGE_FILE", filepath.Join(profileDir, "localstorage.json"))
		cleanups = append(cleanups, func() { os.Unsetenv("ASAGAO_STORAGE_FILE") })
	}

	loader := browser.NewLoaderAt(stderr, filepath.Join(profileDir, "cookies.json"), filepath.Join(profileDir, "cache"))
	newTabDriver := func() *driver.Driver {
		tab := browser.NewTab(loader)
		tab.Timeout = *timeout
		tab.Settle = *settle
		tab.Warn = func(msg string) { lg.Warnf("warning: %s\n", msg) }
		return driver.New(tab)
	}
	d := newTabDriver()
	// Every driver created during the run (the initial one plus any
	// Builder-built ones) is closed at the end; scripts may quit
	// theirs earlier — Quit is idempotent.
	var driversMu sync.Mutex
	drivers := []*driver.Driver{d}
	cleanups = append(cleanups, func() {
		driversMu.Lock()
		defer driversMu.Unlock()
		for _, drv := range drivers {
			drv.Quit()
		}
	})

	// runScript runs the control program and returns the exit code.
	// With -visible it runs on its own goroutine while the window
	// owns the main one.
	runScript := func() int {
		b := jsbind.New(d, scriptArgs, stdout, stderr)
		b.SetDriverFactory(func() (*driver.Driver, error) {
			nd := newTabDriver()
			driversMu.Lock()
			drivers = append(drivers, nd)
			driversMu.Unlock()
			return nd, nil
		})
		if len(evals) > 0 {
			for i, source := range evals {
				if err := b.RunScript(fmt.Sprintf("<eval %d>", i+1), source); err != nil {
					lg.Errorf("%v\n", err)
					return 1
				}
			}
			return 0
		}
		if err := b.RunFile(script); err != nil {
			lg.Errorf("%v\n", err)
			return 1
		}
		return 0
	}
	if *visible {
		// Only the initial driver's tab is shown; Builder-built
		// drivers stay headless.
		return runVisible(runScript, d.Tab(), stderr, cleanup)
	}
	return runScript()
}
