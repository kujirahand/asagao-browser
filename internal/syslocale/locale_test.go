package syslocale

import "testing"

func TestNormalizeAndKey(t *testing.T) {
	tests := []struct{ in, tag, key string }{
		{"ja_JP.UTF-8", "ja-JP", "ja"},
		{"zh_CN.UTF-8", "zh-Hans-CN", "zh-Hans"},
		{"zh_TW.Big5", "zh-Hant-TW", "zh-Hant"},
		{"zh-Hant-HK", "zh-Hant-HK", "zh-Hant"},
		{"zh_HK", "zh-Hant-HK", "zh-Hant"},
		{"zh_SG", "zh-Hans-SG", "zh-Hans"},
		{"zh", "zh-Hans", "zh-Hans"},
		{"zh_Hans_CN@x", "zh-Hans-CN", "zh-Hans"},
		{"en_GB", "en-GB", "en"},
		{"en_US.UTF-8@euro", "en-US", "en"},
		{"ko_KR.UTF-8", "ko-KR", "ko"},
		{"de_DE.UTF-8", "de-DE", "de"},
		{"es-419", "es-419", "es"},
		{"C.UTF-8", "", ""},
		{"C", "", ""},
		{"POSIX", "", ""},
		{"", "", ""},
		{"  ", "", ""},
		{"1234", "", ""},
		{"japanese", "ja", "ja"},
		{"english", "en", "en"},
		{"de-1901", "de", "de"},
		{"en-!", "", ""},
		{"en--US", "", ""},
		{"ja-x!", "", ""},
		{"en-US-abc", "", ""},
	}
	for _, tt := range tests {
		tag := Normalize(tt.in)
		if tag != tt.tag {
			t.Errorf("Normalize(%q) = %q, want %q", tt.in, tag, tt.tag)
		}
		if key := Key(tag); key != tt.key {
			t.Errorf("Key(%q) = %q, want %q", tag, key, tt.key)
		}
	}
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		t.Setenv(k, "")
	}
	old := osLocale
	osLocale = func() string { return "" }
	t.Cleanup(func() { osLocale = old })
}

func TestDetectPriority(t *testing.T) {
	clearEnv(t)
	if got := Detect(""); got != "" {
		t.Errorf("all unknown: got %q", got)
	}
	osLocale = func() string { return "ko_KR" }
	if got := Detect(""); got != "ko-KR" {
		t.Errorf("os api: got %q", got)
	}
	t.Setenv("LANG", "de_DE.UTF-8")
	if got := Detect(""); got != "de-DE" {
		t.Errorf("LANG: got %q", got)
	}
	t.Setenv("LC_CTYPE", "fr_FR.UTF-8")
	if got := Detect(""); got != "fr-FR" {
		t.Errorf("LC_CTYPE: got %q", got)
	}
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	if got := Detect(""); got != "ja-JP" {
		t.Errorf("LC_ALL: got %q", got)
	}
	if got := Detect("zh_TW"); got != "zh-Hant-TW" {
		t.Errorf("explicit: got %q", got)
	}
}

func TestDetectSkipsCAndPOSIX(t *testing.T) {
	clearEnv(t)
	t.Setenv("LC_ALL", "C.UTF-8")
	t.Setenv("LC_CTYPE", "POSIX")
	t.Setenv("LANG", "ja_JP.UTF-8")
	if got := Detect(""); got != "ja-JP" {
		t.Errorf("got %q", got)
	}
}

func TestFirstDefaultsElement(t *testing.T) {
	tests := map[string]string{
		"(\n    \"ja-JP\",\n    \"en-JP\"\n)\n": "ja-JP",
		"(\n    en,\n    ja\n)":                 "en",
		"ja_JP\n":                               "ja_JP",
		"":                                      "",
		"(\n)":                                  "",
	}
	for in, want := range tests {
		if got := firstDefaultsElement(in); got != want {
			t.Errorf("firstDefaultsElement(%q) = %q, want %q", in, got, want)
		}
	}
}
