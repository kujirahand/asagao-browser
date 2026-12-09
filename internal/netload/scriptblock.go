package netload

import (
	"net/url"
	"strings"
)

// defaultBlockedScriptDomains is the built-in block list for
// Issue #627 item 6: a deliberately small set of domains widely
// known as measurement or advertising endpoints. Generic CDNs and
// hosting domains are intentionally absent: they also serve page
// libraries and content, so blocking them would break pages. The
// list only takes effect when the user opts in (see
// NewScriptBlocker); nothing is blocked by default.
var defaultBlockedScriptDomains = []string{
	"google-analytics.com",
	"googletagmanager.com",
	"doubleclick.net",
	"googlesyndication.com",
	"facebook.net",
	"analytics.twitter.com",
	"scorecardresearch.com",
	"hotjar.com",
	"clarity.ms",
	"amazon-adsystem.com",
	"bat.bing.com",
}

// ScriptBlocker decides whether the fetch of an external script is
// skipped because its host is on the block list. Only <script src>
// fetches are ever blocked; images, stylesheets and every other
// resource kind always pass. A ScriptBlocker is immutable after
// construction and is therefore safe for concurrent use.
type ScriptBlocker struct {
	domains map[string]struct{}
}

// NewScriptBlocker builds a ScriptBlocker. useDefaults enables the
// built-in list (defaultBlockedScriptDomains); extra holds
// user-configured domains, which are in effect whenever at least
// one valid entry is given. It returns nil when nothing is enabled,
// so a nil blocker (the default everywhere) blocks nothing and the
// load behaves exactly as before.
func NewScriptBlocker(useDefaults bool, extra []string) *ScriptBlocker {
	domains := make(map[string]struct{})
	if useDefaults {
		for _, domain := range defaultBlockedScriptDomains {
			domains[domain] = struct{}{}
		}
	}
	for _, domain := range extra {
		if domain = normalizeBlockedDomain(domain); domain != "" {
			domains[domain] = struct{}{}
		}
	}
	if len(domains) == 0 {
		return nil
	}
	return &ScriptBlocker{domains: domains}
}

// Blocks reports whether rawurl is an http(s) URL whose host
// matches a blocked domain: the host (lowercased, without a port)
// must equal a list entry or be a subdomain of one. Anything else —
// a nil blocker, an unparsable URL, a non-http(s) scheme, a host
// that merely ends with the same letters — does not match.
func (b *ScriptBlocker) Blocks(rawurl string) bool {
	if b == nil || len(b.domains) == 0 {
		return false
	}
	u, err := url.Parse(rawurl)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	for domain := range b.domains {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// normalizeBlockedDomain cleans one user-configured domain entry:
// surrounding spaces and a trailing dot are dropped and the entry
// is lowercased. An entry that cannot be a bare host name (empty,
// or carrying a scheme, path, port or userinfo) is rejected and
// reported as "" so a configuration typo cannot widen the match.
func normalizeBlockedDomain(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	domain = strings.TrimSuffix(domain, ".")
	if domain == "" ||
		strings.ContainsAny(domain, "/:@[]") ||
		strings.Contains(domain, "..") ||
		strings.HasPrefix(domain, ".") {
		return ""
	}
	return domain
}
