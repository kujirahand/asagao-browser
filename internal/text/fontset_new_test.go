package text

import (
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func TestNewFontSet(t *testing.T) {
	reg, err := ParseFace(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	bold, err := ParseFace(gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}

	fs := NewFontSet([]string{"dir-a", "dir-b"}, reg, bold)
	if len(fs.dirs) != 2 || fs.dirs[0] != "dir-a" || fs.dirs[1] != "dir-b" {
		t.Errorf("dirs not retained: %v", fs.dirs)
	}
	if fs.BaseFace(false, false) != reg || fs.BaseFace(true, false) != bold {
		t.Error("base faces not returned")
	}
	if fs.FaceFor([]string{"No Such Family"}, false, true) != reg {
		t.Error("italic request should fall back to the regular base face")
	}

	if got := NewFontSet(nil, reg, nil).BaseFace(true, false); got != reg {
		t.Error("nil bold should use regular")
	}
	if NewFontSet(nil, nil, bold) != nil {
		t.Error("nil regular should give nil")
	}
}
