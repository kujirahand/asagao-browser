// Package webstorage holds the data behind the Web Storage API
// (localStorage and sessionStorage). A Store keeps one Area per
// origin. Local areas persist to a JSON file; session areas live in
// memory only, for the lifetime of the process (the tab session).
package webstorage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrQuota is returned by Area.Set when the area would grow past
// QuotaBytes.
var ErrQuota = errors.New("webstorage: quota exceeded")

// QuotaBytes caps the total size of one area, counting keys and
// values as UTF-8. Browsers allow roughly 5–10 MiB per origin.
const QuotaBytes = 5 << 20

// Area is one origin's storage: an insertion-ordered string map.
type Area struct {
	mu    sync.Mutex
	keys  []string
	vals  map[string]string
	size  int
	dirty func() // called after every mutation; may be nil
}

func newArea(dirty func()) *Area {
	return &Area{vals: map[string]string{}, dirty: dirty}
}

// Get returns the value stored under key.
func (a *Area) Get(key string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v, ok := a.vals[key]
	return v, ok
}

// Set stores value under key, keeping the key's original position if
// it already exists. It returns ErrQuota when the area is full.
func (a *Area) Set(key, value string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delta := len(key) + len(value)
	if old, ok := a.vals[key]; ok {
		delta -= len(key) + len(old)
	}
	if a.size+delta > QuotaBytes {
		return ErrQuota
	}
	if _, ok := a.vals[key]; !ok {
		a.keys = append(a.keys, key)
	}
	a.vals[key] = value
	a.size += delta
	if a.dirty != nil {
		a.dirty()
	}
	return nil
}

// Remove deletes key, if present.
func (a *Area) Remove(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	old, ok := a.vals[key]
	if !ok {
		return
	}
	delete(a.vals, key)
	a.size -= len(key) + len(old)
	for i, k := range a.keys {
		if k == key {
			a.keys = append(a.keys[:i], a.keys[i+1:]...)
			break
		}
	}
	if a.dirty != nil {
		a.dirty()
	}
}

// Clear removes every key.
func (a *Area) Clear() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.keys) == 0 {
		return
	}
	a.keys = nil
	a.vals = map[string]string{}
	a.size = 0
	if a.dirty != nil {
		a.dirty()
	}
}

// Len is the number of keys.
func (a *Area) Len() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.keys)
}

// Key returns the i-th key in insertion order.
func (a *Area) Key(i int) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i < 0 || i >= len(a.keys) {
		return "", false
	}
	return a.keys[i], true
}

// Keys returns all keys in insertion order.
func (a *Area) Keys() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.keys...)
}

// pairs is the on-disk form of one area: key/value pairs in
// insertion order.
type pairs [][2]string

func (a *Area) snapshot() pairs {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make(pairs, len(a.keys))
	for i, k := range a.keys {
		out[i] = [2]string{k, a.vals[k]}
	}
	return out
}

func (a *Area) load(p pairs) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, kv := range p {
		if _, ok := a.vals[kv[0]]; !ok {
			a.keys = append(a.keys, kv[0])
		}
		if old, ok := a.vals[kv[0]]; ok {
			a.size -= len(kv[0]) + len(old)
		}
		a.vals[kv[0]] = kv[1]
		a.size += len(kv[0]) + len(kv[1])
	}
}

// Store holds the local and session areas of every origin.
type Store struct {
	flushMu sync.Mutex // serializes Flush calls to avoid out-of-order writes
	mu      sync.Mutex
	path    string // local areas' file; "" means memory only
	local   map[string]*Area
	session map[string]*Area
	unsaved bool
	saveTmr *time.Timer
	saveErr error
	// parent is the store whose local areas this one shares; nil for a
	// root store. A scope made by SessionScope has its own session areas
	// (one browser tab, Issue #399) and delegates everything else.
	parent *Store
}

// SessionScope returns a store that shares s's local areas but has its
// own, initially empty session areas: the storage of one top-level
// browsing context (a browser tab).
func (s *Store) SessionScope() *Store {
	root := s
	if s.parent != nil {
		root = s.parent
	}
	return &Store{parent: root, session: map[string]*Area{}}
}

// Open loads the local areas from the JSON file at path (a missing
// file is an empty store). Session areas always start empty.
func Open(path string) (*Store, error) {
	s := &Store{path: path, local: map[string]*Area{}, session: map[string]*Area{}}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var disk map[string]pairs
	if err := json.Unmarshal(data, &disk); err != nil {
		return nil, fmt.Errorf("webstorage: %s: %w", path, err)
	}
	for origin, p := range disk {
		a := s.localArea(origin)
		a.load(p)
	}
	return s, nil
}

// Memory returns a store that persists nothing.
func Memory() *Store {
	s, _ := Open("")
	return s
}

// LocalPath is the profile's local storage file, or empty for an in-memory profile.
func (s *Store) LocalPath() string { return s.path }

func (s *Store) localArea(origin string) *Area {
	a, ok := s.local[origin]
	if !ok {
		a = newArea(s.markDirty)
		s.local[origin] = a
	}
	return a
}

// Local returns origin's persistent area.
func (s *Store) Local(origin string) *Area {
	if s.parent != nil {
		return s.parent.Local(origin)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.localArea(origin)
}

// Session returns origin's session area.
func (s *Store) Session(origin string) *Area {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.session[origin]
	if !ok {
		a = newArea(nil)
		s.session[origin] = a
	}
	return a
}

// markDirty schedules a debounced save of the local areas.
func (s *Store) markDirty() {
	if s.path == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsaved = true
	if s.saveTmr == nil {
		s.saveTmr = time.AfterFunc(200*time.Millisecond, func() { _ = s.Flush() })
	}
}

// Flush writes the local areas to disk now, if any changed. Safe to
// call repeatedly and from any goroutine.
func (s *Store) Flush() error {
	if s.parent != nil {
		return s.parent.Flush()
	}
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.mu.Lock()
	if s.saveTmr != nil {
		s.saveTmr.Stop()
		s.saveTmr = nil
	}
	if !s.unsaved || s.path == "" {
		err := s.saveErr
		s.mu.Unlock()
		return err
	}
	s.unsaved = false
	areas := make(map[string]*Area, len(s.local))
	for o, a := range s.local {
		areas[o] = a
	}
	path := s.path
	s.mu.Unlock()

	disk := make(map[string]pairs, len(areas))
	for o, a := range areas {
		if p := a.snapshot(); len(p) > 0 {
			disk[o] = p
		}
	}
	data, err := json.Marshal(disk)
	if err == nil {
		err = writeFileAtomic(path, data)
	}
	s.mu.Lock()
	if err != nil {
		s.unsaved = true // try again on the next Flush
		s.saveErr = err
	} else {
		s.saveErr = nil
	}
	s.mu.Unlock()
	return err
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".storage-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
