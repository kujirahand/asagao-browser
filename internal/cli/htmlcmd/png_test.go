package htmlcmd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWritePNGsCollision(t *testing.T) {
	dir := t.TempDir()
	written := map[string]bool{}
	first := filepath.Join(dir, "a.pdf")
	if err := writePNGs(first, [][]byte{[]byte("p1"), []byte("p2")}, written); err != nil {
		t.Fatal(err)
	}
	if err := writePNGs(filepath.Join(dir, "a-1.pdf"), [][]byte{[]byte("other")}, written); err == nil {
		t.Fatal("overlapping PNG output was accepted")
	}
	got, err := os.ReadFile(filepath.Join(dir, "a-1.png"))
	if err != nil || string(got) != "p1" {
		t.Fatalf("a-1.png = %q, %v", got, err)
	}
}

func TestPNGPaths(t *testing.T) {
	for _, c := range []struct {
		output string
		n      int
		want   []string
	}{
		{"name.pdf", 1, []string{"name.png"}},
		{"dir/name.pdf", 3, []string{"dir/name-1.png", "dir/name-2.png", "dir/name-3.png"}},
		{"name.png", 2, []string{"name-1.png", "name-2.png"}},
		{"name", 1, []string{"name.png"}},
	} {
		if got := pngPaths(c.output, c.n); !reflect.DeepEqual(got, c.want) {
			t.Errorf("pngPaths(%q, %d) = %v, want %v", c.output, c.n, got, c.want)
		}
	}
}
