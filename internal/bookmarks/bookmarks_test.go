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

func TestEdit(t *testing.T) {
	store, _ := Open("")
	_, _ = store.Add("One", "https://one.example")
	_, _ = store.Add("Two", "https://two.example")
	before := store.List()

	// URL and title change in place: position and AddedAt are kept.
	edited, err := store.Edit("https://one.example", "https://uno.example", "Uno")
	if err != nil || !edited {
		t.Fatalf("Edit() = %v, %v; want true, nil", edited, err)
	}
	got := store.List()
	if len(got) != 2 || got[0].URL != "https://uno.example" || got[0].Title != "Uno" {
		t.Fatalf("after Edit: %+v", got)
	}
	if !got[0].AddedAt.Equal(before[0].AddedAt) {
		t.Errorf("AddedAt changed: %v -> %v", before[0].AddedAt, got[0].AddedAt)
	}
	if got[1].URL != "https://two.example" {
		t.Errorf("second entry moved or changed: %+v", got[1])
	}

	// An empty title keeps the existing one (URL-only edit).
	if _, err := store.Edit("https://uno.example", "https://one.example", ""); err != nil {
		t.Fatal(err)
	}
	if got := store.List()[0]; got.URL != "https://one.example" || got.Title != "Uno" {
		t.Errorf("URL-only Edit: %+v", got)
	}

	// A URL another entry already uses is an error and changes nothing.
	if _, err := store.Edit("https://one.example", "https://two.example", "X"); err == nil {
		t.Error("Edit() to a duplicate URL returned nil error")
	}
	if got := store.List()[0]; got.URL != "https://one.example" || got.Title != "Uno" {
		t.Errorf("duplicate Edit changed the entry: %+v", got)
	}

	// Missing target: no change, no error.
	edited, err = store.Edit("https://missing.example", "https://new.example", "X")
	if err != nil || edited {
		t.Errorf("missing Edit() = %v, %v; want false, nil", edited, err)
	}
	// Empty new URL is an error.
	if _, err := store.Edit("https://one.example", "", "X"); err == nil {
		t.Error("Edit() with empty URL returned nil error")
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
