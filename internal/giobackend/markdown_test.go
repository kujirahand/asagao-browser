package giobackend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseMarkdownFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "example.md")
	if err := os.WriteFile(p, []byte("# Hello\n\n[link](other.md)"), 0600); err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseFile(p)
	if err != nil {
		t.Fatal(err)
	}
	defer parsed.Session.Close()
	if parsed.BaseDir != dir {
		t.Fatalf("base directory = %q", parsed.BaseDir)
	}
	if len(parsed.Doc.Body.Children) == 0 {
		t.Fatal("empty document")
	}
}
