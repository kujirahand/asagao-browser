package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/kujirahand/asagao-browser/internal/appconfig"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// PollInterval is how often the settle loop looks at the script job
// counter.
const PollInterval = 50 * time.Millisecond

// NewLoader builds the loader the viewer uses: a persistent cookie jar
// and an HTTP cache, each dropped (with a notice on stderr) if its
// storage is unavailable. The persistent stores live in the default
// locations (see netload.DefaultCookiePath / DefaultCacheDir).
func NewLoader(stderr io.Writer) *netload.Loader {
	return NewLoaderAt(stderr, "", "")
}

// mkdirPrivate creates dir with owner-only permissions and tightens
// a pre-existing directory whose mode is not exactly 0o700 (MkdirAll
// alone leaves an existing directory's mode untouched; cachestore.Open
// does the same tightening for its store). The filesystem root, the
// working directory and the user's home directory are never
// tightened, however the path is spelled: a store path pointed at a
// bare filename by an environment override must not chmod the
// directory it happens to sit in. A tightening failure is reported
// on stderr rather than silently ignored, but does not disable the
// store — the same best-effort stance as cachestore's tightening.
func mkdirPrivate(dir string, stderr io.Writer) {
	_ = os.MkdirAll(dir, 0o700)
	abs, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	if abs == filepath.Dir(abs) {
		return // the filesystem root
	}
	if home, err := os.UserHomeDir(); err == nil && abs == home {
		return
	}
	if cwd, err := os.Getwd(); err == nil && abs == cwd {
		return
	}
	if fi, err := os.Stat(abs); err == nil && fi.Mode().Perm() != 0o700 {
		if err := os.Chmod(abs, 0o700); err != nil {
			fmt.Fprintf(stderr, "cannot tighten permissions of %s: %v\n", abs, err)
		}
	}
}

// NewLoaderAt is NewLoader with explicit store locations: cookiePath
// is the cookie store file and cacheDir the HTTP cache directory. An
// empty path uses the default location. A non-empty path is created
// (with its parent directories) when missing, so an isolated profile
// directory can be handed in directly.
func NewLoaderAt(stderr io.Writer, cookiePath, cacheDir string) *netload.Loader {
	var c *http.Client
	p := cookiePath
	if p == "" {
		var err error
		p, err = netload.DefaultCookiePath()
		if err != nil {
			p = ""
		}
	}
	if p != "" {
		if dir := filepath.Dir(p); dir != "" {
			mkdirPrivate(dir, stderr)
		}
		var err error
		c, err = netload.NewPersistentClient(p)
		if err != nil {
			fmt.Fprintf(stderr, "cookie persistence disabled: %v\n", err)
			c = nil
		}
	}
	if c == nil {
		c = netload.NewClient()
	}
	dir := cacheDir
	if dir == "" {
		var err error
		dir, err = netload.DefaultCacheDir()
		if err != nil {
			dir = ""
		}
	}
	if dir != "" {
		mkdirPrivate(dir, stderr)
		if err := netload.WithCache(c, dir); err != nil {
			fmt.Fprintf(stderr, "http cache disabled: %v\n", err)
		}
	}
	giobackend.SetHTTPClient(c)
	// The configured User-Agent (Issue #393) applies to the loader's
	// requests and to script sessions alike. A broken configuration is
	// reported and the default User-Agent is used, the same best-effort
	// stance as the stores above.
	ua, err := appconfig.ResolveUserAgent()
	if err != nil {
		fmt.Fprintf(stderr, "user agent configuration: %v\n", err)
		ua = ""
	}
	// Set the global even when ua is "": a loader created after a
	// configuration change (or an invalid value) in the same process
	// must not inherit a previous loader's User-Agent.
	giobackend.SetUserAgent(ua)
	// [locale] language drives Accept-Language and navigator.language(s)
	// (Issue #458), with the same best-effort stance as the User-Agent.
	lang, err := appconfig.ResolveLocaleLanguage()
	if err != nil {
		fmt.Fprintf(stderr, "locale configuration: %v\n", err)
		lang = ""
	}
	langs := scripting.ResolveLanguages(lang)
	giobackend.SetLanguages(langs)
	// [browser] download_dir (Issue #586), best-effort like the above.
	dlDir, err := appconfig.ResolveDownloadDir()
	if err != nil {
		fmt.Fprintf(stderr, "download directory configuration: %v\n", err)
		dlDir = ""
	}
	// [browser] script blocking (Issue #627 item 6), best-effort
	// like the above. The zero value builds a nil blocker, so
	// nothing is blocked unless the user opted in.
	blocking, err := appconfig.ResolveScriptBlocking()
	if err != nil {
		fmt.Fprintf(stderr, "script blocking configuration: %v\n", err)
		blocking = appconfig.ScriptBlocking{}
	}
	return &netload.Loader{Client: c, UserAgent: ua, AcceptLanguage: scripting.AcceptLanguageHeader(langs), DownloadDir: dlDir, AllowDownloads: true, ScriptBlocker: netload.NewScriptBlocker(blocking.BlockTracking, blocking.Domains)}
}

// WaitSettle blocks until the page is done running scripts. jobsDone is
// the session's finished-job counter; the page is done when it has not
// changed for settle. If that has not happened after timeout, warn is
// called and WaitSettle returns anyway. The return value reports
// whether the wait ended by timeout (true) rather than by settling.
func WaitSettle(jobsDone func() int64, timeout, settle time.Duration, warn func(string)) bool {
	start := time.Now()
	last := jobsDone()
	lastChange := start
	for {
		time.Sleep(PollInterval)
		now := time.Now()
		if cur := jobsDone(); cur != last {
			last, lastChange = cur, now
		}
		if now.Sub(lastChange) >= settle {
			return false
		}
		if now.Sub(start) >= timeout {
			if warn != nil {
				warn(fmt.Sprintf("scripts were still running after %v; continuing with the page as it is", timeout))
			}
			return true
		}
	}
}

// WaitSettleSession is WaitSettle backed by a scripting.Session and bounded
// by ctx (Issue #706). Unlike WaitSettle, it also checks sess.Busy() so a
// single job running longer than settle is not mistaken for a quiet page.
// Quiet is judged by jobs that changed the document (Session.MutatingJobs):
// a periodic timer that changes nothing does not keep the page from settling.
// The page is never reported settled while a job is running.
// When timeout or ctx expires, it interrupts any currently running script
// job so subsequent Sync or Close calls do not block behind it.
func WaitSettleSession(ctx context.Context, sess *scripting.Session, timeout, settle time.Duration, warn func(string)) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if sess == nil {
		return false
	}
	warnTimeout := func(d time.Duration) {
		if warn != nil {
			warn(fmt.Sprintf("scripts were still running after %v; continuing with the page as it is", d))
		}
	}
	if ctx.Err() != nil || timeout <= 0 {
		sess.Interrupt()
		warnTimeout(max(timeout, 0))
		return true
	}
	start := time.Now()
	last := sess.MutatingJobs()
	lastChange := start
	tick := time.NewTicker(PollInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			sess.Interrupt()
			warnTimeout(time.Since(start).Round(time.Millisecond))
			return true
		case now := <-tick.C:
			// Read Busy before MutatingJobs: a job records its
			// mutation (finishJob) before it drops the counters Busy
			// reads (activeJobs, pendingNet), so observing "not busy"
			// first guarantees the MutatingJobs read below includes
			// every job that has finished. The other order could see
			// the old mutation count and the new idle state of the
			// same finished job and settle without a quiet window
			// after its mutation (Issue #835 review).
			busy := sess.Busy()
			cur := sess.MutatingJobs()
			if cur != last {
				last, lastChange = cur, now
			}
			if !busy && now.Sub(lastChange) >= settle {
				return false
			}
			if now.Sub(start) >= timeout {
				sess.Interrupt()
				warnTimeout(timeout)
				return true
			}
		}
	}
}
