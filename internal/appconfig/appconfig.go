// Package appconfig reads the browser's config.toml for the hosts
// (the viewer and the command-line tools). The library packages never
// read the file themselves; a host resolves the values it needs here
// and passes them down explicitly, the same split internal/fontcfg
// uses for font directories.
package appconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/BurntSushi/toml"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// UserAgentEnvVar is the environment variable that overrides the
// config file's User-Agent (Issue #393), following the ASAGAO_*
// naming of the other per-app overrides (ASAGAO_COOKIE_FILE,
// ASAGAO_STORAGE_FILE, ...).
const UserAgentEnvVar = "ASAGAO_USER_AGENT"

// Path returns the path of the browser's config.toml: on Windows
// %APPDATA%\asagao-browser\config.toml (os.UserConfigDir), and on
// macOS and Linux ~/.config/asagao-browser/config.toml. This is the
// same location the viewer's font and locale settings use.
func Path() (string, error) {
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "asagao-browser", "config.toml"), nil
	}
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".config", "asagao-browser", "config.toml"), nil
}

// ReadUserAgent reads the [browser] user_agent value from the
// config.toml at path. A missing file or a missing key means "" (not
// configured). A present value is validated with
// scripting.ValidateUserAgent, so an invalid value is an error rather
// than something sent on the wire.
func ReadUserAgent(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var config struct {
		Browser struct {
			UserAgent string `toml:"user_agent"`
		} `toml:"browser"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return "", err
	}
	if err := scripting.ValidateUserAgent(config.Browser.UserAgent); err != nil {
		return "", fmt.Errorf("%s: [browser] user_agent: %w", path, err)
	}
	return config.Browser.UserAgent, nil
}

// ResolveUserAgentAt resolves the configured User-Agent against the
// config.toml at path: a non-empty ASAGAO_USER_AGENT environment
// variable wins over the file. The result is "" when nothing is
// configured (callers fall back to scripting.DefaultUserAgent). An
// invalid value in either source is an error: an explicit setting
// that is broken must not silently fall back to another source.
func ResolveUserAgentAt(path string) (string, error) {
	if ua := os.Getenv(UserAgentEnvVar); ua != "" {
		if err := scripting.ValidateUserAgent(ua); err != nil {
			return "", fmt.Errorf("%s: %w", UserAgentEnvVar, err)
		}
		return ua, nil
	}
	return ReadUserAgent(path)
}

// ResolveUserAgent is ResolveUserAgentAt with the default config
// path (see Path).
func ResolveUserAgent() (string, error) {
	path, err := Path()
	if err != nil {
		return "", err
	}
	return ResolveUserAgentAt(path)
}

// ReadLocaleLanguage reads the [locale] language value from the
// config.toml at path (Issue #458). A missing file or a missing key
// means "" (detect from the environment and OS).
func ReadLocaleLanguage(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var config struct {
		Locale struct {
			Language string `toml:"language"`
		} `toml:"locale"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return "", err
	}
	return config.Locale.Language, nil
}

// ResolveLocaleLanguage is ReadLocaleLanguage with the default config
// path (see Path).
func ResolveLocaleLanguage() (string, error) {
	path, err := Path()
	if err != nil {
		return "", err
	}
	return ReadLocaleLanguage(path)
}
