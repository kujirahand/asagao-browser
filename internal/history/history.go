// Package history keeps the pages the browser visited across sessions
// (Issue #999). It is the list the history page shows; each tab's
// back/forward entries are internal/nav's.
package history

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// saveDelay collects visits made in quick succession into one write.
const saveDelay = time.Second

// Entry is a visited page and its latest visit. URL is an http(s) URL or
// an absolute file path, without the fragment.
type Entry struct {
	URL       string    `json:"url"`
	Frag      string    `json:"frag,omitempty"`
	Title     string    `json:"title"`
	VisitedAt time.Time `json:"visitedAt"`
}

// Store is the visited pages, oldest visit first, one entry per page. The
// nil Store records nothing.
type Store struct {
	path string
	max  int // pages kept; the oldest visits are dropped

	mu      sync.Mutex
	entries []Entry
	timer   *time.Timer // pending save, nil when everything is saved
	onError func(error)

	saveMu sync.Mutex // one write at a time
}

// Open reads the history at path; a missing file is an empty history. An
// empty path keeps the history in memory only. At most max pages are kept.
// onError, which may be nil, receives failures of the delayed saves.
func Open(path string, max int, onError func(error)) (*Store, error) {
	s := &Store{path: path, max: max, onError: onError}
	if path == "" {
		return s, nil
	}
	entries, err := read(path)
	if err != nil {
		return nil, err
	}
	s.entries = merge(entries, nil, max)
	return s, nil
}

func read(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// Location returns loc as it is stored, and whether it is stored at all:
// web pages and local files are, the browser's own pages are not. A user
// name and password in a URL are left out.
func Location(loc string) (string, bool) {
	if filepath.IsAbs(loc) {
		return loc, true
	}
	if !strings.HasPrefix(loc, "http://") && !strings.HasPrefix(loc, "https://") {
		return "", false
	}
	u, err := url.Parse(loc)
	if err != nil {
		return "", false
	}
	if u.User != nil {
		u.User = nil
		return u.String(), true
	}
	return loc, true
}

// Add records a visit to loc at the time at.
func (s *Store) Add(loc, frag, title string, at time.Time) {
	loc, ok := Location(loc)
	if s == nil || !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = merge(s.entries, []Entry{{URL: loc, Frag: frag, Title: title, VisitedAt: at}}, s.max)
	if s.path != "" && s.timer == nil {
		s.timer = time.AfterFunc(saveDelay, func() {
			if err := s.Flush(); err != nil && s.onError != nil {
				s.onError(err)
			}
		})
	}
}

// List returns the visited pages, oldest visit first.
func (s *Store) List() []Entry {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.entries)
}

// Flush writes visits not saved yet. Visits another browser process saved
// in the meantime are kept.
func (s *Store) Flush() error {
	if s == nil {
		return nil
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.mu.Lock()
	if s.timer == nil {
		s.mu.Unlock()
		return nil
	}
	s.timer.Stop()
	s.timer = nil
	entries := s.entries
	s.mu.Unlock()

	saved, err := read(s.path)
	if err != nil {
		return err
	}
	return write(s.path, merge(saved, entries, s.max))
}

// merge combines two lists into one with a single entry, the latest, per
// page, in order of the visits and cut to the latest max. The arguments are
// not changed.
func merge(a, b []Entry, max int) []Entry {
	all := slices.Concat(a, b)
	slices.SortStableFunc(all, func(x, y Entry) int { return x.VisitedAt.Compare(y.VisitedAt) })
	type page struct{ url, frag string }
	seen := make(map[page]bool, len(all))
	out := make([]Entry, 0, len(all))
	for _, e := range slices.Backward(all) {
		if p := (page{e.URL, e.Frag}); e.URL != "" && !seen[p] && len(out) < max {
			seen[p] = true
			out = append(out, e)
		}
	}
	slices.Reverse(out)
	return out
}

// write replaces the file atomically, readable by the user only.
func write(path string, entries []Entry) error {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// CreateTemp makes the file with mode 0600.
	f, err := os.CreateTemp(dir, ".history-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}
