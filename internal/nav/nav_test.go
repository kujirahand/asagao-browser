package nav

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func filled(t *testing.T) *History {
	t.Helper()
	h := NewHistory()
	for _, u := range []string{"a", "b", "c"} {
		h.Commit(Entry{URL: u}, -1)
	}
	return h
}

func TestHistoryEmpty(t *testing.T) {
	h := NewHistory()
	if h.Index() != -1 || h.Len() != 0 {
		t.Fatalf("Index=%d Len=%d, want -1 and 0", h.Index(), h.Len())
	}
	if _, ok := h.Current(); ok {
		t.Error("Current ok on empty history")
	}
	if _, _, ok := h.Back(); ok {
		t.Error("Back ok on empty history")
	}
}

func TestHistory(t *testing.T) {
	tests := []struct {
		name      string
		run       func(t *testing.T, h *History)
		wantIndex int
		wantLen   int
		wantURL   string
	}{
		{"commit three", func(t *testing.T, h *History) {}, 2, 3, "c"},
		{"back does not move index", func(t *testing.T, h *History) { h.Back() }, 2, 3, "c"},
		{"back then adopt", func(t *testing.T, h *History) {
			e, idx, _ := h.Back()
			h.Commit(e, idx)
		}, 1, 3, "b"},
		{"back then new entry truncates", func(t *testing.T, h *History) {
			e, idx, _ := h.Back()
			h.Commit(e, idx) // at "b"
			h.Commit(Entry{URL: "d"}, -1)
		}, 2, 3, "d"},
		{"back to start", func(t *testing.T, h *History) {
			for i := 0; i < 2; i++ {
				e, idx, ok := h.Back()
				if !ok {
					t.Fatal("Back failed")
				}
				h.Commit(e, idx)
			}
		}, 0, 3, "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := filled(t)
			tt.run(t, h)
			if h.Index() != tt.wantIndex || h.Len() != tt.wantLen {
				t.Fatalf("Index=%d Len=%d, want %d and %d", h.Index(), h.Len(), tt.wantIndex, tt.wantLen)
			}
			if cur, ok := h.Current(); !ok || cur.URL != tt.wantURL {
				t.Errorf("Current=%v,%v, want %q", cur, ok, tt.wantURL)
			}
		})
	}
}

func TestHistoryBackReturnsPrevious(t *testing.T) {
	h := filled(t)
	e, idx, ok := h.Back()
	if !ok || e.URL != "b" || idx != 1 {
		t.Errorf("Back = %v,%d,%v, want b,1,true", e, idx, ok)
	}
}

func TestHistoryCommitReplace(t *testing.T) {
	h := filled(t)
	e, idx, _ := h.Back()
	h.Commit(e, idx) // at "b", with "c" ahead
	h.CommitReplace(Entry{URL: "x"})
	// A replacement navigation drops the forward entries ("c"),
	// as browsers do.
	if h.Index() != 1 || h.Len() != 2 {
		t.Fatalf("Index=%d Len=%d, want 1 and 2", h.Index(), h.Len())
	}
	if cur, _ := h.Current(); cur.URL != "x" {
		t.Errorf("Current=%q, want x", cur.URL)
	}
	if h.entries[0].URL != "a" || h.entries[1].URL != "x" {
		t.Errorf("entries=%v, want a,x", h.entries)
	}
}

func TestHistoryCommitReplaceEmpty(t *testing.T) {
	h := NewHistory()
	h.CommitReplace(Entry{URL: "a"})
	if h.Index() != 0 || h.Len() != 1 {
		t.Fatalf("Index=%d Len=%d, want 0 and 1", h.Index(), h.Len())
	}
	if cur, ok := h.Current(); !ok || cur.URL != "a" {
		t.Errorf("Current=%v,%v, want a", cur, ok)
	}
}

func TestHistoryBackAtStart(t *testing.T) {
	h := NewHistory()
	h.Commit(Entry{URL: "a"}, -1)
	if _, _, ok := h.Back(); ok {
		t.Error("Back ok at first entry")
	}
}

func TestHistoryEntriesCopy(t *testing.T) {
	h := NewHistory()
	h.Commit(Entry{URL: "https://a.example/", Title: "A"}, -1)
	h.Commit(Entry{URL: "https://b.example/", Title: "B"}, -1)
	got := h.Entries()
	if len(got) != 2 || got[0].Title != "A" || got[1].Title != "B" {
		t.Fatalf("Entries() = %+v", got)
	}
	got[0].Title = "mutated"
	if orig, _ := h.At(0); orig.Title != "A" {
		t.Fatalf("mutating Entries() slice affected history: %+v", orig)
	}
}

func TestResolveLinkWeb(t *testing.T) {
	base, _ := url.Parse("https://example.com/dir/page")
	tests := []struct {
		href     string
		wantLoc  string
		wantFrag string
		wantOK   bool
	}{
		{"other.html", "https://example.com/dir/other.html", "", true},
		{"https://other.org/x", "https://other.org/x", "", true},
		{"../x.html#s", "https://example.com/x.html", "s", true},
		{"mailto:a@example.com", "", "", false},
		{"javascript:alert(1)", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.href, func(t *testing.T) {
			loc, frag, ok := ResolveLink(base, "", tt.href)
			if loc != tt.wantLoc || frag != tt.wantFrag || ok != tt.wantOK {
				t.Errorf("got %q,%q,%v want %q,%q,%v", loc, frag, ok, tt.wantLoc, tt.wantFrag, tt.wantOK)
			}
		})
	}
}

func TestResolveLinkLocal(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "page2.html"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "page2.html")
	tests := []struct {
		href     string
		wantLoc  string
		wantFrag string
		wantOK   bool
	}{
		{"page2.html", want, "", true},
		{"missing.html", "", "", false},
		{"https://example.com/a", "https://example.com/a", "", true},
		{"mailto:a@example.com", "", "", false},
		{"page2.html#frag", want, "frag", true},
	}
	for _, tt := range tests {
		t.Run(tt.href, func(t *testing.T) {
			loc, frag, ok := ResolveLink(nil, dir, tt.href)
			if loc != tt.wantLoc || frag != tt.wantFrag || ok != tt.wantOK {
				t.Errorf("got %q,%q,%v want %q,%q,%v", loc, frag, ok, tt.wantLoc, tt.wantFrag, tt.wantOK)
			}
		})
	}
}
