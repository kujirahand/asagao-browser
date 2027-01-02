package netload

import (
	"bytes"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

// Progressive rendering (Issue #989): while Load waits for the page's
// subresources it hands Request.OnPartial snapshots of the page that
// can already be drawn.

const (
	// partialGrace is how long the first snapshot waits after the
	// stylesheets arrived. A page whose other resources land within it
	// (a cached page) is reported once, complete, instead of twice.
	partialGrace = 100 * time.Millisecond
	// partialCSSWait bounds the wait for the stylesheets: past it the
	// page is shown with the ones that arrived, so a stuck stylesheet
	// does not keep the whole page blank.
	partialCSSWait = 3 * time.Second
	// partialInterval is the minimum time between snapshots.
	partialInterval = time.Second
)

// Partial is a snapshot of a page whose subresources are still being
// downloaded. Its files live in the directory of the load, which
// Document.Cleanup (or the failure of the load) removes.
type Partial struct {
	// Path is the local HTML file to render. Scripts must not be run
	// from it: their sources may not have been downloaded.
	Path string
	// Base, DocBase, Source and StatusCode are those of the Document
	// that Load will return.
	Base       *url.URL
	DocBase    *url.URL
	Source     string
	StatusCode int
}

// progress collects what the download pools of the main document have
// finished, for the snapshots. It is separate from localizer.names,
// which is not safe to read while the load is running. A nil progress
// (no OnPartial, or a frame document) records nothing.
type progress struct {
	mu      sync.Mutex
	names   map[string]string
	css     map[int]fetchedCSS // by index in localizer.cssLinks
	version int                // bumped on every arrival
	cssOnce sync.Once
	cssDone chan struct{}
}

func newProgress() *progress {
	return &progress{names: map[string]string{}, css: map[int]fetchedCSS{}, cssDone: make(chan struct{})}
}

func (p *progress) addResource(abs, name string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.names[abs] = name
	p.version++
}

func (p *progress) addCSS(i int, css fetchedCSS) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.css[i] = css
	p.version++
}

// stylesheetsDone records that no stylesheet is in flight any more.
func (p *progress) stylesheetsDone() {
	if p != nil {
		p.cssOnce.Do(func() { close(p.cssDone) })
	}
}

func (p *progress) snapshot() (names map[string]string, css map[int]fetchedCSS, version int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.names), maps.Clone(p.css), p.version
}

// loadDir is the directory of one load. The lock keeps a snapshot from
// being written while the directory is being removed.
type loadDir struct {
	mu      sync.Mutex
	path    string
	removed bool
}

func (d *loadDir) remove() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.removed = true
	os.RemoveAll(d.path)
}

func (d *loadDir) write(name string, data []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.removed {
		return os.ErrNotExist
	}
	return os.WriteFile(filepath.Join(d.path, name), data, 0o600)
}

// partialReporter calls Request.OnPartial with snapshots of one load.
type partialReporter struct {
	report Partial // everything but Path
	emit   func(Partial)
	body   []byte // decoded HTML; parsed anew for every snapshot
	dir    *loadDir
	prog   *progress
	// newLocalizer returns a localizer for a fresh tree, set up like
	// the one of the load.
	newLocalizer func() *localizer
	// scripts says whether the page has scripts. Without them nothing
	// slow follows the downloads, so a load that is already over needs
	// no snapshot.
	scripts bool
}

// run reports snapshots until stop is closed (the load is over), then
// once more if something arrived since the last one: the scripts still
// have to run before the finished page can be shown. Calls to emit
// never overlap.
func (r *partialReporter) run(stop <-chan struct{}) {
	wait := func(d time.Duration, ready <-chan struct{}) (stopped bool) {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-stop:
			return true
		case <-ready:
		case <-t.C:
		}
		return false
	}
	last := -1
	stopped := wait(partialCSSWait, r.prog.cssDone) || wait(partialGrace, nil)
	for {
		if stopped && !r.scripts {
			return
		}
		start := time.Now()
		names, css, version := r.prog.snapshot()
		if version != last {
			last = version
			p := r.report
			path, err := r.write(names, css, version)
			if err != nil {
				return
			}
			p.Path = path
			r.emit(p)
		}
		if stopped {
			return
		}
		// A page that is slow to lay out gets fewer snapshots, so they
		// do not take the CPU from the load itself.
		stopped = wait(max(partialInterval, 3*time.Since(start)), nil)
	}
}

// write localizes a fresh tree with what has arrived and stores it.
func (r *partialReporter) write(names map[string]string, css map[int]fetchedCSS, version int) (string, error) {
	root, err := html.Parse(bytes.NewReader(r.body))
	if err != nil {
		return "", err
	}
	l := r.newLocalizer()
	l.names = names
	l.collect(root)
	for i, n := range l.cssLinks {
		if c, ok := css[i]; ok {
			l.cssText[n] = c
		}
	}
	l.rewrite(root)
	for _, n := range l.imgNodes {
		l.reserveImage(n)
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, root); err != nil {
		return "", err
	}
	if len(l.lazyNodes) > 0 {
		if err := r.dir.write(lazyPlaceholderName, lazyPlaceholderPNG); err != nil {
			return "", err
		}
	}
	name := fmt.Sprintf("partial-%d.html", version)
	if err := r.dir.write(name, buf.Bytes()); err != nil {
		return "", err
	}
	return filepath.Join(r.dir.path, name), nil
}

// reserveImage prepares an <img> whose file has not arrived. With
// width and height attributes it becomes a transparent image of that
// size, so the text around it does not move later. Without them it
// takes no space, as in other browsers.
func (l *localizer) reserveImage(n *html.Node) {
	src, _ := attr(n, "src")
	abs, ok := l.resolve(src)
	if !ok {
		return // localized, or a data: URI
	}
	for _, name := range l.names {
		if name != "" && name == src {
			return
		}
	}
	size := func(key string) int {
		v, _ := attr(n, key)
		px, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), "px"))
		if err != nil || px <= 0 || px > 10000 {
			return 0
		}
		return px
	}
	if w, h := size("width"), size("height"); w > 0 && h > 0 {
		abs = fmt.Sprintf("data:image/svg+xml,%%3Csvg xmlns='http://www.w3.org/2000/svg' width='%d' height='%d'/%%3E", w, h)
	}
	setAttr(n, "src", abs)
}
