package giobackend

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func TestGenericFamiliesWithoutDefaults(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no usable base font: %v", err)
	}
	r := NewRenderer()
	r.SetFontFamilies(map[string]string{"serif": "Some Font"})
	got := r.genericFamilies(fonts)
	if len(got) != 1 || got["serif"] != "Some Font" {
		t.Fatalf("without a table, mappings must pass through unchanged: %v", got)
	}
}

func TestGenericFamiliesWithDefaults(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no usable base font: %v", err)
	}
	base := fonts.Regular.FamilyName()
	if !fonts.HasFamily(base) {
		t.Skipf("base family %q is not indexed", base)
	}
	table, err := fontdefaults.Parse([]byte(`{
  "version": 1,
  "profiles": {"*": {"*": {
    "default": ["No Such Font 1", "` + base + `"],
    "serif": ["No Such Font 2"]
  }}}
}`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	r.SetFontDefaults(table, "", false)
	got := r.genericFamilies(fonts)
	if got["default"] != base {
		t.Errorf("default = %q, want %q", got["default"], base)
	}
	if _, ok := got["serif"]; ok {
		t.Errorf("serif has no installed candidate but got %q", got["serif"])
	}

	// A user mapping that is installed beats the table.
	r.SetFontFamilies(map[string]string{"serif": base})
	if got := r.genericFamilies(fonts); got["serif"] != base {
		t.Errorf("config serif = %q, want %q", got["serif"], base)
	}

	// Setting the defaults drops a cached font set.
	r.fonts = fonts
	r.SetFontDefaults(table, "ja", true)
	if r.fonts != nil {
		t.Error("SetFontDefaults must reset the cached font set")
	}
}
