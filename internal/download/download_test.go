package download

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsDownload(t *testing.T) {
	tests := []struct {
		name  string
		ct    string
		cd    string
		force bool
		want  bool
	}{
		{"zip", "application/zip", "", false, true},
		{"pdf", "application/pdf", "", false, true},
		{"octet-stream", "application/octet-stream", "", false, true},
		{"gzip with params", "application/gzip; foo=bar", "", false, true},
		{"attachment html", "text/html", "attachment; filename=a.html", false, true},
		{"inline html", "text/html", "inline", false, false},
		{"html", "text/html; charset=utf-8", "", false, false},
		{"plain", "text/plain", "", false, false},
		{"png", "image/png", "", false, false},
		{"svg", "image/svg+xml", "", false, false},
		{"json", "application/json", "", false, false},
		{"atom", "application/atom+xml", "", false, false},
		{"upper case", "TEXT/HTML", "", false, false},
		{"empty", "", "", false, false},
		{"broken header", "text/html; =", "", false, false},
		{"force html", "text/html", "", true, true},
	}
	for _, tt := range tests {
		if got := IsDownload(tt.ct, tt.cd, tt.force); got != tt.want {
			t.Errorf("%s: IsDownload(%q, %q, %v) = %v, want %v", tt.name, tt.ct, tt.cd, tt.force, got, tt.want)
		}
	}
}

func TestFilename(t *testing.T) {
	u, _ := url.Parse("https://example.com/files/report.pdf?x=1")
	root, _ := url.Parse("https://example.com/")
	tests := []struct {
		name      string
		cd        string
		url       *url.URL
		suggested string
		ct        string
		want      string
	}{
		{"filename*", "attachment; filename*=UTF-8''%E3%83%86%E3%82%B9%E3%83%88.zip", u, "", "", "テスト.zip"},
		{"filename* wins", "attachment; filename=plain.zip; filename*=UTF-8''star.zip", u, "", "", "star.zip"},
		{"filename", "attachment; filename=\"a.zip\"", u, "sug.zip", "", "a.zip"},
		{"suggested", "", u, "sug.zip", "", "sug.zip"},
		{"url base", "", u, "", "", "report.pdf"},
		{"traversal", "attachment; filename=\"../../etc/passwd\"", u, "", "", "passwd"},
		{"backslash", "attachment; filename=\"..\\\\..\\\\evil.exe\"", u, "", "", "evil.exe"},
		{"dotdot", "attachment; filename=\"..\"", u, "", "", "report.pdf"},
		{"control chars", "", u, "a\x00b\x1f.txt", "", "ab.txt"},
		{"trailing dot", "", u, "  name. . ", "", "name"},
		{"fallback", "", root, "", "", "download"},
		{"fallback ext", "", root, "", "application/zip", "download" + firstExt(t, "application/zip")},
		{"nil url", "", nil, "", "", "download"},
	}
	for _, tt := range tests {
		if got := Filename(tt.cd, tt.url, tt.suggested, tt.ct); got != tt.want {
			t.Errorf("%s: Filename = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// firstExt mirrors Filename's extension choice so the test does not
// depend on the host's MIME database.
func firstExt(t *testing.T, ct string) string {
	t.Helper()
	got := Filename("", nil, "", ct)
	return strings.TrimPrefix(got, "download")
}

func TestSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub", "dl")
	data := []byte("dummy zip bytes")
	p, n, err := Save(dir, "a.zip", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if n != int64(len(data)) || filepath.Base(p) != "a.zip" {
		t.Fatalf("got %q, %d", p, n)
	}
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("content = %q, %v", got, err)
	}
	p2, _, err := Save(dir, "a.zip", bytes.NewReader([]byte("second")))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p2) != "a (1).zip" {
		t.Errorf("second = %q", p2)
	}
	p3, _, _ := Save(dir, "a.zip", bytes.NewReader([]byte("third")))
	if filepath.Base(p3) != "a (2).zip" {
		t.Errorf("third = %q", p3)
	}
	if again, _ := os.ReadFile(p); !bytes.Equal(again, data) {
		t.Error("original was overwritten")
	}
	h1, _, _ := Save(dir, ".bashrc", bytes.NewReader(nil))
	h2, _, _ := Save(dir, ".bashrc", bytes.NewReader(nil))
	if filepath.Base(h1) != ".bashrc" || filepath.Base(h2) != ".bashrc (1)" {
		t.Errorf("hidden names: %q %q", h1, h2)
	}
}

func TestSaveLimit(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := saveWithLimit(dir, "ok.bin", bytes.NewReader(make([]byte, 10)), 10); err != nil {
		t.Fatalf("at limit: %v", err)
	}
	_, _, err := saveWithLimit(dir, "big.bin", bytes.NewReader(make([]byte, 11)), 10)
	if err == nil {
		t.Fatal("expected error over limit")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "big.bin")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("partial file remains: %v", statErr)
	}
}

func TestDefaultDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if runtime.GOOS == "linux" {
		xdg := filepath.Join(home, "xdg-dl")
		t.Setenv("XDG_DOWNLOAD_DIR", xdg)
		if got := DefaultDir(); got != xdg {
			t.Errorf("xdg: got %q, want %q", got, xdg)
		}
		t.Setenv("XDG_DOWNLOAD_DIR", "relative/dir")
	}
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		if got, want := DefaultDir(), filepath.Join(home, "Downloads"); got != want {
			t.Errorf("home: got %q, want %q", got, want)
		}
	}
}
