package text

import (
	"os"
	"testing"
)

const (
	aliasLibSans     = "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf"
	aliasLibSansBold = "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf"
	aliasLibSerif    = "/usr/share/fonts/truetype/liberation/LiberationSerif-Regular.ttf"
	aliasDejaVu      = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
	aliasDejaVuMono  = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
)

func requireFonts(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("%s not installed", p)
		}
	}
}

// aliasFontSet returns a FontSet with a manual index (no system scan).
func aliasFontSet(index map[string]*family) *FontSet {
	fs := &FontSet{}
	fs.once.Do(func() {}) // keep buildIndex from replacing the manual index
	fs.index = index
	return fs
}

func TestAliasSansResolvesToLiberationSans(t *testing.T) {
	requireFonts(t, aliasLibSans, aliasDejaVu)
	fs := aliasFontSet(map[string]*family{
		"liberation sans": {regular: faceRef{path: aliasLibSans}},
		"dejavu sans":     {regular: faceRef{path: aliasDejaVu}},
	})
	got := fs.FaceFor([]string{"Verdana", "Geneva", "sans-serif"}, false, false)
	if got == nil || got.FamilyName() != "Liberation Sans" {
		t.Errorf("got %v, want Liberation Sans", got)
	}
}

func TestAliasQuotedName(t *testing.T) {
	requireFonts(t, aliasLibSans)
	fs := aliasFontSet(map[string]*family{
		"liberation sans": {regular: faceRef{path: aliasLibSans}},
	})
	got := fs.FaceFor([]string{`"Verdana"`}, false, false)
	if got == nil || got.FamilyName() != "Liberation Sans" {
		t.Errorf("got %v, want Liberation Sans for a quoted name", got)
	}
}

func TestAliasExactMatchBeatsSubstitution(t *testing.T) {
	requireFonts(t, aliasLibSans, aliasLibSerif)
	fs := aliasFontSet(map[string]*family{
		"liberation sans": {regular: faceRef{path: aliasLibSans}},
		"ipaexgothic":     {regular: faceRef{path: aliasLibSerif}}, // stand-in file
	})
	got := fs.FaceFor([]string{"Arial", "IPAexGothic"}, false, false)
	if got == nil || got.Path() != aliasLibSerif {
		t.Errorf("got %v, want the face registered as ipaexgothic", got)
	}
}

func TestAliasSerif(t *testing.T) {
	requireFonts(t, aliasLibSerif)
	fs := aliasFontSet(map[string]*family{
		"liberation serif": {regular: faceRef{path: aliasLibSerif}},
	})
	got := fs.FaceFor([]string{"Times New Roman", "serif"}, false, false)
	if got == nil || got.FamilyName() != "Liberation Serif" {
		t.Errorf("got %v, want Liberation Serif", got)
	}
}

func TestAliasMono(t *testing.T) {
	requireFonts(t, aliasDejaVuMono, aliasLibSans)
	fs := aliasFontSet(map[string]*family{
		"liberation sans":  {regular: faceRef{path: aliasLibSans}},
		"dejavu sans mono": {regular: faceRef{path: aliasDejaVuMono}},
	})
	got := fs.FaceFor([]string{"Source Code Pro"}, false, false)
	if got == nil || got.FamilyName() != "DejaVu Sans Mono" {
		t.Errorf("got %v, want DejaVu Sans Mono", got)
	}
}

func TestAliasUnknownFamilyUsesBaseFace(t *testing.T) {
	requireFonts(t, aliasDejaVu, aliasLibSans)
	base, err := loadFace(aliasDejaVu)
	if err != nil {
		t.Skip(err)
	}
	fs := aliasFontSet(map[string]*family{
		"liberation sans": {regular: faceRef{path: aliasLibSans}},
	})
	fs.Regular, fs.Bold = base, base
	got := fs.FaceFor([]string{"No Such Family XYZ"}, false, false)
	if got != base {
		t.Errorf("got %v, want the base face", got)
	}
}

func TestAliasBold(t *testing.T) {
	requireFonts(t, aliasLibSans, aliasLibSansBold)
	fs := aliasFontSet(map[string]*family{
		"liberation sans": {
			regular: faceRef{path: aliasLibSans},
			bold:    faceRef{path: aliasLibSansBold},
		},
	})
	got := fs.FaceFor([]string{"Verdana"}, true, false)
	if got == nil || got.Path() != aliasLibSansBold {
		t.Errorf("got %v, want the Liberation Sans Bold face", got)
	}
}
