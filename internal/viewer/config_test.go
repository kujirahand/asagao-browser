package viewer

import (
	"os"
	"path/filepath"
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
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := defaultFontConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".config", "asagao-browser", "config.toml")
	if got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}
