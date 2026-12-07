package text

import "testing"

func TestAdvanceMeasureCacheConsistent(t *testing.T) {
	f := testFace(t)
	runes := []rune{'a', 'W', ' ', 'あ', '漢', 0x10FFFD, 0xE000}
	strs := []string{"", "abc", "日本語とASCII", "a\U0010FFFDb"}
	sizes := []float64{0, 8, 12.5, 24}

	type key struct {
		i int
		s float64
	}
	advWant := map[key]float64{}
	for i, r := range runes {
		for _, sz := range sizes {
			advWant[key{i, sz}] = f.Advance(r, sz)
		}
	}
	// Reference width computed without the Measure cache.
	ref := func(s string, sz float64) float64 {
		var w float64
		for _, r := range s {
			w += f.Advance(r, sz)
		}
		return w
	}
	measWant := map[key]float64{}
	for i, s := range strs {
		for _, sz := range sizes {
			measWant[key{i, sz}] = ref(s, sz)
		}
	}
	for round := 0; round < 3; round++ {
		for i, r := range runes {
			for _, sz := range sizes {
				if got := f.Advance(r, sz); got != advWant[key{i, sz}] {
					t.Fatalf("round %d Advance(%U, %v) = %v, want %v", round, r, sz, got, advWant[key{i, sz}])
				}
			}
		}
		for i, s := range strs {
			for _, sz := range sizes {
				if got := f.Measure(s, sz); got != measWant[key{i, sz}] {
					t.Fatalf("round %d Measure(%q, %v) = %v, want %v", round, s, sz, got, measWant[key{i, sz}])
				}
			}
		}
	}
	if got := f.Measure("", 12); got != 0 {
		t.Errorf("Measure(empty) = %v, want 0", got)
	}
}

func TestMeasureCacheBounded(t *testing.T) {
	f := testFace(t)
	want := f.Measure("abc", 10)
	for i := 0; i < maxMeasureCache+10; i++ {
		f.Measure("abc", float64(100+i))
	}
	f.mu.Lock()
	n := len(f.measure)
	f.mu.Unlock()
	if n > maxMeasureCache {
		t.Errorf("measure cache has %d entries, want <= %d", n, maxMeasureCache)
	}
	if got := f.Measure("abc", 10); got != want {
		t.Errorf("Measure after eviction = %v, want %v", got, want)
	}
}

const benchSentence = "アサガオブラウザは Go で実装された experimental browser です。HTML/CSS を表示します。"

func BenchmarkFaceAdvance(b *testing.B) {
	fonts, err := LoadFonts(nil)
	if err != nil {
		b.Skipf("no system font available: %v", err)
	}
	f := fonts.Regular
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, r := range benchSentence {
			f.Advance(r, 12)
		}
	}
}

func BenchmarkFaceMeasure(b *testing.B) {
	fonts, err := LoadFonts(nil)
	if err != nil {
		b.Skipf("no system font available: %v", err)
	}
	f := fonts.Regular
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f.Measure(benchSentence, 12)
	}
}
