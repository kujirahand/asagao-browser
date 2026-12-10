// Package proxycfg resolves the HTTP proxy the user configured for
// asagao (Issue #369) and builds the transport the HTTP clients
// should use.
//
// The setting lives in config.toml under [proxy], and the
// ASAGAO_PROXY environment variable overrides the file. When
// nothing is configured the clients use a clone of
// http.DefaultTransport, so the standard HTTP_PROXY / HTTPS_PROXY /
// NO_PROXY environment variables keep working exactly as before;
// the clone differs from the default only in how many idle
// connections it keeps per host (see maxIdleConnsPerHost).
//
// This package is deliberately self-contained (it does not import
// internal/appconfig): both internal/netload and internal/scripting
// import it, and appconfig imports scripting, so going through
// appconfig would create an import cycle. The config path rule
// therefore duplicates appconfig.Path: on Windows
// %APPDATA%\asagao-browser\config.toml (os.UserConfigDir), and on
// macOS and Linux ~/.config/asagao-browser/config.toml.
package proxycfg

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
	"golang.org/x/net/http/httpproxy"
)

// EnvVar is the environment variable that overrides the config
// file's proxy URL, following the ASAGAO_* naming of the other
// per-app overrides (ASAGAO_USER_AGENT, ASAGAO_COOKIE_FILE, ...).
const EnvVar = "ASAGAO_PROXY"

// maxIdleConnsPerHost is the number of idle connections the
// transports built here keep per host. It matches the per-host
// concurrency caps of the callers (reqguard allows 8 in-flight
// requests per host and netload downloads subresources with a pool
// of 8), so the connections a page load opens can all stay alive
// for the next load instead of being closed down to the standard
// library default of 2, which forced fresh TCP/TLS handshakes on
// every subsequent wave of fetches (Issue #627, item 5).
const maxIdleConnsPerHost = 8

// tunedClone clones base with maxIdleConnsPerHost applied. A base
// that already keeps at least that many idle connections per host
// is never lowered. Cloning preserves the Proxy function, so proxy
// resolution (the environment variables, or the configured proxy in
// Transport) is unchanged.
func tunedClone(base *http.Transport) *http.Transport {
	tr := base.Clone()
	if tr.MaxIdleConnsPerHost < maxIdleConnsPerHost {
		tr.MaxIdleConnsPerHost = maxIdleConnsPerHost
	}
	return tr
}

// Settings is the resolved proxy configuration. A zero Settings
// (URL == "") means no proxy was configured.
type Settings struct {
	// URL is the proxy URL as configured. It may carry userinfo
	// (proxy authentication); never log it without MaskURL.
	URL string
	// NoProxy is the bypass list in NO_PROXY syntax. It is only
	// meaningful when URL is set.
	NoProxy string
}

// Resolve resolves the proxy setting from the environment and the
// default config.toml (see the package comment for its location).
// An explicitly configured but invalid value is an error: a broken
// setting must not silently fall back to another source.
func Resolve() (Settings, error) {
	path, err := configPath()
	if err != nil {
		return Settings{}, err
	}
	return ResolveAt(path)
}

// ResolveAt is Resolve against the config.toml at path.
func ResolveAt(path string) (Settings, error) {
	if v := os.Getenv(EnvVar); v != "" {
		if err := validateURL(v); err != nil {
			return Settings{}, fmt.Errorf("%s: %w", EnvVar, err)
		}
		return Settings{URL: v, NoProxy: envNoProxy()}, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var config struct {
		Proxy struct {
			URL     string `toml:"url"`
			NoProxy string `toml:"no_proxy"`
		} `toml:"proxy"`
	}
	meta, err := toml.Decode(string(data), &config)
	if err != nil {
		return Settings{}, fmt.Errorf("%s: %w", path, err)
	}
	if config.Proxy.URL == "" {
		return Settings{}, nil
	}
	if err := validateURL(config.Proxy.URL); err != nil {
		return Settings{}, fmt.Errorf("%s: [proxy] url: %w", path, err)
	}
	noProxy := envNoProxy()
	if meta.IsDefined("proxy", "no_proxy") {
		// Even an empty value counts: it deliberately clears the
		// environment's NO_PROXY for this proxy.
		noProxy = config.Proxy.NoProxy
	}
	return Settings{URL: config.Proxy.URL, NoProxy: noProxy}, nil
}

// Transport returns an http.Transport that sends requests through
// the configured proxy: a tuned clone of http.DefaultTransport
// (see tunedClone) with only the Proxy function replaced, so dial
// and timeout behaviour stays the platform default. It is an
// error to call it on a zero Settings.
func (s Settings) Transport() (*http.Transport, error) {
	if err := validateURL(s.URL); err != nil {
		return nil, err
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("proxycfg: http.DefaultTransport is not an *http.Transport")
	}
	tr := tunedClone(base)
	proxyForURL := (&httpproxy.Config{
		HTTPProxy:  s.URL,
		HTTPSProxy: s.URL,
		NoProxy:    s.NoProxy,
	}).ProxyFunc()
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		return proxyForURL(req.URL)
	}
	return tr, nil
}

// BaseTransport returns the RoundTripper new HTTP clients should
// use: the proxy transport when a proxy is configured, and a tuned
// clone of http.DefaultTransport otherwise (see tunedClone; the
// clone keeps the default's Proxy function, so the environment's
// proxy variables resolve exactly as before). A broken explicit
// setting logs a warning (with the password masked) and falls back
// to a direct connection, because the client constructors that
// call this have no way to report an error. The fallback is a
// transport with the proxy disabled rather than
// http.DefaultTransport itself: returning the default would
// silently honour the environment's HTTP_PROXY, which is not the
// direct connection the warning promises.
func BaseTransport() http.RoundTripper {
	s, err := Resolve()
	if err != nil {
		log.Printf("asagao: proxy setting ignored: %v", err)
		return directTransport()
	}
	if s.URL == "" {
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			return http.DefaultTransport
		}
		return tunedClone(base)
	}
	tr, err := s.Transport()
	if err != nil {
		log.Printf("asagao: proxy setting ignored: %v", err)
		return directTransport()
	}
	return tr
}

// directTransport returns a clone of http.DefaultTransport with
// proxying disabled, so requests go direct regardless of the
// environment's proxy variables.
func directTransport() http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	tr := tunedClone(base)
	tr.Proxy = nil
	return tr
}

// MaskURL returns raw with the password in its userinfo replaced,
// for use in logs and error messages. Usernames are kept: they are
// useful in diagnostics. An unparseable value is reported as such
// rather than echoed back.
func MaskURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid proxy URL>"
	}
	if u.User != nil {
		if _, hasPassword := u.User.Password(); hasPassword {
			u.User = url.UserPassword(u.User.Username(), "xxxxx")
		}
	}
	return u.String()
}

// validateURL checks that raw is an absolute proxy URL with a host
// and a supported scheme.
func validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return fmt.Errorf("proxycfg: invalid proxy URL %q", MaskURL(raw))
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return nil
	default:
		return fmt.Errorf("proxycfg: unsupported proxy scheme %q", u.Scheme)
	}
}

// envNoProxy returns the bypass list from the environment:
// NO_PROXY first, then no_proxy.
func envNoProxy() string {
	if v := os.Getenv("NO_PROXY"); v != "" {
		return v
	}
	return os.Getenv("no_proxy")
}

// configPath returns the config.toml location, following the same
// per-OS rule as appconfig.Path (see the package comment for why
// this is duplicated).
func configPath() (string, error) {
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
