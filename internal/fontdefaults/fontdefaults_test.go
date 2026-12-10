package fontdefaults

import (
	"reflect"
	"strings"
	"testing"
)

func TestEmbeddedDefaultsValid(t *testing.T) {
	tbl, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if tbl == nil {
		t.Fatal("Embedded() returned a nil table")
	}
}

func TestGenericKeys(t *testing.T) {
	got := GenericKeys()
	if len(got) != 11 {
		t.Fatalf("GenericKeys = %v, want 11 names", got)
	}
	got[0] = "changed"
	if GenericKeys()[0] == "changed" {
		t.Error("GenericKeys must return a copy")
	}
}

const validBase = `"profiles": {"*": {"*": {"default": ["A"]}}}`

func TestParseErrors(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	dl := func(body string) string {
		return `{"version": 1, ` + validBase + `, "packages": {"p": {"families": {"default": "P"}, "download": ` + body + `}}}`
	}
	zip := func(files string) string {
		return `{"url": "https://example.com/p.zip", "sha256": "` + hash + `", "size": 10, "format": "zip", "files": ` + files + `}`
	}
	for _, tc := range []struct {
		name, json, want string
	}{
		{"bad version", `{"version": 2, ` + validBase + `}`, "version"},
		{"missing global", `{"version": 1, "profiles": {"linux": {"*": {"default": ["A"]}}}}`, `["*"]["*"]`},
		{"empty list", `{"version": 1, "profiles": {"*": {"*": {"default": []}}}}`, "empty"},
		{"blank name", `{"version": 1, "profiles": {"*": {"*": {"default": ["A", "  "]}}}}`, "blank"},
		{"duplicate", `{"version": 1, "profiles": {"*": {"*": {"default": ["A", "A"]}}}}`, "duplicate"},
		{"duplicate normalized", `{"version": 1, "profiles": {"*": {"*": {"default": ["A", " a "]}}}}`, "duplicate"},
		{"unknown field", `{"version": 1, "bogus": 1, ` + validBase + `}`, "unknown field"},
		{"unknown generic", `{"version": 1, "profiles": {"*": {"*": {"default": ["A"], "bogus": ["B"]}}}}`, "unknown generic"},
		{"upper language", `{"version": 1, "profiles": {"*": {"*": {"default": ["A"]}, "JA": {"default": ["B"]}}}}`, "language key"},
		{"lower script", `{"version": 1, "profiles": {"*": {"*": {"default": ["A"]}, "zh-hant": {"default": ["B"]}}}}`, "language key"},
		{"unknown package", `{"version": 1, ` + validBase + `, "fallbackFonts": {"*": ["nope"]}}`, "unknown package"},
		{"http url", dl(`{"url": "http://example.com/p.ttf", "sha256": "` + hash + `", "size": 10, "format": "file"}`), "https"},
		{"short sha", dl(`{"url": "https://example.com/p.ttf", "sha256": "abcd", "size": 10, "format": "file"}`), "sha256"},
		{"zero size", dl(`{"url": "https://example.com/p.ttf", "sha256": "` + hash + `", "size": 0, "format": "file"}`), "size"},
		{"huge size", dl(`{"url": "https://example.com/p.ttf", "sha256": "` + hash + `", "size": 67108865, "format": "file"}`), "size"},
		{"bad format", dl(`{"url": "https://example.com/p.ttf", "sha256": "` + hash + `", "size": 10, "format": "tar"}`), "format"},
		{"zip key with slash", dl(zip(`{"a/b.ttf": {"sha256": "` + hash + `"}}`)), "plain file name"},
		{"zip file bad sha", dl(zip(`{"a.ttf": {"sha256": "zz"}}`)), "sha256"},
		{"not json", `{`, "fontdefaults"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.json))
			if err == nil {
				t.Fatal("Parse succeeded, want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

func TestParseAcceptsUnknownOS(t *testing.T) {
	if _, err := Parse([]byte(`{"version": 1, "profiles": {"plan9": {"*": {"default": ["A"]}}, "*": {"*": {"default": ["A"]}}}}`)); err != nil {
		t.Fatal(err)
	}
}

const resolveJSON = `{
  "version": 1,
  "profiles": {
    "linux": {
      "ja": {"default": ["LinuxJa"], "serif": ["LinuxJaSerif"]},
      "zh-Hant": {"default": ["LinuxHant"]},
      "*": {"default": ["LinuxAny"], "serif": ["LinuxAnySerif"]}
    },
    "*": {
      "ja": {"default": ["LangJa"]},
      "*": {"default": ["Global"], "serif": ["GlobalSerif"], "monospace": ["GlobalMono"]}
    }
  },
  "fallbackFonts": {"ja": ["pkgja"], "*": ["pkgany"]},
  "packages": {
    "pkgja": {"families": {"default": "PkgJa"}},
    "pkgany": {"families": {"default": "PkgAny", "serif": "PkgAnySerif"}}
  }
}`

func TestResolve(t *testing.T) {
	tbl, err := Parse([]byte(resolveJSON))
	if err != nil {
		t.Fatal(err)
	}
	set := func(names ...string) func(string) bool {
		return func(n string) bool {
			for _, s := range names {
				if s == n {
					return true
				}
			}
			return false
		}
	}
	for _, tc := range []struct {
		name     string
		src      Source
		has      func(string) bool
		generic  string
		wantName string
		wantFrom string
	}{
		{"config wins", Source{GOOS: "linux", Lang: "ja-JP", User: map[string]string{"default": "Mine"}}, set("Mine", "LinuxJa"), "default", "Mine", "config"},
		{"config missing falls through", Source{GOOS: "linux", Lang: "ja-JP", User: map[string]string{"default": "Mine"}}, set("LinuxJa"), "default", "LinuxJa", "os+lang"},
		{"os+lang", Source{GOOS: "linux", Lang: "ja-JP"}, set("LinuxJa", "LangJa"), "default", "LinuxJa", "os+lang"},
		{"subtag drop", Source{GOOS: "linux", Lang: "zh-Hant-HK"}, set("LinuxHant"), "default", "LinuxHant", "os+lang"},
		{"lang only", Source{GOOS: "darwin", Lang: "ja"}, set("LangJa"), "default", "LangJa", "lang"},
		{"os only", Source{GOOS: "linux", Lang: "fr"}, set("LinuxAny", "Global"), "default", "LinuxAny", "os"},
		{"global", Source{GOOS: "darwin", Lang: "fr"}, set("Global"), "default", "Global", "global"},
		{"unknown lang skips lang steps", Source{GOOS: "linux"}, set("LinuxAny"), "default", "LinuxAny", "os"},
		{"falls to os step", Source{GOOS: "linux", Lang: "ja"}, set("LinuxAnySerif"), "serif", "LinuxAnySerif", "os"},
		{"fallback package", Source{GOOS: "linux", Lang: "ja"}, set("PkgJa"), "default", "PkgJa", "fallback"},
		{"fallback continues to star", Source{GOOS: "linux", Lang: "ja"}, set("PkgAnySerif"), "serif", "PkgAnySerif", "fallback"},
		{"fallback star", Source{GOOS: "linux", Lang: "fr"}, set("PkgAny"), "default", "PkgAny", "fallback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			families, choices, _ := tbl.Resolve(tc.src, tc.has)
			if families[tc.generic] != tc.wantName {
				t.Fatalf("%s = %q, want %q", tc.generic, families[tc.generic], tc.wantName)
			}
			found := false
			for _, c := range choices {
				if c.Generic == tc.generic {
					found = true
					if c.Family != tc.wantName || c.From != tc.wantFrom {
						t.Errorf("choice = %+v, want %s from %s", c, tc.wantName, tc.wantFrom)
					}
				}
			}
			if !found {
				t.Errorf("no choice for %s in %v", tc.generic, choices)
			}
		})
	}
}

func TestResolveDiagnostics(t *testing.T) {
	tbl, err := Parse([]byte(resolveJSON))
	if err != nil {
		t.Fatal(err)
	}
	none := func(string) bool { return false }

	families, choices, diags := tbl.Resolve(Source{GOOS: "linux", Lang: "ja-JP", User: map[string]string{"serif": "Mine"}}, none)
	if len(families) != 0 || len(choices) != 0 {
		t.Errorf("nothing installed, got %v %v", families, choices)
	}
	want := []string{
		`no installed font for default (linux/ja); using automatic selection`,
		`no installed font for monospace (linux/*); using automatic selection`,
		`font family "Mine" is unavailable`,
		`no installed font for serif (linux/ja); using automatic selection`,
	}
	if !reflect.DeepEqual(diags, want) {
		t.Errorf("diags =\n%q\nwant\n%q", diags, want)
	}
	for _, d := range diags {
		if strings.Contains(d, "cursive") || strings.Contains(d, "fantasy") {
			t.Errorf("generic without candidates produced a diagnostic: %q", d)
		}
	}

	all := func(string) bool { return true }
	_, _, diags = tbl.Resolve(Source{GOOS: "linux", Lang: "fr-FR", ExplicitLang: true}, all)
	if want := `language "fr" has no font defaults; using linux defaults`; len(diags) != 1 || diags[0] != want {
		t.Errorf("diags = %q, want [%q]", diags, want)
	}
	_, _, diags = tbl.Resolve(Source{GOOS: "linux", Lang: "fr-FR"}, all)
	if len(diags) != 0 {
		t.Errorf("implicit unknown language must be silent: %q", diags)
	}
	_, _, diags = tbl.Resolve(Source{GOOS: "linux", Lang: "ja-JP", ExplicitLang: true}, all)
	if len(diags) != 0 {
		t.Errorf("known explicit language must be silent: %q", diags)
	}
}

func TestResolveChoicesSorted(t *testing.T) {
	tbl, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	_, choices, _ := tbl.Resolve(Source{GOOS: "linux", Lang: "ja"}, func(string) bool { return true })
	for i := 1; i < len(choices); i++ {
		if choices[i-1].Generic >= choices[i].Generic {
			t.Fatalf("choices not sorted: %v", choices)
		}
	}
}

func TestFallbackPackageIDs(t *testing.T) {
	table, err := Parse([]byte(`{
  "version": 1,
  "profiles": {"*": {"*": {"default": ["A"]}}},
  "fallbackFonts": {
    "ja": ["p-ja"],
    "zh-Hant": ["p-tc", "p-any"],
    "*": ["p-any"]
  },
  "packages": {"p-ja": {}, "p-tc": {}, "p-any": {}}
}`))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		lang string
		want []string
	}{
		{"ja", []string{"p-ja", "p-any"}},
		{"ja-JP", []string{"p-ja", "p-any"}},
		{"zh-Hant-HK", []string{"p-tc", "p-any"}},
		{"zh-Hant", []string{"p-tc", "p-any"}},
		{"xx", []string{"p-any"}},
		{"", []string{"p-any"}},
	}
	for _, tt := range tests {
		got := table.FallbackPackageIDs(tt.lang)
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("FallbackPackageIDs(%q) = %v, want %v", tt.lang, got, tt.want)
		}
	}
}
