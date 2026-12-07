package html2pdf

import (
	"bytes"
	"os"
	"sync"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/text"
)

func skipNoFonts(t *testing.T) {
	t.Helper()
	if _, err := text.LoadFonts(nil); err != nil {
		t.Skipf("no system font available: %v", err)
	}
}

func TestLoadFontSetCachedSharesEqualParams(t *testing.T) {
	skipNoFonts(t)
	a, err := loadFontSetCached(&Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadFontSetCached(&Options{FontDirs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("nil and empty FontDirs should share a FontSet")
	}
}

func TestFontSetKeyDistinguishesParams(t *testing.T) {
	keys := map[string]bool{}
	for _, o := range []*Options{
		{},
		{FontDirs: []string{"a"}},
		{FontDirs: []string{"a", "b"}},
		{FontDirs: []string{"a\x00b"}},
		{FontFile: "a"},
		{FontFileBold: "a"},
		{FontFileItalic: "a"},
		{FontFileBoldItalic: "a"},
	} {
		k := fontSetKey(o)
		if keys[k] {
			t.Errorf("key collision for %+v", o)
		}
		keys[k] = true
	}
}

func TestLoadFontSetCachedBypassWithOnFontUse(t *testing.T) {
	skipNoFonts(t)
	shared, err := loadFontSetCached(&Options{})
	if err != nil {
		t.Fatal(err)
	}
	opts := &Options{OnFontUse: func(FontUse) {}}
	a, err := loadFontSetCached(opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadFontSetCached(opts)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || a == shared || b == shared {
		t.Error("OnFontUse must bypass the cache and yield fresh FontSets")
	}
	if shared.OnUse != nil {
		t.Error("cached FontSet must not carry an OnUse callback")
	}
}

func TestConvertPNGReusesFontSetAndFiresOnFontUse(t *testing.T) {
	skipNoFonts(t)
	src := []byte("<p>hello</p>")
	first, err := ConvertPNG(src, &Options{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ConvertPNG(src, &Options{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(second) {
		t.Fatalf("page count differs: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if !bytes.Equal(first[i], second[i]) {
			t.Errorf("page %d PNG differs between calls", i)
		}
	}
	for i := 0; i < 2; i++ {
		n := 0
		opts := &Options{OnFontUse: func(FontUse) { n++ }}
		if _, err := ConvertPNG(src, opts, 1); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Errorf("call %d: OnFontUse did not fire", i)
		}
	}
}

func TestConcurrentConvertSharedFontSet(t *testing.T) {
	skipNoFonts(t)
	src, err := os.ReadFile("testdata/invoice.html")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 8)
	outs := make([][]byte, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			pngs, err := ConvertPNG(src, &Options{BaseDir: "testdata"}, 1)
			if err == nil && len(pngs) > 0 {
				outs[i] = pngs[0]
			}
			errs[i] = err
		}(i)
	}
	wg.Wait()
	for i := range errs {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: %v", i, errs[i])
		}
		if !bytes.Equal(outs[i], outs[0]) {
			t.Fatalf("goroutine %d output differs", i)
		}
	}
}
