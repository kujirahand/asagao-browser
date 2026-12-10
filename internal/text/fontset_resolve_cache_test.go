package text

import (
	"fmt"
	"sync"
	"testing"
)

func resolveTestFontSet(t *testing.T) *FontSet {
	t.Helper()
	fs, err := LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no usable base font: %v", err)
	}
	return fs
}

// Cached resolutions must return exactly the face the uncached
// resolution returns, for installed, uninstalled (substitute pass),
// generic and empty family lists alike.
func TestFaceForResolveCacheConsistent(t *testing.T) {
	fs := resolveTestFontSet(t)
	lists := [][]string{
		nil,
		{"Verdana", "Geneva", "sans-serif"},
		{"Arial", "Helvetica", "sans-serif"},
		{"monospace"},
		{"serif"},
		{"No Such Family 627", "sans-serif"},
	}
	for _, families := range lists {
		for _, bold := range []bool{false, true} {
			for _, italic := range []bool{false, true} {
				want := fs.faceForWith(families, bold, italic, nil)
				for round := 0; round < 3; round++ {
					if got := fs.FaceFor(families, bold, italic); got != want {
						t.Fatalf("FaceFor(%q, %v, %v) round %d = %p, want %p (uncached)",
							families, bold, italic, round, got, want)
					}
				}
			}
		}
	}
}

// A cache hit must not redo the resolution: OnUse fires once per
// distinct resolved combination during a resolution, so repeated calls
// for the same list must not fire it again.
func TestFaceForResolveCacheHitSkipsResolution(t *testing.T) {
	fs := resolveTestFontSet(t)
	uses := 0
	fs.OnUse = func(family string, bold, italic bool, path string) { uses++ }
	families := []string{"Verdana", "Geneva", "sans-serif"}
	first := fs.FaceFor(families, false, false)
	if uses == 0 {
		t.Fatal("OnUse did not fire for the first resolution")
	}
	afterFirst := uses
	for i := 0; i < 5; i++ {
		if got := fs.FaceFor(families, false, false); got != first {
			t.Fatalf("call %d = %p, want cached %p", i, got, first)
		}
	}
	if uses != afterFirst {
		t.Fatalf("OnUse fired %d more times on cache hits, want 0", uses-afterFirst)
	}
	if n := len(fs.resolve); n != 1 {
		t.Fatalf("len(resolve) = %d, want 1", n)
	}
}

// Different styles and different lists are different cache entries.
func TestFaceForResolveCacheKeySeparation(t *testing.T) {
	fs := resolveTestFontSet(t)
	fs.FaceFor([]string{"Verdana", "sans-serif"}, false, false)
	fs.FaceFor([]string{"Verdana", "sans-serif"}, true, false)
	fs.FaceFor([]string{"Verdana", "sans-serif"}, false, true)
	fs.FaceFor([]string{"Arial", "sans-serif"}, false, false)
	if n := len(fs.resolve); n != 4 {
		t.Fatalf("len(resolve) = %d, want 4 distinct keys", n)
	}
	// Bold and regular must not share an entry when the set has both.
	if fs.Bold != nil && fs.Bold != fs.Regular {
		reg := fs.FaceFor([]string{"Verdana", "sans-serif"}, false, false)
		bold := fs.FaceFor([]string{"Verdana", "sans-serif"}, true, false)
		if reg == bold {
			t.Fatal("bold resolution returned the regular face (cache key ignores style)")
		}
	}
}

// The cache is bounded: inserting past the limit clears it instead of
// growing without limit.
func TestFaceForResolveCacheBounded(t *testing.T) {
	fs := resolveTestFontSet(t)
	for i := 0; i < maxResolveCache+100; i++ {
		fs.FaceFor([]string{fmt.Sprintf("missing-family-%d", i)}, false, false)
	}
	if n := len(fs.resolve); n > maxResolveCache {
		t.Fatalf("len(resolve) = %d, want <= %d", n, maxResolveCache)
	} else if n == 0 {
		t.Fatal("resolve cache is empty after insertions")
	}
}

// Results obtained through a document @font-face callback belong to
// that document: they must neither be stored in nor served from the
// shared cache.
func TestFaceForWithDocumentFaceBypassesCache(t *testing.T) {
	fs := resolveTestFontSet(t)
	docFace := fs.Bold
	if docFace == nil || docFace == fs.Regular {
		t.Skip("need a bold face distinct from regular")
	}
	got := fs.FaceForWith([]string{"docfont627"}, false, false, func(name string) *Face {
		if name == "docfont627" {
			return docFace
		}
		return nil
	})
	if got != docFace {
		t.Fatalf("FaceForWith with document face = %p, want %p", got, docFace)
	}
	if n := len(fs.resolve); n != 0 {
		t.Fatalf("document resolution polluted the shared cache: len(resolve) = %d", n)
	}
	if shared := fs.FaceFor([]string{"docfont627"}, false, false); shared == docFace {
		t.Fatal("shared FaceFor returned the document face")
	}
}

// SetGenericFamilies changes resolution inputs, so it drops cached
// results.
func TestSetGenericFamiliesClearsResolveCache(t *testing.T) {
	fs := resolveTestFontSet(t)
	fs.FaceFor([]string{"Verdana", "sans-serif"}, false, false)
	if len(fs.resolve) == 0 {
		t.Fatal("cache not populated")
	}
	fs.SetGenericFamilies(map[string]string{})
	if n := len(fs.resolve); n != 0 {
		t.Fatalf("len(resolve) = %d after SetGenericFamilies, want 0", n)
	}
}

// Concurrent resolutions of the same lists must agree (run with -race
// to also check the cache's locking).
func TestFaceForResolveCacheConcurrent(t *testing.T) {
	fs := resolveTestFontSet(t)
	lists := [][]string{
		{"Verdana", "Geneva", "sans-serif"},
		{"Arial", "sans-serif"},
		{"monospace"},
	}
	// want[j][b] is the expected face for lists[j] with bold = b==1.
	want := make([][2]*Face, len(lists))
	for i, families := range lists {
		want[i][0] = fs.FaceFor(families, false, false)
		want[i][1] = fs.FaceFor(families, true, false)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				for j, families := range lists {
					b := i % 2
					if got := fs.FaceFor(families, b == 1, false); got != want[j][b] {
						t.Errorf("FaceFor(%q, bold=%v) = %p, want %p", families, b == 1, got, want[j][b])
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}
