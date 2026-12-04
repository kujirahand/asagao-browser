package render

import (
	"bytes"
	"compress/zlib"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

// contentStreams returns the inflated content of every Flate stream in
// a written PDF (the same approach as internal/pdf's tests, except the
// marker includes the preceding newline so "endstream" is not matched).
func contentStreams(out []byte) string {
	var sb strings.Builder
	rest := out
	for {
		i := bytes.Index(rest, []byte("\nstream\n"))
		if i < 0 {
			break
		}
		rest = rest[i+len("\nstream\n"):]
		j := bytes.Index(rest, []byte("\nendstream"))
		if j < 0 {
			break
		}
		if zr, err := zlib.NewReader(bytes.NewReader(rest[:j])); err == nil {
			data, _ := io.ReadAll(zr)
			sb.Write(data)
		}
		rest = rest[j:]
	}
	return sb.String()
}

// TestImageItemClip: an ImageItem with a clip (object-fit: cover and
// friends) must be painted inside a PDF clipping path; one without a
// clip must not gain one.
func TestImageItemClip(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "a.png"), 10, 10)
	render := func(it layout.ImageItem) string {
		page := &layout.Page{Width: 200, Height: 100, Items: []layout.Item{it}}
		var buf bytes.Buffer
		if err := Render([]*layout.Page{page}, nil, dir, false, &buf); err != nil {
			t.Fatal(err)
		}
		return contentStreams(buf.Bytes())
	}
	clipped := render(layout.ImageItem{Src: "a.png", Dir: dir, X: -30, Y: 0, W: 120, H: 60,
		ClipX: 0, ClipY: 0, ClipW: 60, ClipH: 60})
	if !strings.Contains(clipped, " re W n") {
		t.Errorf("clipped image painted without a clipping path:\n%s", clipped)
	}
	if strings.Index(clipped, " re W n") > strings.Index(clipped, " Do") {
		t.Errorf("clipping path must precede the image paint:\n%s", clipped)
	}
	plain := render(layout.ImageItem{Src: "a.png", Dir: dir, X: 0, Y: 0, W: 60, H: 60})
	if strings.Contains(plain, " re W n") {
		t.Errorf("unclipped image gained a clipping path:\n%s", plain)
	}
}
