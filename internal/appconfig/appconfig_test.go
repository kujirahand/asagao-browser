package appconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadUserAgent(t *testing.T) {
	path := writeConfig(t, "[browser]\nuser_agent = \"CustomBrowser/1.0\"\n")
	ua, err := ReadUserAgent(path)
	if err != nil {
		t.Fatal(err)
	}
	if ua != "CustomBrowser/1.0" {
		t.Errorf("ReadUserAgent = %q, want %q", ua, "CustomBrowser/1.0")
	}
}

func TestReadUserAgentMissing(t *testing.T) {
	// A missing file means "not configured", not an error.
	ua, err := ReadUserAgent(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if ua != "" {
		t.Errorf("ReadUserAgent = %q, want \"\"", ua)
	}
	// A file without a [browser] section likewise.
	path := writeConfig(t, "[fonts]\ndefault = \"serif\"\n")
	ua, err = ReadUserAgent(path)
	if err != nil {
		t.Fatal(err)
	}
	if ua != "" {
		t.Errorf("ReadUserAgent = %q, want \"\"", ua)
	}
}

func TestReadUserAgentInvalid(t *testing.T) {
	path := writeConfig(t, "[browser]\nuser_agent = \"bad\\nua\"\n")
	if _, err := ReadUserAgent(path); err == nil {
		t.Error("ReadUserAgent with a newline in the value = nil error, want an error")
	}
	path = writeConfig(t, "this is not = [ toml")
	if _, err := ReadUserAgent(path); err == nil {
		t.Error("ReadUserAgent with broken TOML = nil error, want an error")
	}
}

func TestResolveUserAgentAtPriority(t *testing.T) {
	path := writeConfig(t, "[browser]\nuser_agent = \"ConfigBrowser/1.0\"\n")

	t.Setenv(UserAgentEnvVar, "")
	ua, err := ResolveUserAgentAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if ua != "ConfigBrowser/1.0" {
		t.Errorf("ResolveUserAgentAt = %q, want the config value %q", ua, "ConfigBrowser/1.0")
	}

	// The environment variable wins over the file.
	t.Setenv(UserAgentEnvVar, "EnvBrowser/2.0")
	ua, err = ResolveUserAgentAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if ua != "EnvBrowser/2.0" {
		t.Errorf("ResolveUserAgentAt = %q, want the env value %q", ua, "EnvBrowser/2.0")
	}

	// An invalid env value is an error, not a silent fall back to the
	// config value.
	t.Setenv(UserAgentEnvVar, "bad\nua")
	if _, err := ResolveUserAgentAt(path); err == nil {
		t.Error("ResolveUserAgentAt with an invalid env value = nil error, want an error")
	} else if !strings.Contains(err.Error(), UserAgentEnvVar) {
		t.Errorf("error = %v, want it to name %s", err, UserAgentEnvVar)
	}
}

func TestResolveDownloadDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(DownloadDirEnvVar, "")

	// Not configured.
	if got, err := ResolveDownloadDirAt(filepath.Join(t.TempDir(), "nope.toml")); err != nil || got != "" {
		t.Errorf("missing file: got %q, %v", got, err)
	}
	if got, err := ReadDownloadDir(writeConfig(t, "[browser]\nuser_agent = \"x\"\n")); err != nil || got != "" {
		t.Errorf("missing key: got %q, %v", got, err)
	}

	// The raw read keeps the value as written.
	path := writeConfig(t, "[browser]\ndownload_dir = '~/Stuff'\n")
	if got, err := ReadDownloadDir(path); err != nil || got != "~/Stuff" {
		t.Errorf("ReadDownloadDir = %q, %v", got, err)
	}
	// Tilde expansion.
	if got, err := ResolveDownloadDirAt(path); err != nil || got != filepath.Join(home, "Stuff") {
		t.Errorf("tilde: got %q, %v", got, err)
	}
	// Relative paths are anchored at the home directory.
	rel := writeConfig(t, "[browser]\ndownload_dir = 'files/dl'\n")
	if got, err := ResolveDownloadDirAt(rel); err != nil || got != filepath.Join(home, "files", "dl") {
		t.Errorf("relative: got %q, %v", got, err)
	}
	// Absolute paths are kept.
	abs := filepath.Join(t.TempDir(), "dl")
	absCfg := writeConfig(t, "[browser]\ndownload_dir = '"+abs+"'\n")
	if got, err := ResolveDownloadDirAt(absCfg); err != nil || got != abs {
		t.Errorf("absolute: got %q, %v", got, err)
	}
	// The environment variable wins over the file.
	t.Setenv(DownloadDirEnvVar, "~")
	if got, err := ResolveDownloadDirAt(path); err != nil || got != filepath.Clean(home) {
		t.Errorf("env: got %q, %v", got, err)
	}
	// A broken file is an error.
	t.Setenv(DownloadDirEnvVar, "")
	if _, err := ResolveDownloadDirAt(writeConfig(t, "[browser\n")); err == nil {
		t.Error("expected an error for broken TOML")
	}
}

func TestPathEndsWithConfigToml(t *testing.T) {
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, filepath.Join("asagao-browser", "config.toml")) {
		t.Errorf("Path = %q, want .../asagao-browser/config.toml", path)
	}
}
