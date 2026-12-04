// Package nav holds the browser's navigation model: the history and link
// resolution. It carries no build tags so it can be tested with plain go test.
package nav

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Entry is one history item. URL is a URL string or an absolute file path.
// An empty Method means GET. Body is the POST body (reserved for forms;
// currently only stored).
type Entry struct {
	URL    string
	Title  string
	Method string
	Body   []byte
	Doc    int
	Frag   string
	// Referrer is the URL of the document that navigated to this
	// entry, restored as document.referrer when the entry is
	// traversed back to (Issue #372).
	Referrer string
}

// History is a history model that is only settled when a load succeeds.
type History struct {
	entries []Entry
	index   int
}

// NewHistory returns an empty history whose Index is -1.
func NewHistory() *History {
	return &History{index: -1}
}

// Len returns the number of entries.
func (h *History) Len() int { return len(h.entries) }

// Index returns the current position, or -1 when empty.
func (h *History) Index() int { return h.index }

// Current returns the entry at the current position.
func (h *History) Current() (Entry, bool) {
	if h.index < 0 || h.index >= len(h.entries) {
		return Entry{}, false
	}
	return h.entries[h.index], true
}

// Back returns the previous entry and its index without moving the current
// position; the move is settled by Commit once the load succeeds.
// ok is false when there is nothing to go back to.
func (h *History) Back() (Entry, int, bool) {
	if h.index <= 0 {
		return Entry{}, 0, false
	}
	return h.entries[h.index-1], h.index - 1, true
}

// Forward returns the next entry and its index without moving the current
// position; the move is settled by Commit once the load succeeds.
// ok is false when there is nothing to go forward to.
func (h *History) Forward() (Entry, int, bool) {
	if h.index < 0 || h.index+1 >= len(h.entries) {
		return Entry{}, 0, false
	}
	return h.entries[h.index+1], h.index + 1, true
}

// Entries returns a copy of all history entries in navigation order.
func (h *History) Entries() []Entry {
	out := make([]Entry, len(h.entries))
	copy(out, h.entries)
	return out
}

// At returns the entry at i.
func (h *History) At(i int) (Entry, bool) {
	if i < 0 || i >= len(h.entries) {
		return Entry{}, false
	}
	return h.entries[i], true
}

// Commit records a successful load. With adopt >= 0 it only moves the index
// to adopt. With adopt < 0 it drops the entries after the current position,
// appends e and moves to the end.
func (h *History) Commit(e Entry, adopt int) {
	if adopt >= 0 {
		h.index = adopt
		return
	}
	h.entries = append(h.entries[:h.index+1], e)
	h.index = len(h.entries) - 1
}

// CommitReplace records a successful load that replaces the current
// entry (location.replace or a reload): the entry at the current
// position is swapped for e, the index does not move, and entries
// after it are dropped, as browsers do for replacement navigations.
// On an empty history it behaves like Commit with adopt < 0.
func (h *History) CommitReplace(e Entry) {
	if h.index < 0 || h.index >= len(h.entries) {
		h.Commit(e, -1)
		return
	}
	h.entries = append(h.entries[:h.index], e)
}

// Retag sets the document sequence number of the entry at i.
// It does nothing when i is out of range.
func (h *History) Retag(i, doc int) {
	if i >= 0 && i < len(h.entries) {
		h.entries[i].Doc = doc
	}
}

// ResolveLink turns a clicked href into a location to navigate to.
// When base is non-nil (a web page) href resolves against it and only
// http/https results are accepted. When base is nil (a local page) http(s)
// URLs are used as-is, other schemes are rejected, and relative paths are
// resolved against fileDir and must name an existing file. A #fragment is
// returned separately in frag.
func ResolveLink(base *url.URL, fileDir string, href string) (loc, frag string, ok bool) {
	if base != nil {
		u, err := base.Parse(href)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return "", "", false
		}
		frag = u.Fragment
		u.Fragment = ""
		return u.String(), frag, true
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href, "", true
	}
	if u, err := url.Parse(href); err == nil && u.Scheme != "" {
		return "", "", false // mailto: など、ファイルでも Web でもないリンクは対象外
	}
	pathPart := href
	if i := strings.Index(href, "#"); i >= 0 {
		pathPart, frag = href[:i], href[i+1:]
	}
	p := filepath.Join(fileDir, pathPart)
	if _, err := os.Stat(p); err != nil {
		return "", "", false
	}
	return p, frag, true
}
