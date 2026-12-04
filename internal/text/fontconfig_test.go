package text

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func TestConfiguredGenericFamilies(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular.ttf")
	if err := os.WriteFile(regular, goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mono.ttf"), gomono.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	fs, err := LoadFontSet([]string{dir}, regular, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	missing := fs.SetGenericFamilies(map[string]string{"default": "Go Mono", "sans-serif": "Go Mono", "monospace": "Go Mono", "serif": "missing family"})
	if len(missing) != 1 || missing[0] != "missing family" {
		t.Fatalf("missing = %v", missing)
	}
	for _, families := range [][]string{nil, {"sans-serif"}, {"monospace"}} {
		if got := fs.FaceFor(families, false, false).FamilyName(); got != "Go Mono" {
			t.Errorf("FaceFor(%v) = %q", families, got)
		}
	}
	if got := fs.FaceFor([]string{"Go", "sans-serif"}, false, false).FamilyName(); got != "Go" {
		t.Errorf("explicit family = %q", got)
	}
	if got := fs.FaceFor([]string{"serif"}, false, false); got != fs.Regular {
		t.Error("missing family did not fall back")
	}
}
