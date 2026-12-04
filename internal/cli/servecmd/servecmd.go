// Package servecmd implements "gao serve": a W3C WebDriver
// (subset) HTTP server that remote-controls a headless asagao tab
// through the same protocol-independent driver API that "gao run"
// binds to JavaScript (Issue #287, stage 2). Any WebDriver client
// (selenium-webdriver for Node.js, Python's selenium, ...) can
// drive it; the endpoints implemented are listed in docs/driver.md.
//
// The server is deliberately locked down, because it hands full
// control of a browser to whoever can reach it:
//
//   - It binds to 127.0.0.1 by default. Binding anything else
//     requires -allow-remote and prints a warning.
//   - Every request needs the access token printed to stderr at
//     startup (or given with -token), either as an
//     "Authorization: Bearer <token>" header or as a "/wd/<token>"
//     URL path prefix for clients that cannot set headers.
//   - Requests with an Origin header are refused, the Host header
//     must name the loopback interface (or the bind host) and the
//     listen port, and no CORS headers are ever emitted — the
//     DNS-rebinding and drive-by-browser-request defences.
//   - One session at a time.
//
// Profiles work as in "gao run": by default a throwaway profile
// (cookies, HTTP cache and Web Storage in a temporary directory,
// deleted at shutdown); -profile dir keeps them in dir instead.
package servecmd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Version is the binary version reported in session capabilities.
// cmd/asagao stamps it before calling Run.
var Version = "dev"

// defaultPort is the conventional WebDriver remote port (the
// ChromeDriver default), so existing client examples work with
// only the URL changed.
const defaultPort = 9515

// Run executes the serve command and returns the process exit
// code: 0 on a clean shutdown, 1 on a listen/serve failure, 2 on
// usage errors. It serves until interrupted (SIGINT / SIGTERM).
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1", "interface to bind (loopback unless -allow-remote is given)")
	port := fs.Int("port", defaultPort, "port to listen on")
	allowRemote := fs.Bool("allow-remote", false, "allow binding a non-loopback address (dangerous: anyone who reaches the port and learns the token controls the browser)")
	tokenFlag := fs.String("token", "", "access token (default: a random token, printed to stderr at startup)")
	profile := fs.String("profile", "", "profile directory for cookies, cache and Web Storage (default: a temporary directory, deleted at shutdown)")
	timeout := fs.Duration("timeout", browser.DefaultTimeout, "longest time to wait for scripts to settle after a load")
	settle := fs.Duration("settle", browser.DefaultSettle, "the page counts as settled when no script job has run for this long")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: serve [flags]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return 2
	}

	loopback := isLoopbackHost(*addr)
	if !loopback && !*allowRemote {
		fmt.Fprintf(stderr, "serve: refusing to bind %q: it is not a loopback address (pass -allow-remote to override)\n", *addr)
		return 2
	}
	if !loopback {
		fmt.Fprintf(stderr, "serve: WARNING: binding %q exposes the WebDriver server beyond this machine; the token is the only protection\n", *addr)
	}

	token := *tokenFlag
	if token == "" {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			fmt.Fprintf(stderr, "serve: cannot generate a token: %v\n", err)
			return 1
		}
		token = hex.EncodeToString(b[:])
	}

	profileDir := *profile
	if profileDir == "" {
		tmp, err := os.MkdirTemp("", "asagao-serve-profile-")
		if err != nil {
			fmt.Fprintf(stderr, "serve: %v\n", err)
			return 1
		}
		defer os.RemoveAll(tmp)
		profileDir = tmp
	} else if err := os.MkdirAll(profileDir, 0o700); err != nil {
		fmt.Fprintf(stderr, "serve: %v\n", err)
		return 1
	} else {
		// MkdirAll leaves an existing directory's mode untouched;
		// tighten a profile an older version created looser. The
		// directory is the explicit -profile choice, so chmod is
		// safe here.
		if err := os.Chmod(profileDir, 0o700); err != nil {
			fmt.Fprintf(stderr, "serve: warning: cannot tighten permissions of profile directory %s: %v\n", profileDir, err)
		}
	}
	if _, ok := os.LookupEnv("ASAGAO_STORAGE_FILE"); !ok {
		os.Setenv("ASAGAO_STORAGE_FILE", filepath.Join(profileDir, "localstorage.json"))
		defer os.Unsetenv("ASAGAO_STORAGE_FILE")
	}

	loader := browser.NewLoaderAt(stderr, filepath.Join(profileDir, "cookies.json"), filepath.Join(profileDir, "cache"))
	factory := func() *driver.Driver {
		tab := browser.NewTab(loader)
		tab.Timeout = *timeout
		tab.Settle = *settle
		tab.Warn = func(msg string) { fmt.Fprintf(stderr, "warning: %s\n", msg) }
		return driver.New(tab)
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(*addr, fmt.Sprint(*port)))
	if err != nil {
		fmt.Fprintf(stderr, "serve: listen: %v\n", err)
		return 1
	}
	actualPort := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	srv := newServer(token, *addr, actualPort, Version, factory)
	httpSrv := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}

	if !scripting.New().Enabled() {
		fmt.Fprintln(stderr, "serve: note: this build has no JavaScript (pages render without running their scripts)")
	}
	fmt.Fprintf(stderr, "serve: WebDriver server listening on http://%s\n", ln.Addr())
	fmt.Fprintf(stderr, "serve: access token: %s\n", token)
	fmt.Fprintf(stderr, "serve: connect with header \"Authorization: Bearer %s\" or the URL prefix /wd/%s\n", token, token)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { errCh <- httpSrv.Serve(ln) }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		srv.close()
		return 0
	case err := <-errCh:
		srv.close()
		if errors.Is(err, http.ErrServerClosed) {
			return 0
		}
		fmt.Fprintf(stderr, "serve: %v\n", err)
		return 1
	}
}

// close quits the active session's driver, if any.
func (s *server) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != nil {
		s.session.driver.Quit()
		s.session = nil
	}
}

// isLoopbackHost reports whether host names a loopback interface:
// a loopback IP, "localhost", or "::1".
func isLoopbackHost(host string) bool {
	h := strings.Trim(strings.ToLower(host), "[]")
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
