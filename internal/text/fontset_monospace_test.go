package text

import (
	"os"
	"reflect"
	"testing"
)

// The browser-style preference list must win over the generic "mono" scan:
// "courier new" does not contain "mono", so only the preference list (Linux,
// Western locale: "courier new" is in it) can pick the face registered under
// that name, while the generic scan would pick "zz mono".
func TestMonospacePrefersBrowserDefaultOverGenericScan(t *testing.T) {
	const dejavuMono = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
	const liberationMono = "/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf"
	if _, err := os.Stat(dejavuMono); err != nil {
		t.Skip("DejaVu Sans Mono not installed")
	}
	if _, err := os.Stat(liberationMono); err != nil {
		t.Skip("Liberation Mono not installed")
	}
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_CTYPE", "")
	t.Setenv("LANG", "en_US.UTF-8")

	fs := &FontSet{}
	fs.once.Do(func() {}) // keep buildIndex from replacing the manual index
	fs.index = map[string]*family{
		"courier new": {regular: faceRef{path: dejavuMono}},
		"zz mono":     {regular: faceRef{path: liberationMono}},
	}
	got := fs.FaceFor([]string{"monospace"}, false, false)
	if got == nil {
		t.Fatal("monospace did not resolve")
	}
	if got.FamilyName() != "DejaVu Sans Mono" {
		t.Errorf("monospace resolved to %q, want the face registered as \"courier new\" (DejaVu Sans Mono)", got.FamilyName())
	}
}

func TestPreferredMonoNames(t *testing.T) {
	winJa := []string{"ms gothic", "ｍｓ ゴシック", "biz udgothic", "biz udゴシック", "ms ui gothic"}
	winEn := []string{"courier new", "consolas", "lucida console", "courier"}
	macJa := []string{"osaka-mono", "osaka-等幅", "osaka－等幅", "osaka", "noto sans mono cjk jp", "hiragino kaku gothic pron", "hiragino kaku gothic pro"}
	macEn := []string{"courier", "menlo", "monaco", "courier new"}
	otherJa := []string{"noto sans mono cjk jp", "ipamona pgothic", "ipamona gothic", "ipa mona pgothic", "takao gothic", "vl gothic", "biz udgothic", "ms gothic", "osaka-mono"}
	otherEn := []string{"dejavu sans mono", "liberation mono", "noto sans mono", "ubuntu mono", "courier new", "courier"}
	join := func(groups ...[]string) []string {
		var out []string
		for _, g := range groups {
			out = append(out, g...)
		}
		return out
	}
	otherUnknown := join([]string{"noto sans mono cjk jp"}, otherEn, otherJa[1:])

	tests := []struct {
		goos  string
		class monoLocaleClass
		want  []string
	}{
		{"windows", monoLocaleJapanese, winJa},
		{"windows", monoLocaleWestern, winEn},
		{"windows", monoLocaleUnknown, join(winEn, winJa)},
		{"darwin", monoLocaleJapanese, macJa},
		{"darwin", monoLocaleWestern, macEn},
		{"darwin", monoLocaleUnknown, join(macJa, macEn)},
		{"linux", monoLocaleJapanese, otherJa},
		{"linux", monoLocaleWestern, otherEn},
		{"linux", monoLocaleUnknown, otherUnknown},
		{"freebsd", monoLocaleJapanese, otherJa},
		{"freebsd", monoLocaleWestern, otherEn},
		{"freebsd", monoLocaleUnknown, otherUnknown},
	}

	for _, tt := range tests {
		got := preferredMonoNames(tt.goos, tt.class)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("preferredMonoNames(%q, %v) = %v, want %v", tt.goos, tt.class, got, tt.want)
		}
	}
}

func TestStyleScore(t *testing.T) {
	regular := styleScore(&Face{subfamily: "regular"}, "regular")
	if got := styleScore(&Face{subfamily: "roman"}, "regular"); got != regular {
		t.Errorf("roman should rank as plain regular: got %d, want %d", got, regular)
	}
	medium := styleScore(&Face{subfamily: "medium"}, "regular")
	black := styleScore(&Face{subfamily: "black"}, "regular")
	if !(medium < black) {
		t.Errorf("medium (%d) should rank before black (%d) for the regular slot", medium, black)
	}
	upright := styleScore(&Face{subfamily: "black"}, "regular")
	oblique := styleScore(&Face{subfamily: "black oblique"}, "regular")
	if !(upright < oblique) {
		t.Errorf("upright (%d) should rank before oblique (%d)", upright, oblique)
	}
	if got := styleScore(&Face{subfamily: "bold"}, "bold"); got != 0 {
		t.Errorf("exact bold should score 0, got %d", got)
	}
	if got := styleScore(&Face{subfamily: "bold italic"}, "bold"); got != 4 {
		t.Errorf("bold italic for the bold slot should score 4 (italic only), got %d", got)
	}
	// A face that reaches the bold slot only via the OS/2 bold bit (its
	// subfamily does not claim bold) ranks below a semibold design.
	bitOnly := styleScore(&Face{subfamily: "regular"}, "bold")
	semi := styleScore(&Face{subfamily: "semibold"}, "bold")
	if !(semi < bitOnly) {
		t.Errorf("semibold (%d) should rank before a bold-bit-only regular (%d) for the bold slot", semi, bitOnly)
	}
}

func TestDetectMonoLocaleClass(t *testing.T) {
	tests := []struct {
		name   string
		lcAll  string
		lcType string
		lang   string
		want   monoLocaleClass
	}{
		{
			name: "japanese LANG",
			lang: "ja_JP.UTF-8",
			want: monoLocaleJapanese,
		},
		{
			name: "western LANG",
			lang: "en_US.UTF-8",
			want: monoLocaleWestern,
		},
		{
			name: "empty locale",
			want: monoLocaleUnknown,
		},
		{
			name: "C locale",
			lang: "C",
			want: monoLocaleUnknown,
		},
		{
			name:  "LC_ALL takes precedence over LANG",
			lcAll: "en_US.UTF-8",
			lang:  "ja_JP.UTF-8",
			want:  monoLocaleWestern,
		},
		{
			name:  "C in LC_ALL wins over LANG (no fallthrough, no OS API)",
			lcAll: "C",
			lang:  "ja_JP.UTF-8",
			want:  monoLocaleUnknown,
		},
		{
			name: "glibc long name japanese",
			lang: "japanese",
			want: monoLocaleJapanese,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("LC_ALL", tt.lcAll)
			t.Setenv("LC_CTYPE", tt.lcType)
			t.Setenv("LANG", tt.lang)

			if got := detectMonoLocaleClass(); got != tt.want {
				t.Fatalf("detectMonoLocaleClass() = %v, want %v", got, tt.want)
			}
		})
	}
}
