package webstorage

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestAreaOrderAndOps(t *testing.T) {
	a := Memory().Local("https://example.com")
	a.Set("b", "1")
	a.Set("a", "2")
	a.Set("b", "3") // re-setting keeps the position
	if got := strings.Join(a.Keys(), ","); got != "b,a" {
		t.Errorf("keys = %s, want b,a", got)
	}
	if v, ok := a.Get("b"); !ok || v != "3" {
		t.Errorf("Get(b) = %q, %v", v, ok)
	}
	if a.Len() != 2 {
		t.Errorf("Len = %d", a.Len())
	}
	if k, ok := a.Key(1); !ok || k != "a" {
		t.Errorf("Key(1) = %q, %v", k, ok)
	}
	if _, ok := a.Key(2); ok {
		t.Error("Key(2) should be absent")
	}
	a.Remove("b")
	if got := strings.Join(a.Keys(), ","); got != "a" {
		t.Errorf("after Remove keys = %s", got)
	}
	a.Clear()
	if a.Len() != 0 {
		t.Errorf("after Clear Len = %d", a.Len())
	}
}

func TestAreaQuota(t *testing.T) {
	a := Memory().Session("https://example.com")
	big := strings.Repeat("x", QuotaBytes)
	if err := a.Set("k", big); err != ErrQuota {
		t.Errorf("oversize Set err = %v, want ErrQuota", err)
	}
	if err := a.Set("k", "small"); err != nil {
		t.Fatal(err)
	}
	// Replacing a value frees its space first.
	if err := a.Set("k", strings.Repeat("y", QuotaBytes-1)); err != nil {
		t.Errorf("replace with near-quota value: %v", err)
	}
}

func TestLocalPersistsAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.json")
	s1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s1.Local("https://example.com").Set("name", "asagao")
	s1.Local("https://example.com").Set("n", "2")
	s1.Local("https://other.example").Set("x", "y")
	s1.Session("https://example.com").Set("temp", "1")
	if err := s1.Flush(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a := s2.Local("https://example.com")
	if got := strings.Join(a.Keys(), ","); got != "name,n" {
		t.Errorf("reloaded keys = %s, want insertion order name,n", got)
	}
	if v, _ := a.Get("name"); v != "asagao" {
		t.Errorf("reloaded name = %q", v)
	}
	if _, ok := s2.Session("https://example.com").Get("temp"); ok {
		t.Error("session area must not persist")
	}
}

func TestOriginsAreSeparate(t *testing.T) {
	s := Memory()
	s.Local("https://a.example").Set("k", "A")
	s.Local("https://b.example").Set("k", "B")
	if v, _ := s.Local("https://a.example").Get("k"); v != "A" {
		t.Errorf("origin A k = %q", v)
	}
	if s.Local("https://a.example") == s.Local("https://b.example") {
		t.Error("origins share an area")
	}
	if s.Local("https://a.example") != s.Local("https://a.example") {
		t.Error("same origin, different area")
	}
}

func TestConcurrentSetAndFlush(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a := s.Local("https://example.com")
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				_ = a.Set(fmt.Sprintf("k%d", id), fmt.Sprintf("%d", i))
				_ = s.Flush()
			}
		}(g)
	}
	wg.Wait()
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for g := 0; g < 4; g++ {
		if v, ok := s2.Local("https://example.com").Get(fmt.Sprintf("k%d", g)); !ok || v != "19" {
			t.Errorf("k%d = %q, %v; want 19, true", g, v, ok)
		}
	}
}

// A session scope (one browser tab, Issue #399) shares the local areas
// but has session areas of its own.
func TestSessionScope(t *testing.T) {
	root := Memory()
	a, b := root.SessionScope(), root.SessionScope()
	if err := a.Session("http://x").Set("k", "a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Session("http://x").Get("k"); ok {
		t.Fatal("session area shared between scopes")
	}
	if v, ok := a.Session("http://x").Get("k"); !ok || v != "a" {
		t.Fatalf("scope lost its own session value: %q %v", v, ok)
	}
	if err := a.Local("http://x").Set("k", "l"); err != nil {
		t.Fatal(err)
	}
	if v, ok := b.Local("http://x").Get("k"); !ok || v != "l" {
		t.Fatalf("local area not shared: %q %v", v, ok)
	}
	if v, ok := root.Local("http://x").Get("k"); !ok || v != "l" {
		t.Fatalf("local area not shared with root: %q %v", v, ok)
	}
	if a.SessionScope().parent != root {
		t.Fatal("nested scope does not share the root's local areas")
	}
}
