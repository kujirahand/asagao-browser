package viewer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/BurntSushi/toml"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
)

// readFontConfig reads browser font mappings. A missing file means defaults.
func readFontConfig(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var config struct {
		Fonts map[string]string `toml:"fonts"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return nil, err
	}
	allowed := make(map[string]bool)
	for _, key := range fontdefaults.GenericKeys() {
		allowed[key] = true
	}
	for key := range config.Fonts {
		if !allowed[key] {
			return nil, fmt.Errorf("unknown font mapping %q", key)
		}
	}
	return config.Fonts, nil
}

// readLocaleLanguage reads [locale] language from config.toml. A missing file
// or key means "" (detect from the environment and OS).
func readLocaleLanguage(path string) (string, error) {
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

// readFallbackFontDownload reads [fallback-fonts] download from
// config.toml: "auto" (default, also for a missing file/key) or "off".
func readFallbackFontDownload(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "auto", nil
	}
	if err != nil {
		return "", err
	}
	var config struct {
		FallbackFonts struct {
			Download string `toml:"download"`
		} `toml:"fallback-fonts"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return "", err
	}
	switch mode := config.FallbackFonts.Download; mode {
	case "":
		return "auto", nil
	case "auto", "off":
		return mode, nil
	default:
		return "", fmt.Errorf("[fallback-fonts] download must be \"auto\" or \"off\", got %q", mode)
	}
}

// Limits of [history] max_entries.
const (
	defaultHistoryEntries = 1000
	maxHistoryEntries     = 10000
)

// readHistoryLimit reads [history] max_entries from config.toml: how many
// pages the browsing history keeps (Issue #999). A missing file or key
// means the default, 0 means no history. The default is also returned with
// an error.
func readHistoryLimit(path string) (int, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return defaultHistoryEntries, nil
	}
	if err != nil {
		return defaultHistoryEntries, err
	}
	var config struct {
		History struct {
			MaxEntries *int `toml:"max_entries"`
		} `toml:"history"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return defaultHistoryEntries, err
	}
	n := config.History.MaxEntries
	if n == nil {
		return defaultHistoryEntries, nil
	}
	if *n < 0 || *n > maxHistoryEntries {
		return defaultHistoryEntries, fmt.Errorf("[history] max_entries must be from 0 to %d, got %d", maxHistoryEntries, *n)
	}
	return *n, nil
}

// defaultFontConfigPath returns the per-OS personal data folder for the
// browser: %APPDATA%\asagao-browser\config.toml on Windows (os.UserConfigDir),
// and ~/.config/asagao-browser/config.toml on macOS and Linux.
func defaultFontConfigPath() (string, error) {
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

// defaultConfigDir returns the directory holding the browser's config.toml.
func defaultConfigDir() (string, error) {
	p, err := defaultFontConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}

// openFolderCommand returns the OS command and arguments to open dir in the
// system file manager.
func openFolderCommand(goos, dir string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{dir}
	case "windows":
		return "explorer", []string{dir}
	default:
		return "xdg-open", []string{dir}
	}
}

var openFolderFn = func(dir string) error {
	name, args := openFolderCommand(runtime.GOOS, dir)
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the child (open / explorer / xdg-open exits quickly) so repeated
	// use of the Settings menu does not accumulate zombie processes.
	go func() { _ = cmd.Wait() }()
	return nil
}

// openConfigFolder ensures the browser's config directory exists and opens it
// in the system file manager.
func openConfigFolder() (string, error) {
	dir, err := defaultConfigDir()
	if err != nil {
		return "", err
	}
	return openConfigFolderAt(dir)
}

func openConfigFolderAt(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := openFolderFn(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func readKioskMode(path string) (bool, error) {
	var config struct {
		Browser struct {
			Mode string `toml:"mode"`
		} `toml:"browser"`
	}
	_, err := toml.DecodeFile(path, &config)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil && config.Browser.Mode == "kiosk", err
}
