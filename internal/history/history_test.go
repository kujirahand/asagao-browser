package history

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

var t0 = time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)

func at(n int) time.Time { return t0.Add(time.Duration(n) * time.Minute) }

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path, 1000, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func titles(s *Store) []string {
	var out []string
	for _, e := range s.List() {
		out = append(out, e.Title)
	}
	return out
}

func TestPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conf", "history.json")
	local := filepath.Join(t.TempDir(), "a.html")
	s := open(t, path)
	s.Add("https://example.com/a", "", "A", at(0))
	s.Add(local, "sec", "Local", at(1))
	s.Add("https://example.com/a", "", "A2", at(2)) // a second visit moves the page
	for _, loc := range []string{"asagao:start", "about:blank", "view-source:https://example.com/", ""} {
		s.Add(loc, "", "internal", at(3))
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	got := open(t, path).List()
	want := []Entry{{local, "sec", "Local", at(1)}, {"https://example.com/a", "", "A2", at(2)}}
	if !slices.Equal(got, want) {
		t.Fatalf("reopened history = %+v, want %+v", got, want)
	}
	if fi, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".history-*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestFlushKeepsOtherProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	a, b := open(t, path), open(t, path)
	a.Add("https://a.example/", "", "a", at(0))
	b.Add("https://b.example/", "", "b", at(1))
	for _, s := range []*Store{b, a} {
		if err := s.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	if got := titles(open(t, path)); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("history = %v, want a, b", got)
	}
}

func TestLimitDropsOldest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	s := open(t, path)
	for i := range 5 {
		s.Add(fmt.Sprintf("https://example.com/%d", i), "", fmt.Sprint(i), at(i))
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	// A lower limit applies to what was already saved, too.
	small, err := Open(path, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	small.Add("https://example.com/5", "", "5", at(5))
	if err := small.Flush(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Store{small, open(t, path)} {
		if got := titles(s); !slices.Equal(got, []string{"3", "4", "5"}) {
			t.Errorf("history = %v, want 3, 4, 5", got)
		}
	}
}

func TestBrokenFileIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	s := open(t, path)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, 1000, nil); err == nil {
		t.Error("Open accepted a broken file")
	}
	s.Add("https://example.com/", "", "x", at(0))
	if err := s.Flush(); err == nil {
		t.Error("Flush over a broken file did not fail")
	}
	if data, _ := os.ReadFile(path); string(data) != "{broken" {
		t.Errorf("file was overwritten: %q", data)
	}
}

func TestLocationDropsCredentials(t *testing.T) {
	if got, ok := Location("https://user:pw@example.com/a?q=1"); !ok || got != "https://example.com/a?q=1" {
		t.Errorf("Location = %q, %v", got, ok)
	}
}

func TestNilStore(t *testing.T) {
	var s *Store
	s.Add("https://example.com/", "", "x", at(0))
	if s.List() != nil || s.Flush() != nil {
		t.Error("nil store is not inert")
	}
}
