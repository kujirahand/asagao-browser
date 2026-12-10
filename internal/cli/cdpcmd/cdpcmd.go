// Package cdpcmd implements "gao cdp": a Chrome DevTools Protocol (CDP)
// server for one headless asagao tab, built on the same
// protocol-independent driver API as "gao serve" and "gao run"
// (Issue #448). It is a minimum set meant to show that CDP clients
// can drive asagao (Puppeteer connects over flatten sessions; there is
// still only one page, so every sessionId drives the same tab). The
// supported methods and the gaps are listed in docs/cdp.md.
//
// Like "gao serve", the server hands full control of a browser to
// whoever can reach it, so it is locked down the same way:
//
//   - It binds to 127.0.0.1 by default. Binding anything else
//     requires -allow-remote and prints a warning.
//   - Every request needs the access token printed to stderr at
//     startup (or given with -token): an "Authorization: Bearer
//     <token>" header, a "/cdp/<token>" URL path prefix, or — for
//     WebSocket connections only, whose clients often cannot set
//     headers — a "?token=<token>" query. The webSocketDebuggerUrl
//     values carry the query form.
//   - Requests with an Origin header are refused, the Host header
//     must name the loopback interface (or the bind host) and the
//     listen port, and no CORS headers are ever emitted.
//   - One tab, shared by every connection.
//
// Profiles work as in "gao serve".
package cdpcmd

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
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Version is the binary version reported in /json/version and
// Browser.getVersion. cmd/asagao stamps it before calling Run.
var Version = "dev"

// defaultPort is Chrome's conventional --remote-debugging-port, so
// existing client examples work with only the URL changed.
const defaultPort = 9222

// Run executes the cdp command and returns the process exit code: 0
// on a clean shutdown, 1 on a listen/serve failure, 2 on usage
// errors. It serves until interrupted (SIGINT / SIGTERM).
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cdp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	lg := clog.NewAuto(stderr)
	addr := fs.String("addr", "127.0.0.1", "interface to bind (loopback unless -allow-remote is given)")
	port := fs.Int("port", defaultPort, "port to listen on")
	allowRemote := fs.Bool("allow-remote", false, "allow binding a non-loopback address (dangerous: anyone who reaches the port and learns the token controls the browser)")
	tokenFlag := fs.String("token", "", "access token (default: a random token, printed to stderr at startup)")
	profile := fs.String("profile", "", "profile directory for cookies, cache and Web Storage (default: a temporary directory, deleted at shutdown)")
	timeout := fs.Duration("timeout", browser.DefaultTimeout, "longest time to wait for scripts to settle after a load")
	settle := fs.Duration("settle", browser.DefaultSettle, "the page counts as settled when no script job has run for this long")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: cdp [flags]")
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
		lg.Errorf("cdp: refusing to bind %q: it is not a loopback address (pass -allow-remote to override)\n", *addr)
		return 2
	}
	if !loopback {
		lg.Warnf("cdp: WARNING: binding %q exposes the DevTools server beyond this machine; the token is the only protection\n", *addr)
	}

	token := *tokenFlag
	if token == "" {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			lg.Errorf("cdp: cannot generate a token: %v\n", err)
			return 1
		}
		token = hex.EncodeToString(b[:])
	}

	profileDir := *profile
	if profileDir == "" {
		tmp, err := os.MkdirTemp("", "asagao-cdp-profile-")
		if err != nil {
			lg.Errorf("cdp: %v\n", err)
			return 1
		}
		defer os.RemoveAll(tmp)
		profileDir = tmp
	} else if err := os.MkdirAll(profileDir, 0o700); err != nil {
		lg.Errorf("cdp: %v\n", err)
		return 1
	} else {
		// MkdirAll leaves an existing directory's mode untouched;
		// tighten a profile an older version created looser.
		if err := os.Chmod(profileDir, 0o700); err != nil {
			lg.Warnf("cdp: warning: cannot tighten permissions of profile directory %s: %v\n", profileDir, err)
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
		tab.Warn = func(msg string) { lg.Warnf("warning: %s\n", msg) }
		return driver.New(tab)
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(*addr, fmt.Sprint(*port)))
	if err != nil {
		lg.Errorf("cdp: listen: %v\n", err)
		return 1
	}
	actualPort := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	srv := newServer(token, *addr, actualPort, Version, factory)
	httpSrv := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}

	if !scripting.New().Enabled() {
		lg.Warnf("cdp: note: this build has no JavaScript (pages render without running their scripts)\n")
	}
	fmt.Fprintf(stderr, "cdp: DevTools server listening on http://%s\n", ln.Addr())
	fmt.Fprintf(stderr, "cdp: access token: %s\n", token)
	fmt.Fprintf(stderr, "cdp: browser endpoint: %s\n", srv.wsURL(ln.Addr().String(), "browser", srv.browserID))
	fmt.Fprintf(stderr, "cdp: or use the base URL http://%s/cdp/%s (HTTP requests need the token as header or path prefix)\n", ln.Addr(), token)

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
		lg.Errorf("cdp: %v\n", err)
		return 1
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
