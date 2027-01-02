package viewer

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReadFontConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if got, err := readFontConfig(path); err != nil || got != nil {
		t.Fatalf("missing config: %v, %v", got, err)
	}
	for _, tc := range []struct {
		input string
		valid bool
	}{
		{`# Font mappings
[fonts]
default = "Go"
sans-serif = 'Go Mono' # monospace fallback`, true},
		{`[fonts]
unknown = "Go"`, false},
		{`[fonts]
serif = 5`, false},
		{`[fonts`, false},
	} {
		if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readFontConfig(path)
		if (err == nil) != tc.valid {
			t.Fatalf("%s: %v", tc.input, err)
		}
		if tc.valid && got["sans-serif"] != "Go Mono" {
			t.Fatalf("mapping = %v", got)
		}
	}
}

func TestDefaultFontConfigPath(t *testing.T) {
	got, err := defaultFontConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	var want string
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			t.Fatal(err)
		}
		want = filepath.Join(dir, "asagao-browser", "config.toml")
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		want = filepath.Join(home, ".config", "asagao-browser", "config.toml")
	}
	if got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}

func TestOpenFolderCommand(t *testing.T) {
	cases := []struct {
		goos string
		want string
	}{
		{"darwin", "open"},
		{"windows", "explorer"},
		{"linux", "xdg-open"},
	}
	for _, tc := range cases {
		cmd, args := openFolderCommand(tc.goos, "/tmp/cfg")
		if cmd != tc.want || len(args) != 1 || args[0] != "/tmp/cfg" {
			t.Errorf("openFolderCommand(%q) = %q %v, want %q [/tmp/cfg]", tc.goos, cmd, args, tc.want)
		}
	}
}

func TestOpenConfigFolderAtCreatesAndOpens(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "asagao-browser")
	var opened string
	orig := openFolderFn
	openFolderFn = func(d string) error {
		opened = d
		return nil
	}
	defer func() { openFolderFn = orig }()

	got, err := openConfigFolderAt(dir)
	if err != nil {
		t.Fatalf("openConfigFolderAt: %v", err)
	}
	if got != dir || opened != dir {
		t.Fatalf("got=%q opened=%q, want %q", got, opened, dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatalf("config dir was not created: %v", err)
	}
}

func TestReadLocaleLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if got, err := readLocaleLanguage(path); err != nil || got != "" {
		t.Fatalf("missing config: %q, %v", got, err)
	}
	for _, tc := range []struct {
		input string
		want  string
		valid bool
	}{
		{"[locale]\nlanguage = \"ja-JP\" # UI language", "ja-JP", true},
		{"[fonts]\nserif = \"Go\"", "", true},
		{"[locale]\nlanguage = 5", "", false},
		{"[locale", "", false},
	} {
		if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readLocaleLanguage(path)
		if (err == nil) != tc.valid || got != tc.want {
			t.Fatalf("%q: got %q, %v; want %q (valid=%v)", tc.input, got, err, tc.want, tc.valid)
		}
	}
	// [locale] does not disturb the [fonts] reader.
	if err := os.WriteFile(path, []byte("[locale]\nlanguage = \"ko\"\n[fonts]\nserif = \"Go\""), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := readFontConfig(path); err != nil || got["serif"] != "Go" {
		t.Fatalf("readFontConfig = %v, %v", got, err)
	}
}

func TestReadFallbackFontDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if got, err := readFallbackFontDownload(path); err != nil || got != "auto" {
		t.Fatalf("missing config: %q, %v", got, err)
	}
	for _, tc := range []struct {
		input string
		want  string
		valid bool
	}{
		{"", "auto", true},
		{"[fonts]\nserif = \"Go\"", "auto", true},
		{"[fallback-fonts]\ndownload = \"auto\"", "auto", true},
		{"[fallback-fonts]\ndownload = \"off\" # no network", "off", true},
		{"[fallback-fonts]\ndownload = \"on\"", "", false},
		{"[fallback-fonts]\ndownload = \"OFF\"", "", false},
		{"[fallback-fonts]\ndownload = false", "", false},
		{"[fallback-fonts", "", false},
	} {
		if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readFallbackFontDownload(path)
		if (err == nil) != tc.valid || got != tc.want {
			t.Fatalf("%q: got %q, %v; want %q (valid=%v)", tc.input, got, err, tc.want, tc.valid)
		}
	}
	// [fallback-fonts] does not disturb the [fonts] reader.
	if err := os.WriteFile(path, []byte("[fallback-fonts]\ndownload = \"off\"\n[fonts]\nserif = \"Go\""), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := readFontConfig(path); err != nil || got["serif"] != "Go" {
		t.Fatalf("readFontConfig = %v, %v", got, err)
	}
}

func TestReadKioskMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if got, err := readKioskMode(path); got || err != nil {
		t.Fatalf("missing config: %v, %v", got, err)
	}
	for input, want := range map[string]bool{`browser.mode = "kiosk"`: true, "[browser]\nmode = 'kiosk'": true, "": false, `browser.mode = "normal"`: false} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := readKioskMode(path); got != want || err != nil {
			t.Errorf("%q: got %v, %v; want %v", input, got, err, want)
		}
	}
}

func TestReadHistoryLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if n, err := readHistoryLimit(path); n != 1000 || err != nil {
		t.Errorf("missing file = %d, %v; want 1000", n, err)
	}
	for _, tc := range []struct {
		body    string
		want    int
		wantErr bool
	}{
		{"[fonts]\n", 1000, false},
		{"[history]\nmax_entries = 50\n", 50, false},
		{"[history]\nmax_entries = 0\n", 0, false},
		{"[history]\nmax_entries = 10000\n", 10000, false},
		{"[history]\nmax_entries = 10001\n", 1000, true},
		{"[history]\nmax_entries = -1\n", 1000, true},
		{"[history]\nmax_entries = \"many\"\n", 1000, true},
	} {
		if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		if n, err := readHistoryLimit(path); n != tc.want || (err != nil) != tc.wantErr {
			t.Errorf("%q = %d, %v; want %d, error %v", tc.body, n, err, tc.want, tc.wantErr)
		}
	}
}
