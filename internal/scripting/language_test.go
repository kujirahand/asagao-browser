package scripting

import (
	"reflect"
	"testing"
)

func TestResolveLanguages(t *testing.T) {
	cases := []struct {
		name     string
		explicit string
		env      map[string]string
		want     []string
	}{
		{"ja", "ja", nil, []string{"ja", "en-US", "en"}},
		{"ja_JP", "ja_JP", nil, []string{"ja-JP", "ja", "en-US", "en"}},
		{"en_US", "en_US", nil, []string{"en-US", "en"}},
		{"en", "en", nil, []string{"en", "en-US"}},
		{"zh_TW", "zh_TW", nil, []string{"zh-Hant-TW", "zh", "en-US", "en"}},
		{"explicit beats env", "fr_FR", map[string]string{"LANG": "ja_JP.UTF-8"}, []string{"fr-FR", "fr", "en-US", "en"}},
		{"env LANG", "", map[string]string{"LANG": "ja_JP.UTF-8"}, []string{"ja-JP", "ja", "en-US", "en"}},
		{"env LC_ALL overrides LANG", "", map[string]string{"LANG": "ja_JP.UTF-8", "LC_ALL": "fr_FR.UTF-8@euro"}, []string{"fr-FR", "fr", "en-US", "en"}},
		{"unparsable explicit", "!!", nil, []string{"en-US", "en"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
				t.Setenv(k, tc.env[k])
			}
			got := ResolveLanguages(tc.explicit)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ResolveLanguages(%q) = %v, want %v", tc.explicit, got, tc.want)
			}
		})
	}
}

func TestDefaultLanguagesCLocale(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	t.Setenv("LC_CTYPE", "")
	t.Setenv("LANG", "")
	got := DefaultLanguages()
	if len(got) == 0 || got[len(got)-1] != "en" {
		t.Errorf("DefaultLanguages() = %v, want a list ending in en", got)
	}
}

func TestAcceptLanguageHeader(t *testing.T) {
	cases := []struct {
		langs []string
		want  string
	}{
		{nil, ""},
		{[]string{"en"}, "en"},
		{[]string{"ja", "en-US", "en"}, "ja,en-US;q=0.9,en;q=0.8"},
		{[]string{"ja-JP", "ja", "en-US", "en"}, "ja-JP,ja;q=0.9,en-US;q=0.8,en;q=0.7"},
		{[]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"},
			"a,b;q=0.9,c;q=0.8,d;q=0.7,e;q=0.6,f;q=0.5,g;q=0.4,h;q=0.3,i;q=0.2,j;q=0.1,k;q=0.1,l;q=0.1"},
	}
	for _, tc := range cases {
		if got := AcceptLanguageHeader(tc.langs); got != tc.want {
			t.Errorf("AcceptLanguageHeader(%v) = %q, want %q", tc.langs, got, tc.want)
		}
	}
}

func TestResolveAcceptLanguage(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_CTYPE", "")
	t.Setenv("LANG", "ja_JP.UTF-8")
	if got := ResolveAcceptLanguage("de"); got != "de" {
		t.Errorf("explicit = %q, want de", got)
	}
	if got, want := ResolveAcceptLanguage(""), "ja-JP,ja;q=0.9,en-US;q=0.8,en;q=0.7"; got != want {
		t.Errorf("default = %q, want %q", got, want)
	}
}
