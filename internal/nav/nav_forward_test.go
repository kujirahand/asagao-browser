package nav

import "testing"

func TestForwardAtUpdate(t *testing.T) {
	h := NewHistory()
	if _, _, ok := h.Forward(); ok {
		t.Fatal("Forward on empty history = ok, want not ok")
	}
	h.Commit(Entry{URL: "https://example.com/a", Doc: 1}, -1)
	h.Commit(Entry{URL: "https://example.com/a#s", Frag: "s", Doc: 1}, -1)
	h.Commit(Entry{URL: "https://example.com/b", Doc: 2}, -1)

	if _, _, ok := h.Forward(); ok {
		t.Fatal("Forward at the end = ok, want not ok")
	}
	e, idx, ok := h.Back()
	if !ok || idx != 1 || e.Frag != "s" || e.Doc != 1 {
		t.Fatalf("Back = %+v, %d, %v", e, idx, ok)
	}
	h.Commit(Entry{}, idx)
	e, idx, ok = h.Forward()
	if !ok || idx != 2 || e.URL != "https://example.com/b" || e.Doc != 2 {
		t.Fatalf("Forward = %+v, %d, %v", e, idx, ok)
	}
	if got, ok := h.At(0); !ok || got.URL != "https://example.com/a" {
		t.Fatalf("At(0) = %+v, %v", got, ok)
	}
	if _, ok := h.At(3); ok {
		t.Fatal("At(3) = ok, want not ok")
	}
	if _, ok := h.At(-1); ok {
		t.Fatal("At(-1) = ok, want not ok")
	}

	// Update updates only the addressed entry; out of range is a no-op.
	h.Update(2, Entry{URL: "https://example.com/redirected", Doc: 5})
	if got, _ := h.At(2); got.Doc != 5 || got.URL != "https://example.com/redirected" {
		t.Errorf("after Update, Doc = %d, want 5", got.Doc)
	}
	if got, _ := h.At(1); got.Doc != 1 {
		t.Errorf("Update touched another entry: Doc = %d, want 1", got.Doc)
	}
	h.Update(99, Entry{})
	h.Update(-1, Entry{})
}
