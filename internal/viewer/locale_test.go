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

func TestResolveUILocale(t *testing.T) {
	for _, tc := range []struct {
		env, native, want string
	}{
		{"", "en-US", "en-US"},
		{"C.UTF-8", "ja-JP", "ja-JP"},
		{"en_US.UTF-8", "ja-JP", "en_US.UTF-8"},
		{"C.UTF-8", "", "C.UTF-8"},
	} {
		got := resolveUILocale(envOf(map[string]string{"LANG": tc.env}), func() string { return tc.native })
		if got != tc.want {
			t.Errorf("LANG=%q, display language %q: got %q, want %q", tc.env, tc.native, got, tc.want)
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
	if uiStringsEN.Bookmarks == "" || uiStringsEN.History == "" || uiStringsEN.HistoryList == "" ||
		uiStringsEN.Back == "" || uiStringsEN.Forward == "" || uiStringsEN.Reload == "" ||
		uiStringsEN.Settings == "" ||
		uiStringsEN.Save == "" || uiStringsEN.SavePDF == "" || uiStringsEN.SavePNG == "" || uiStringsEN.SaveText == "" ||
		uiStringsEN.Saved == "" || uiStringsEN.SaveFailed == "" ||
		uiStringsEN.Debug == "" || uiStringsEN.ViewSource == "" || uiStringsEN.Console == "" ||
		uiStringsEN.ConsoleInput == "" || uiStringsEN.ConsoleDisabled == "" || uiStringsEN.ConsoleBusy == "" ||
		uiStringsEN.Run == "" || uiStringsEN.Close == "" {
		t.Errorf("English strings have an empty field: %+v", uiStringsEN)
	}
}

// The toolbar is built from the selected strings.
func TestToolbarUsesUIStrings(t *testing.T) {
	tb := newToolbar()
	type itemSpec struct {
		sep      bool
		label    string
		children []itemSpec
	}
	want := []itemSpec{
		{label: uiText.NewTab},
		{label: uiText.CloseTab},
		{sep: true},
		{label: uiText.Bookmarks},
		{sep: true},
		{
			label: uiText.History,
			children: []itemSpec{
				{label: uiText.HistoryList},
				{label: uiText.Back},
				{label: uiText.Forward},
				{label: uiText.Reload},
			},
		},
		{sep: true},
		{label: uiText.TextSizeMenu},
		{label: uiText.Settings},
		{sep: true},
		{
			label: uiText.Save,
			children: []itemSpec{
				{label: uiText.SavePDF},
				{label: uiText.SavePNG},
				{sep: true},
				{label: uiText.SaveText},
			},
		},
		{sep: true},
		{
			label: uiText.Debug,
			children: []itemSpec{
				{label: uiText.ViewSource},
				{label: uiText.Console},
			},
		},
	}
	var check func(prefix string, got []*menuItem, exp []itemSpec)
	check = func(prefix string, got []*menuItem, exp []itemSpec) {
		if len(got) != len(exp) {
			t.Fatalf("%s: got %d items, want %d", prefix, len(got), len(exp))
		}
		for i, w := range exp {
			it := got[i]
			if it.separator != w.sep {
				t.Errorf("%s[%d]: separator = %v, want %v", prefix, i, it.separator, w.sep)
			}
			if it.label != w.label {
				t.Errorf("%s[%d]: label = %q, want %q", prefix, i, it.label, w.label)
			}
			if len(w.children) > 0 || len(it.children) > 0 {
				check(prefix+"."+w.label, it.children, w.children)
			}
		}
	}
	check("menu", tb.items, want)
}
