// Package mcpcmd implements "gao mcp": a Model Context Protocol (MCP)
// server over stdio (newline-delimited JSON-RPC 2.0) that lets AI agents
// drive a headless asagao tab through internal/driver and query elements
// with their layout BoxGeometry (Issue #648).
//
// Transport: requests are read one JSON-RPC 2.0 object per line from
// stdin, and responses are written one JSON-RPC 2.0 object per line to
// stdout. All diagnostics, warnings and loader logs go to stderr so
// stdout stays strictly valid JSON-RPC.
//
// Profiles work as in "gao run": by default a throwaway profile
// (cookies, HTTP cache and Web Storage in a temporary directory,
// deleted at shutdown); -profile dir keeps them in dir instead.
//
// Security: by default navigate only accepts http:// and https:// URLs
// and type refuses <input type="file">, preventing prompt-injected
// pages from reading local files. Pass -allow-file to opt in to local
// files.
package mcpcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Version is the binary version reported in MCP initialize serverInfo.
// cmd/asagao stamps it before calling Run.
var Version = "dev"

// Run executes the mcp command and returns the process exit code:
// 0 on clean EOF or signal shutdown (and on -h), 1 on setup or I/O
// errors, 2 on usage errors.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	lg := clog.NewAuto(stderr)
	profile := fs.String("profile", "", "profile directory for cookies, cache and Web Storage (default: a temporary directory, deleted at shutdown)")
	timeout := fs.Duration("timeout", browser.DefaultTimeout, "longest time to wait for scripts to settle after a load")
	settle := fs.Duration("settle", browser.DefaultSettle, "the page counts as settled when no script job has run for this long")
	allowFile := fs.Bool("allow-file", false, "allow navigate to open local files (file:// and file paths) and type to choose upload files (default: http/https only)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: mcp [flags]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return 2
	}

	profileDir := *profile
	if profileDir == "" {
		tmp, err := os.MkdirTemp("", "asagao-mcp-profile-")
		if err != nil {
			lg.Errorf("mcp: %v\n", err)
			return 1
		}
		defer os.RemoveAll(tmp)
		profileDir = tmp
	} else if err := os.MkdirAll(profileDir, 0o700); err != nil {
		lg.Errorf("mcp: %v\n", err)
		return 1
	} else {
		// MkdirAll leaves an existing directory's mode untouched;
		// tighten a profile an older version created looser.
		if err := os.Chmod(profileDir, 0o700); err != nil {
			lg.Warnf("mcp: warning: cannot tighten permissions of profile directory %s: %v\n", profileDir, err)
		}
	}
	if _, ok := os.LookupEnv("ASAGAO_STORAGE_FILE"); !ok {
		os.Setenv("ASAGAO_STORAGE_FILE", filepath.Join(profileDir, "localstorage.json"))
		defer os.Unsetenv("ASAGAO_STORAGE_FILE")
	}

	loader := browser.NewLoaderAt(stderr, filepath.Join(profileDir, "cookies.json"), filepath.Join(profileDir, "cache"))
	tab := browser.NewTab(loader)
	tab.Timeout = *timeout
	tab.Settle = *settle
	tab.Warn = func(msg string) { lg.Warnf("warning: %s\n", msg) }
	d := driver.New(tab)
	defer d.Quit()

	if !scripting.New().Enabled() {
		lg.Warnf("mcp: note: this build has no JavaScript (pages render without running their scripts)\n")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := newServer(d, Version, *allowFile)
	if err := srv.serve(ctx, stdin, stdout); err != nil {
		lg.Errorf("mcp: %v\n", err)
		return 1
	}
	return 0
}
