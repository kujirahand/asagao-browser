// Package cachestore is the on-disk store behind the HTTP cache. It saves
// and loads whole responses keyed by URL and evicts the least recently used
// entries when the store grows past its size limit. It makes no caching
// decisions; see internal/httpcache for the policy.
//
// Layout: <root>/v1/<xx>/<sha256 of URL>.entry, where xx is the first two hex
// digits of the hash. Each entry is one file:
//
//	magic | metadata length (uint32, big endian) | metadata JSON | body | body length (uint64, big endian)
//
// Writes go to a temporary file that is renamed into place, so readers see
// either the old entry or the new one, never a partial file. Nothing is
// fsynced: after a crash a torn entry fails validation and counts as a miss.
package cachestore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// DefaultMaxBytes is the size limit used when Open is given maxBytes <= 0.
const DefaultMaxBytes int64 = 256 << 20

const (
	magic      = "ASAGAOCACHE1\n"
	versionDir = "v1"
	entryExt   = ".entry"
	tmpPrefix  = ".tmp-"
	// evictTarget is the fraction of maxBytes the store is reduced to when
	// it goes over the limit.
	evictTarget = 0.9
	// maxMetaLen bounds the metadata length read from disk so a corrupt
	// header cannot trigger a huge allocation.
	maxMetaLen = 1 << 20
)

// Entry is one cached response.
type Entry struct {
	URL      string
	Status   int
	Header   http.Header
	StoredAt time.Time
	Body     []byte
}

type metadata struct {
	URL      string      `json:"url"`
	Status   int         `json:"status"`
	Header   http.Header `json:"header"`
	StoredAt time.Time   `json:"stored_at"`
}

// Store is a size-limited disk cache. It is safe for concurrent use.
type Store struct {
	root     string
	maxBytes int64
	// fileMu keeps reads and timestamp updates from blocking replacement on Windows.
	fileMu sync.Mutex

	// mu guards total, evicting, gen and inflight only. It is never held
	// during file I/O.
	mu       sync.Mutex
	total    int64 // approximate bytes on disk; resynced by every eviction scan
	evicting bool
	// gen counts completed Put/Delete adjustments; inflight counts Put and
	// Delete calls between their file operation and their total adjustment.
	// An eviction scan may only publish its total when both are unchanged
	// across the scan, so a concurrent mutation is never overwritten.
	gen      uint64
	inflight int
}

// Open returns a store rooted at dir, creating it (mode 0700) if needed.
// maxBytes <= 0 selects DefaultMaxBytes.
func Open(dir string, maxBytes int64) (*Store, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	root := filepath.Join(dir, versionDir)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	// MkdirAll leaves an existing directory's mode untouched; tighten a
	// pre-existing root (and the store dir above it) to owner-only.
	_ = os.Chmod(dir, 0o700)
	_ = os.Chmod(root, 0o700)
	s := &Store{root: root, maxBytes: maxBytes}
	files, _ := s.scan()
	for _, f := range files {
		s.total += f.size
	}
	if s.total > s.maxBytes {
		s.evict()
	}
	return s, nil
}

func (s *Store) path(url string) string {
	sum := sha256.Sum256([]byte(url))
	name := hex.EncodeToString(sum[:])
	return filepath.Join(s.root, name[:2], name+entryExt)
}

// Get returns the entry stored for url. A missing, corrupt or mismatched
// file is a miss; corrupt files are removed. A hit refreshes the file's
// modification time, which is the recency used for eviction.
func (s *Store) Get(url string) (*Entry, bool) {
	p := s.path(url)
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	e, err := decode(data)
	if err != nil {
		s.removeFile(p)
		return nil, false
	}
	if e.URL != url { // hash collision
		return nil, false
	}
	now := time.Now()
	_ = os.Chtimes(p, now, now)
	return e, true
}

// Put stores e under url, replacing any previous entry. Set-Cookie and
// hop-by-hop headers are dropped; e itself is not modified.
func (s *Store) Put(url string, e *Entry) error {
	s.mu.Lock()
	s.inflight++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inflight--
		s.mu.Unlock()
	}()
	meta := metadata{
		URL:      url,
		Status:   e.Status,
		Header:   stripHeaders(e.Header),
		StoredAt: e.StoredAt,
	}
	data, err := encode(meta, e.Body)
	if err != nil {
		return err
	}
	p := s.path(url)
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, tmpPrefix+"*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	s.fileMu.Lock()
	var oldSize int64
	if fi, err := os.Stat(p); err == nil {
		oldSize = fi.Size()
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		s.fileMu.Unlock()
		os.Remove(tmp.Name())
		return err
	}

	s.mu.Lock()
	s.total += int64(len(data)) - oldSize
	s.gen++
	over := s.total > s.maxBytes
	s.mu.Unlock()
	s.fileMu.Unlock()
	if over {
		s.evict()
	}
	return nil
}

// Delete removes the entry for url, if any.
func (s *Store) Delete(url string) {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	s.removeFile(s.path(url))
}

// removeFile removes p with fileMu held.
func (s *Store) removeFile(p string) {
	s.mu.Lock()
	s.inflight++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inflight--
		s.mu.Unlock()
	}()
	var size int64
	if fi, err := os.Stat(p); err == nil {
		size = fi.Size()
	}
	if err := os.Remove(p); err == nil {
		s.mu.Lock()
		s.total -= size
		s.gen++
		if s.total < 0 {
			s.total = 0
		}
		s.mu.Unlock()
	}
}

type fileInfo struct {
	path  string
	size  int64
	mtime time.Time
}

// scan lists every entry file in the store.
func (s *Store) scan() ([]fileInfo, int64) {
	var files []fileInfo
	var total int64
	_ = filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, entryExt) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, fileInfo{p, fi.Size(), fi.ModTime()})
		total += fi.Size()
		return nil
	})
	return files, total
}

// evict deletes least recently used entries until the store is at or below
// 90% of its limit. Only one eviction runs at a time; concurrent callers
// return immediately and rely on the running one.
func (s *Store) evict() {
	s.mu.Lock()
	if s.evicting {
		s.mu.Unlock()
		return
	}
	s.evicting = true
	gen, inflight := s.gen, s.inflight
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.evicting = false
		s.mu.Unlock()
	}()

	files, total := s.scan()
	if total > s.maxBytes {
		sort.Slice(files, func(i, j int) bool { return files[i].mtime.Before(files[j].mtime) })
		target := int64(float64(s.maxBytes) * evictTarget)
		for _, f := range files {
			if total <= target {
				break
			}
			s.fileMu.Lock()
			// The scan is a snapshot. A hit or replacement since then
			// may have made this entry recent.
			fi, err := os.Stat(f.path)
			if err == nil && fi.Size() == f.size && fi.ModTime().Equal(f.mtime) && os.Remove(f.path) == nil {
				total -= f.size
			}
			s.fileMu.Unlock()
		}
	}
	s.mu.Lock()
	if s.gen == gen && s.inflight == inflight {
		// No Put or Delete overlapped the scan, so its total is exact.
		// Otherwise the incrementally maintained total stands; the next
		// over-limit Put runs eviction again.
		s.total = total
	}
	s.mu.Unlock()
}

func encode(meta metadata, body []byte) ([]byte, error) {
	mj, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.Grow(len(magic) + 4 + len(mj) + len(body) + 8)
	buf.WriteString(magic)
	buf.Write(binary.BigEndian.AppendUint32(nil, uint32(len(mj))))
	buf.Write(mj)
	buf.Write(body)
	buf.Write(binary.BigEndian.AppendUint64(nil, uint64(len(body))))
	return buf.Bytes(), nil
}

var errCorrupt = errors.New("cachestore: corrupt entry")

func decode(data []byte) (*Entry, error) {
	if len(data) < len(magic)+4+8 || string(data[:len(magic)]) != magic {
		return nil, errCorrupt
	}
	rest := data[len(magic):]
	metaLen := uint64(binary.BigEndian.Uint32(rest))
	rest = rest[4:]
	if metaLen > maxMetaLen || metaLen+8 > uint64(len(rest)) {
		return nil, errCorrupt
	}
	bodyLen := binary.BigEndian.Uint64(rest[uint64(len(rest))-8:])
	if bodyLen != uint64(len(rest))-8-metaLen {
		return nil, errCorrupt
	}
	var meta metadata
	if err := json.Unmarshal(rest[:metaLen], &meta); err != nil {
		return nil, errCorrupt
	}
	return &Entry{
		URL:      meta.URL,
		Status:   meta.Status,
		Header:   meta.Header,
		StoredAt: meta.StoredAt,
		Body:     rest[metaLen : uint64(len(rest))-8],
	}, nil
}

var hopByHop = []string{
	"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
	"Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

// stripHeaders returns a copy of h without Set-Cookie, the hop-by-hop
// headers, and any header named by a Connection header.
func stripHeaders(h http.Header) http.Header {
	out := h.Clone()
	if out == nil {
		return http.Header{}
	}
	for _, v := range h.Values("Connection") {
		for _, name := range strings.Split(v, ",") {
			if name = strings.TrimSpace(name); name != "" {
				out.Del(name)
			}
		}
	}
	out.Del("Set-Cookie")
	out.Del("Set-Cookie2")
	for _, name := range hopByHop {
		out.Del(name)
	}
	return out
}

// StoredForm returns e as a later Get would return it: the same URL,
// status, body and timestamp, with Set-Cookie and hop-by-hop headers
// stripped. Put stores exactly this form; in-memory layers in front of
// the store use it so a replay from memory cannot leak headers the
// disk copy would not have kept.
func StoredForm(e *Entry) *Entry {
	return &Entry{
		URL:      e.URL,
		Status:   e.Status,
		Header:   stripHeaders(e.Header),
		StoredAt: e.StoredAt,
		Body:     e.Body,
	}
}
