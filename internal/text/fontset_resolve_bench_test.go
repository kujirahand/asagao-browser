package text

import "testing"

// Benchmarks for repeated FaceFor resolution of the same family lists,
// as layout does for every text run (and, in inline layout, per rune
// group) of a page. HN-style lists name fonts that are not installed on
// Linux, so every uncached call also walks the substitute (alias) pass.

func benchFontSet(b *testing.B) *FontSet {
	b.Helper()
	fs, err := LoadFontSet(nil, "", "", "", "")
	if err != nil {
		b.Skipf("no usable base font: %v", err)
	}
	// Warm up: the first resolution builds the font index (a directory
	// scan) and loads the resolved faces. That one-time cost must not be
	// averaged into the per-call numbers below.
	for _, families := range [][]string{
		{"Verdana", "Geneva", "sans-serif"},
		{"Arial", "Helvetica Neue", "Helvetica", "sans-serif"},
		{"monospace"},
	} {
		fs.FaceFor(families, false, false)
		fs.FaceFor(families, true, false)
	}
	return fs
}

func BenchmarkFaceForUninstalled(b *testing.B) {
	fs := benchFontSet(b)
	families := []string{"Verdana", "Geneva", "sans-serif"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if fs.FaceFor(families, false, false) == nil {
			b.Fatal("FaceFor returned nil")
		}
	}
}

func BenchmarkFaceForUninstalledBold(b *testing.B) {
	fs := benchFontSet(b)
	families := []string{"Arial", "Helvetica Neue", "Helvetica", "sans-serif"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if fs.FaceFor(families, true, false) == nil {
			b.Fatal("FaceFor returned nil")
		}
	}
}

func BenchmarkFaceForGeneric(b *testing.B) {
	fs := benchFontSet(b)
	families := []string{"monospace"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if fs.FaceFor(families, false, false) == nil {
			b.Fatal("FaceFor returned nil")
		}
	}
}
