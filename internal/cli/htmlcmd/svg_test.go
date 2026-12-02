package htmlcmd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPagePathsSVG(t *testing.T) {
	cases := []struct {
		output string
		n      int
		want   []string
	}{
		{"out.pdf", 1, []string{"out.svg"}},
		{"out.svg", 1, []string{"out.svg"}},
		{"out.pdf", 2, []string{"out-1.svg", "out-2.svg"}},
		{"dir/out.svg", 3, []string{"dir/out-1.svg", "dir/out-2.svg", "dir/out-3.svg"}},
	}
	for _, c := range cases {
		if got := pagePaths(c.output, ".svg", c.n); !reflect.DeepEqual(got, c.want) {
			t.Errorf("pagePaths(%q, .svg, %d) = %v, want %v", c.output, c.n, got, c.want)
		}
	}
}

func TestWritePagesSVGCollision(t *testing.T) {
	dir := t.TempDir()
	written := map[string]bool{}
	if err := writePages(filepath.Join(dir, "a.pdf"), ".svg", [][]byte{[]byte("<svg/>")}, written); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.svg")); err != nil {
		t.Fatalf("a.svg not written: %v", err)
	}
	if err := writePages(filepath.Join(dir, "a.html"), ".svg", [][]byte{[]byte("other")}, written); err == nil {
		t.Error("second write to the same SVG name was allowed")
	}
}
