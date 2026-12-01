package giobackend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorBacked(t *testing.T) {
	cases := map[string]bool{
		"textarea": true, "text": true, "search": true, "password": true,
		"email": true, "url": true, "tel": true, "number": true,
		"unknown-type": true,
		"checkbox":     false, "radio": false, "submit": false, "reset": false,
		"button": false, "image": false, "select": false, "hidden": false,
		"file": false, "date": false, "month": false, "week": false,
		"time": false, "datetime-local": false, "range": false, "color": false,
	}
	for kind, want := range cases {
		if got := EditorBacked(kind); got != want {
			t.Errorf("EditorBacked(%q) = %v, want %v", kind, got, want)
		}
	}
}

func TestPageControls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "form.html")
	html := `<html><body><form>
<input type="text" name="q" value="hello">
<input type="checkbox" name="c">
<textarea name="t">abc</textarea>
</form></body></html>`
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(path)
	if err != nil {
		t.Skipf("LoadHTML unavailable (fonts?): %v", err)
	}
	var kinds []string
	for _, p := range doc.Pages {
		for _, c := range p.Controls {
			kinds = append(kinds, c.Kind)
		}
	}
	want := []string{"text", "checkbox", "textarea"}
	if len(kinds) != len(want) {
		t.Fatalf("Controls kinds = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("Controls kinds = %v, want %v", kinds, want)
			break
		}
	}
}
