package fontfetch

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
)

func TestPackageForLangEmbedded(t *testing.T) {
	table, err := fontdefaults.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	id, pkg, ok := PackageForLang(table, "ja-JP")
	if !ok || id != "ipaex" || pkg.Download == nil {
		t.Fatalf("ja-JP -> %q ok=%v, want ipaex", id, ok)
	}
}

func TestPackageForLangSynthetic(t *testing.T) {
	table, err := fontdefaults.Parse([]byte(`{
  "version": 1,
  "profiles": {"*": {"*": {"default": ["A"]}}},
  "fallbackFonts": {"ja": ["nodl", "dl"], "*": ["other"]},
  "packages": {
    "nodl": {},
    "dl": {"download": {"url": "https://example.invalid/a.ttf", "sha256": "` + sum([]byte("x")) + `", "size": 1, "format": "file"}},
    "other": {}
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	if id, _, ok := PackageForLang(table, "ja"); !ok || id != "dl" {
		t.Errorf("ja -> %q ok=%v, want dl (skipping the package without a download)", id, ok)
	}
	if _, _, ok := PackageForLang(table, "xx"); ok {
		t.Error("xx has only a non-downloadable package; want ok=false")
	}
	if _, _, ok := PackageForLang(nil, "ja"); ok {
		t.Error("nil table must not be ok")
	}
}
