// Package privnet implements the browser's Private Network Access
// guard (Issue #251): a page served from a public (internet) origin
// must not reach private, loopback or link-local destinations, which
// stops a malicious page from probing the user's development servers,
// router or NAS. Pages that are themselves local (a private origin, or
// a file: document the user opened directly) keep full access, and the
// user can punch individual holes through the [security]
// allow_private_network list in config.toml.
//
// The destination is classified by the IPs its hostname resolves to,
// not by the hostname string, so a public name that resolves to a
// private address (DNS rebinding) is blocked as well. Callers are
// expected to Check every request, including every redirect hop.
//
// This package is deliberately self-contained (it does not import
// internal/appconfig): both internal/netload and internal/scripting
// may import it, and appconfig imports scripting, so going through
// appconfig would create an import cycle. The config path rule
// therefore duplicates appconfig.Path, the same approach
// internal/proxycfg takes.
package privnet

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

// LookupFunc resolves a hostname to IP addresses. It can be replaced in tests.
type LookupFunc func(ctx context.Context, host string) ([]net.IP, error)

// Policy controls access from public origins to private network destinations.
type Policy struct {
	// Allow contains destination host, host:port, IP, IP:port, or CIDR entries
	// that are permitted even when the document origin is public.
	Allow []string

	// Lookup resolves hostnames. A nil Lookup uses net.DefaultResolver.
	Lookup LookupFunc
}

// IsPrivateIP reports whether ip is a loopback, private, link-local, multicast
// link-local, or unspecified address.
func IsPrivateIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified()
}

// Check permits or blocks a request from doc to target according to p.
func (p *Policy) Check(doc, target *url.URL) error {
	if target == nil || !networkScheme(target.Scheme) {
		return nil
	}

	targetIPs := p.resolve(target)
	if !hasPrivateIP(targetIPs) {
		return nil
	}
	if p.documentIsLocal(doc) || p.allowed(target, targetIPs) {
		return nil
	}

	return fmt.Errorf(
		"privnet: private network access blocked: %s -> %s",
		urlHost(doc),
		urlHost(target),
	)
}

func (p *Policy) documentIsLocal(doc *url.URL) bool {
	if doc == nil {
		return false
	}
	switch strings.ToLower(doc.Scheme) {
	case "file", "data", "about":
		return true
	}
	// The document is local only when every address it resolves to
	// is private. A name that resolves to a mix of public and private
	// addresses (an attacker-controlled name can do exactly that)
	// must not promote the document to local status: the page may
	// well have been served from the public address.
	return allPrivateIPs(p.resolve(doc))
}

func allPrivateIPs(ips []net.IP) bool {
	if len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if !IsPrivateIP(ip) {
			return false
		}
	}
	return true
}

func (p *Policy) resolve(u *url.URL) []net.IP {
	if u == nil {
		return nil
	}

	host := normalizeHost(u.Hostname())
	if host == "" {
		return nil
	}
	if isLocalhost(host) {
		return []net.IP{net.IPv4(127, 0, 0, 1)}
	}
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}
	}

	lookup := p.Lookup
	if lookup == nil {
		lookup = func(ctx context.Context, name string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", name)
		}
	}
	ips, err := lookup(context.Background(), host)
	if err != nil {
		return nil
	}
	return ips
}

func (p *Policy) allowed(target *url.URL, targetIPs []net.IP) bool {
	targetHost := normalizeHost(target.Hostname())
	targetPort := effectivePort(target)

	for _, raw := range p.Allow {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(entry); err == nil {
			for _, ip := range targetIPs {
				if network.Contains(ip) {
					return true
				}
			}
			continue
		}

		host, port, hasPort := allowHostPort(entry)
		if host == "" {
			continue
		}
		if hasPort && port != targetPort {
			continue
		}

		if strings.EqualFold(normalizeHost(host), targetHost) {
			return true
		}
		if entryIP := net.ParseIP(normalizeHost(host)); entryIP != nil {
			for _, targetIP := range targetIPs {
				if entryIP.Equal(targetIP) {
					return true
				}
			}
		}
	}
	return false
}

func allowHostPort(entry string) (host, port string, hasPort bool) {
	host, port, err := net.SplitHostPort(entry)
	if err == nil {
		return host, port, true
	}
	return entry, "", false
}

func effectivePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "wss":
		return "443"
	default:
		return "80"
	}
}

func networkScheme(scheme string) bool {
	switch strings.ToLower(scheme) {
	case "http", "https", "ws", "wss":
		return true
	default:
		return false
	}
}

func hasPrivateIP(ips []net.IP) bool {
	for _, ip := range ips {
		if IsPrivateIP(ip) {
			return true
		}
	}
	return false
}

func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func isLocalhost(host string) bool {
	host = normalizeHost(host)
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

func urlHost(u *url.URL) string {
	if u == nil {
		return "unknown"
	}
	if u.Host != "" {
		return u.Host
	}
	if u.Scheme != "" {
		return u.Scheme + ":"
	}
	return "unknown"
}

var (
	defaultOnce   sync.Once
	defaultPolicy *Policy
)

// DefaultPolicy returns the process-wide policy loaded once from config.toml.
func DefaultPolicy() *Policy {
	defaultOnce.Do(func() {
		var allow []string
		path, err := configPath()
		if err == nil {
			allow, err = LoadAllowList(path)
		}
		if err != nil {
			// A broken explicit setting must not widen access: fall
			// back to an empty allowlist (fail closed).
			log.Printf("asagao: private-network allowlist ignored: %v", err)
			allow = nil
		}
		defaultPolicy = &Policy{Allow: allow}
	})
	return defaultPolicy
}

// Check applies the process-wide default private network policy.
func Check(doc, target *url.URL) error {
	return DefaultPolicy().Check(doc, target)
}

// LoadAllowList loads [security] allow_private_network from a TOML file.
// A missing file or missing key returns an empty allowlist and nil error.
func LoadAllowList(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var config struct {
		Security struct {
			AllowPrivateNetwork []string `toml:"allow_private_network"`
		} `toml:"security"`
	}
	if _, err := toml.Decode(string(data), &config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// As documented, one entry that cannot be parsed invalidates the
	// whole list: DefaultPolicy drops it (fail closed) instead of
	// silently keeping the remaining entries.
	for _, entry := range config.Security.AllowPrivateNetwork {
		if err := validateAllowEntry(entry); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return config.Security.AllowPrivateNetwork, nil
}

// validateAllowEntry reports whether entry is a well-formed allowlist
// item: a CIDR range, an IP or hostname, or a host:port pair whose
// port is numeric.
func validateAllowEntry(raw string) error {
	entry := strings.TrimSpace(raw)
	if entry == "" {
		return fmt.Errorf("allow_private_network: empty entry")
	}
	if _, _, err := net.ParseCIDR(entry); err == nil {
		return nil
	}
	host := entry
	if h, port, err := net.SplitHostPort(entry); err == nil {
		if !validPort(port) {
			return fmt.Errorf("allow_private_network: invalid port in %q", raw)
		}
		host = h
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	if !validHostname(host) {
		return fmt.Errorf("allow_private_network: invalid entry %q", raw)
	}
	return nil
}

func validPort(port string) bool {
	if port == "" {
		return false
	}
	n := 0
	for _, c := range port {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
		if n > 65535 {
			return false
		}
	}
	return n > 0
}

func validHostname(host string) bool {
	host = normalizeHost(host)
	if host == "" || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// configPath returns the config.toml location, following the same
// per-OS rule as appconfig.Path (see the package comment for why this
// is duplicated).
func configPath() (string, error) {
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "asagao-browser", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "asagao-browser", "config.toml"), nil
}
