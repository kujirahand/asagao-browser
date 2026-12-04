//go:build browser

package viewer

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestSavePage(t *testing.T) {
	src := filepath.Join(t.TempDir(), "index.html")
	html := `<p style="page-break-after:always">First page</p><p>Second page</p>`
	if err := os.WriteFile(src, []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := giobackend.ParseFile(src)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	// A save uses the already loaded document even if the source has gone away.
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}

	downloads := filepath.Join(t.TempDir(), "Downloads")
	pdfDir, err := savePageTo(p, "pdf", downloads)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := os.ReadFile(filepath.Join(pdfDir, "page.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf, []byte("/Count 2")) {
		t.Fatal("expected a two-page PDF")
	}

	pngDir, err := savePageTo(p, "png", downloads)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"page-001.png", "page-002.png"} {
		data, err := os.ReadFile(filepath.Join(pngDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	txtDir, err := savePageTo(p, "txt", downloads)
	if err != nil {
		t.Fatal(err)
	}
	txt, err := os.ReadFile(filepath.Join(txtDir, "page.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(txt), "First page\nSecond page\n"; got != want {
		t.Fatalf("page.txt = %q, want %q", got, want)
	}

	again, err := savePageTo(p, "pdf", downloads)
	if err != nil {
		t.Fatal(err)
	}
	if again == pdfDir {
		t.Fatal("repeat save reused the previous destination")
	}
}
