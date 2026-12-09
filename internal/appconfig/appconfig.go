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
	"strings"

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

// ScriptBlocking is the [browser] script blocking configuration
// (Issue #627 item 6): whether the built-in list of measurement and
// advertising domains is enabled, plus the user's own additional
// domains. The zero value blocks nothing; hosts turn the values
// into a netload.ScriptBlocker.
type ScriptBlocking struct {
	BlockTracking bool
	Domains       []string
}

// ReadScriptBlocking reads the [browser] block_tracking_scripts and
// blocked_script_domains values from the config.toml at path. A
// missing file or missing keys mean the zero value (blocking off).
func ReadScriptBlocking(path string) (ScriptBlocking, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ScriptBlocking{}, nil
	}
	if err != nil {
		return ScriptBlocking{}, err
	}
	var config struct {
		Browser struct {
			BlockTrackingScripts bool     `toml:"block_tracking_scripts"`
			BlockedScriptDomains []string `toml:"blocked_script_domains"`
		} `toml:"browser"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return ScriptBlocking{}, err
	}
	return ScriptBlocking{
		BlockTracking: config.Browser.BlockTrackingScripts,
		Domains:       config.Browser.BlockedScriptDomains,
	}, nil
}

// ResolveScriptBlocking is ReadScriptBlocking with the default
// config path (see Path).
func ResolveScriptBlocking() (ScriptBlocking, error) {
	path, err := Path()
	if err != nil {
		return ScriptBlocking{}, err
	}
	return ReadScriptBlocking(path)
}

// DownloadDirEnvVar is the environment variable that overrides the
// config file's download directory (Issue #586).
const DownloadDirEnvVar = "ASAGAO_DOWNLOAD_DIR"

// ReadDownloadDir reads the [browser] download_dir value from the
// config.toml at path, as written. A missing file or a missing key
// means "" (use the OS default download folder).
func ReadDownloadDir(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var config struct {
		Browser struct {
			DownloadDir string `toml:"download_dir"`
		} `toml:"browser"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return "", err
	}
	return config.Browser.DownloadDir, nil
}

// ResolveDownloadDirAt resolves the configured download directory
// against the config.toml at path: a non-empty ASAGAO_DOWNLOAD_DIR
// environment variable wins over the file. The value is expanded with
// expandDownloadDir. The result is "" when nothing is configured.
func ResolveDownloadDirAt(path string) (string, error) {
	v := os.Getenv(DownloadDirEnvVar)
	if v == "" {
		var err error
		v, err = ReadDownloadDir(path)
		if err != nil {
			return "", err
		}
	}
	return expandDownloadDir(v)
}

// ResolveDownloadDir is ResolveDownloadDirAt with the default config
// path (see Path).
func ResolveDownloadDir() (string, error) {
	path, err := Path()
	if err != nil {
		return "", err
	}
	return ResolveDownloadDirAt(path)
}

// expandDownloadDir expands a leading "~" or "~/" to the home
// directory and makes a relative path absolute against the home
// directory. An empty value stays empty.
func expandDownloadDir(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch {
	case v == "~":
		return filepath.Clean(home), nil
	case strings.HasPrefix(v, "~/"), strings.HasPrefix(v, `~\`):
		v = v[2:]
	case filepath.IsAbs(v):
		return filepath.Clean(v), nil
	}
	return filepath.Clean(filepath.Join(home, v)), nil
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
