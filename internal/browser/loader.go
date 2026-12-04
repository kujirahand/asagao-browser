package browser

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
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
			_ = os.MkdirAll(dir, 0o700)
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
		_ = os.MkdirAll(dir, 0o700)
		if err := netload.WithCache(c, dir); err != nil {
			fmt.Fprintf(stderr, "http cache disabled: %v\n", err)
		}
	}
	giobackend.SetHTTPClient(c)
	return &netload.Loader{Client: c}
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
