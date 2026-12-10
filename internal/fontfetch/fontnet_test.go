//go:build fontnet

package fontfetch

import (
	"context"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
)

// TestFetchRealIPAex downloads the real IPAex package from the embedded
// defaults table. It is the only test that uses the network (just test-fontnet).
func TestFetchRealIPAex(t *testing.T) {
	table, err := fontdefaults.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	id, pkg, ok := PackageForLang(table, "ja")
	if !ok {
		t.Fatal("no downloadable package for ja")
	}
	f := &Fetcher{Root: t.TempDir()}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := f.Fetch(ctx, id, pkg); err != nil {
		t.Fatalf("Fetch(%s): %v", id, err)
	}
	if _, ok := f.InstalledDir(id, pkg); !ok {
		t.Fatalf("package %s is not installed and verified after Fetch", id)
	}
}
