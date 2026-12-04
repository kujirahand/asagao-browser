// Package runcmd implements "gao run script.js [args...]": it runs a
// user JavaScript program that drives a headless asagao tab through
// the Selenium-style API of internal/driver (Issue #287, stage 1).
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
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/driver/jsbind"
)

// Run executes the run command and returns the process exit code:
// 0 on success, 1 on a script or navigation failure, 2 on usage
// errors.
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	timeout := fs.Duration("timeout", browser.DefaultTimeout, "longest time to wait for scripts to settle after a load")
	settle := fs.Duration("settle", browser.DefaultSettle, "the page counts as settled when no script job has run for this long")
	profile := fs.String("profile", "", "profile directory for cookies, cache and Web Storage (default: a temporary directory, deleted at the end)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: run [flags] script.js [args...]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return 2
	}
	script, scriptArgs := rest[0], rest[1:]

	if !jsbind.Enabled() {
		fmt.Fprintln(stderr, "run: this build has no JavaScript (build with -tags asagao_js)")
		return 1
	}

	profileDir := *profile
	if profileDir == "" {
		tmp, err := os.MkdirTemp("", "asagao-run-profile-")
		if err != nil {
			fmt.Fprintf(stderr, "run: %v\n", err)
			return 1
		}
		defer os.RemoveAll(tmp)
		profileDir = tmp
	} else if err := os.MkdirAll(profileDir, 0o700); err != nil {
		fmt.Fprintf(stderr, "run: %v\n", err)
		return 1
	} else {
		// MkdirAll leaves an existing directory's mode untouched;
		// tighten a profile an older version created looser. The
		// directory is the explicit -profile choice, so chmod is
		// safe here.
		if err := os.Chmod(profileDir, 0o700); err != nil {
			fmt.Fprintf(stderr, "run: warning: cannot tighten permissions of profile directory %s: %v\n", profileDir, err)
		}
	}
	// Web Storage has no per-loader setting; its store path comes
	// from the environment. Point it into the profile unless the
	// user already chose a location.
	if _, ok := os.LookupEnv("ASAGAO_STORAGE_FILE"); !ok {
		os.Setenv("ASAGAO_STORAGE_FILE", filepath.Join(profileDir, "localstorage.json"))
		defer os.Unsetenv("ASAGAO_STORAGE_FILE")
	}

	loader := browser.NewLoaderAt(stderr, filepath.Join(profileDir, "cookies.json"), filepath.Join(profileDir, "cache"))
	newTabDriver := func() *driver.Driver {
		tab := browser.NewTab(loader)
		tab.Timeout = *timeout
		tab.Settle = *settle
		tab.Warn = func(msg string) { fmt.Fprintf(stderr, "warning: %s\n", msg) }
		return driver.New(tab)
	}
	d := newTabDriver()
	// Every driver created during the run (the initial one plus any
	// Builder-built ones) is closed at the end; scripts may quit
	// theirs earlier — Quit is idempotent.
	drivers := []*driver.Driver{d}
	defer func() {
		for _, drv := range drivers {
			drv.Quit()
		}
	}()

	start := time.Now()
	_ = start
	b := jsbind.New(d, scriptArgs, stdout, stderr)
	b.SetDriverFactory(func() (*driver.Driver, error) {
		nd := newTabDriver()
		drivers = append(drivers, nd)
		return nd, nil
	})
	if err := b.RunFile(script); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	return 0
}
