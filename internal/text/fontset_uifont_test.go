package text

import (
	"os"
	"path/filepath"
	"testing"
)

// uiFontCandidates are tried in order; the first readable one is used.
var uiFontCandidates = []string{
	"../../fonts/ipaexg.ttf",
	"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
	"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
}

func TestUIFontsStartWithResolvedFont(t *testing.T) {
	var data []byte
	var name string
	for _, c := range uiFontCandidates {
		if b, err := os.ReadFile(c); err == nil {
			data, name = b, filepath.Base(c)
			break
		}
	}
	if data == nil {
		t.Skip("no CJK font available")
	}
	dir := t.TempDir()
	want := filepath.Join(dir, name)
	if err := os.WriteFile(want, data, 0o644); err != nil {
		t.Fatal(err)
	}
	fonts, err := LoadFontSet([]string{dir}, "", "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	uis := fonts.UIFonts()
	if len(uis) == 0 {
		t.Fatal("UIFonts is empty")
	}
	if uis[0].Path != want {
		t.Errorf("first UI font = %q, want %q", uis[0].Path, want)
	}
	seen := map[UIFont]bool{}
	for _, u := range uis {
		if _, err := os.Stat(u.Path); err != nil {
			t.Errorf("UI font %q does not exist: %v", u.Path, err)
		}
		if seen[u] {
			t.Errorf("UI font %+v listed twice", u)
		}
		seen[u] = true
	}
	face := fonts.FaceFor([]string{"sans-serif"}, false, false)
	if face == nil {
		t.Fatal("FaceFor(sans-serif) returned nil")
	}
	if face.Path() != uis[0].Path || face.Index() != uis[0].Index {
		t.Errorf("FaceFor = (%q, %d), want UIFonts()[0] = (%q, %d)",
			face.Path(), face.Index(), uis[0].Path, uis[0].Index)
	}
}
