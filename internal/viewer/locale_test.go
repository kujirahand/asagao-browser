//go:build browser

package viewer

import "testing"

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestPickLocalePriority(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"LANGUAGE wins", map[string]string{"LANGUAGE": "en_US.UTF-8", "LC_ALL": "ja_JP.UTF-8", "LANG": "ja_JP.UTF-8"}, "en_US.UTF-8"},
		{"LANGUAGE first entry", map[string]string{"LANGUAGE": "ja_JP:en_US"}, "ja_JP"},
		{"LC_ALL over LANG", map[string]string{"LC_ALL": "en_US.UTF-8", "LANG": "ja_JP.UTF-8"}, "en_US.UTF-8"},
		{"LC_MESSAGES over LANG", map[string]string{"LC_MESSAGES": "en_US.UTF-8", "LANG": "ja_JP.UTF-8"}, "en_US.UTF-8"},
		{"LANGUAGE over LC_MESSAGES", map[string]string{"LANGUAGE": "ja_JP:en_US", "LC_MESSAGES": "en_US.UTF-8"}, "ja_JP"},
		{"LC_ALL over LC_MESSAGES", map[string]string{"LC_ALL": "en_US.UTF-8", "LC_MESSAGES": "ja_JP.UTF-8"}, "en_US.UTF-8"},
		{"whitespace trimmed", map[string]string{"LANGUAGE": "  ja_JP  "}, "ja_JP"},
		{"LANG only", map[string]string{"LANG": "ja_JP.UTF-8"}, "ja_JP.UTF-8"},
		{"empty LANGUAGE skipped", map[string]string{"LANGUAGE": "", "LANG": "en_US.UTF-8"}, "en_US.UTF-8"},
		{"nothing set", map[string]string{}, ""},
	}
	for _, c := range cases {
		if got := pickLocale(envOf(c.env)); got != c.want {
			t.Errorf("%s: pickLocale = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestUIStringsForLocale(t *testing.T) {
	for _, loc := range []string{"ja", "ja_JP", "ja_JP.UTF-8", "JA-jp"} {
		if got := uiStringsForLocale(loc); got != uiStringsJA {
			t.Errorf("locale %q: got %+v, want Japanese", loc, got)
		}
	}
	for _, loc := range []string{"en", "en_US.UTF-8", "en_GB", "C", "POSIX", "de_DE.UTF-8", "fr_FR"} {
		if got := uiStringsForLocale(loc); got != uiStringsEN {
			t.Errorf("locale %q: got %+v, want English", loc, got)
		}
	}
	if got := uiStringsForLocale(""); got != uiStringsJA {
		t.Errorf("no locale: got %+v, want Japanese (default)", got)
	}
	// Every field is translated (guards a forgotten field).
	if uiStringsEN.Back == "" || uiStringsEN.Forward == "" || uiStringsEN.Reload == "" || uiStringsEN.CopyURL == "" ||
		uiStringsEN.SavePDF == "" || uiStringsEN.SavePNG == "" ||
		uiStringsEN.Saved == "" || uiStringsEN.SaveFailed == "" || uiStringsEN.Bookmarks == "" ||
		uiStringsEN.Debug == "" || uiStringsEN.ViewSource == "" {
		t.Errorf("English strings have an empty field: %+v", uiStringsEN)
	}
}

// The toolbar is built from the selected strings.
func TestToolbarUsesUIStrings(t *testing.T) {
	tb := newToolbar()
	if len(tb.items) != 8 {
		t.Fatalf("menu items = %d, want 8", len(tb.items))
	}
	want := []string{uiText.Back, uiText.Forward, uiText.Reload, uiText.Bookmarks, uiText.CopyURL, uiText.SavePDF, uiText.SavePNG, uiText.Debug}
	for i, w := range want {
		if tb.items[i].label != w {
			t.Errorf("item %d label = %q, want %q", i, tb.items[i].label, w)
		}
	}
	debugItem := tb.items[len(tb.items)-1]
	if len(debugItem.children) != 1 || debugItem.children[0].label != uiText.ViewSource {
		t.Errorf("debug submenu children = %+v, want [%q]", debugItem.children, uiText.ViewSource)
	}
}
