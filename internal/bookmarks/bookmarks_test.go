package bookmarks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAddThenList(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}

	added, err := store.Add("", "https://example.com")
	if err != nil || !added {
		t.Fatalf("Add() = %v, %v; want true, nil", added, err)
	}
	added, err = store.Add("Go", "https://go.dev")
	if err != nil || !added {
		t.Fatalf("Add() = %v, %v; want true, nil", added, err)
	}

	entries := store.List()
	if len(entries) != 2 {
		t.Fatalf("List() returned %d entries; want 2", len(entries))
	}
	if entries[0].Title != "https://example.com" || entries[0].URL != "https://example.com" || entries[0].AddedAt.IsZero() {
		t.Errorf("first entry = %#v", entries[0])
	}
	if entries[1].Title != "Go" || entries[1].URL != "https://go.dev" || entries[1].AddedAt.IsZero() {
		t.Errorf("second entry = %#v", entries[1])
	}
}

func TestAddDuplicate(t *testing.T) {
	store, _ := Open("")
	if _, err := store.Add("First", "https://example.com"); err != nil {
		t.Fatal(err)
	}

	added, err := store.Add("Second", "https://example.com")
	if err != nil || added {
		t.Fatalf("duplicate Add() = %v, %v; want false, nil", added, err)
	}

	entries := store.List()
	if len(entries) != 1 || entries[0].Title != "First" {
		t.Fatalf("List() = %#v; want one original entry", entries)
	}
}

func TestAddEmptyURL(t *testing.T) {
	store, _ := Open("")
	if _, err := store.Add("Title", ""); err == nil {
		t.Error("Add() with empty URL returned nil error")
	}
}

func TestRemove(t *testing.T) {
	store, _ := Open("")
	_, _ = store.Add("One", "https://one.example")
	_, _ = store.Add("Two", "https://two.example")

	removed, err := store.Remove("https://one.example")
	if err != nil || !removed {
		t.Fatalf("Remove() = %v, %v; want true, nil", removed, err)
	}
	entries := store.List()
	if len(entries) != 1 || entries[0].URL != "https://two.example" {
		t.Fatalf("List() = %#v", entries)
	}

	removed, err = store.Remove("https://missing.example")
	if err != nil || removed {
		t.Fatalf("missing Remove() = %v, %v; want false, nil", removed, err)
	}
}

func TestUpdate(t *testing.T) {
	store, _ := Open("")
	_, _ = store.Add("Old", "https://example.com")

	updated, err := store.Update("https://example.com", "New")
	if err != nil || !updated {
		t.Fatalf("Update() = %v, %v; want true, nil", updated, err)
	}
	if got := store.List()[0].Title; got != "New" {
		t.Fatalf("updated title = %q; want %q", got, "New")
	}

	updated, err = store.Update("https://missing.example", "Missing")
	if err != nil || updated {
		t.Fatalf("missing Update() = %v, %v; want false, nil", updated, err)
	}
	if _, err := store.Update("https://example.com", ""); err == nil {
		t.Error("Update() with empty title returned nil error")
	}
}

func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookmarks.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("Example", "https://example.com"); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	entries := reopened.List()
	if len(entries) != 1 {
		t.Fatalf("List() returned %d entries; want 1", len(entries))
	}
	if entries[0].Title != "Example" || entries[0].URL != "https://example.com" || entries[0].AddedAt.IsZero() {
		t.Errorf("entry = %#v", entries[0])
	}
}

func TestMemoryOnlyStore(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("Example", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	if got := len(store.List()); got != 1 {
		t.Fatalf("List() returned %d entries; want 1", got)
	}
}

func TestOpenCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookmarks.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Error("Open() corrupt file returned nil error")
	}
}

func TestContains(t *testing.T) {
	store, _ := Open("")
	_, _ = store.Add("Example", "https://example.com")

	if !store.Contains("https://example.com") {
		t.Error("Contains() = false; want true")
	}
	if store.Contains("https://missing.example") {
		t.Error("Contains() = true; want false")
	}
}
