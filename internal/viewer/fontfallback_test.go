//go:build browser

package viewer

import "testing"

func TestEmbeddedFontSet(t *testing.T) {
	fs, err := embeddedFontSet(nil)
	if err != nil {
		t.Fatal(err)
	}
	if fs.BaseFace(false, false) == nil || fs.BaseFace(true, false) == nil {
		t.Fatal("regular and bold base faces must exist")
	}
	if fs.BaseFace(false, false) == fs.BaseFace(true, false) {
		t.Error("bold should use the embedded bold face")
	}
	if fs.BaseFace(false, true) == nil {
		t.Error("italic must fall back to a base face")
	}
}
