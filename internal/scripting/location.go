package scripting

import (
	"net/url"
	"strings"
)

// locationParts holds the read-only attributes of a Location object
// (window.location / document.location), as the URL Standard serializes
// them. It is pure Go so it can be tested without the asagao_js tag.
type locationParts struct {
	Href, Protocol, Host, Hostname, Port, Pathname, Search, Hash, Origin string
}

// defaultPorts are the special schemes whose default port is omitted from
// host and port.
var defaultPorts = map[string]string{
	"http": "80", "https": "443", "ws": "80", "wss": "443", "ftp": "21",
}

// newLocationParts computes the Location attributes of u. A nil u (a
// document without a URL) is about:blank.
func newLocationParts(u *url.URL) locationParts {
	if u == nil {
		u = &url.URL{Scheme: "about", Opaque: "blank"}
	}
	scheme := strings.ToLower(u.Scheme)
	var p locationParts
	p.Protocol = scheme + ":"
	if u.RawQuery != "" {
		p.Search = "?" + u.RawQuery
	}
	if u.Fragment != "" {
		p.Hash = "#" + u.EscapedFragment()
	}
	if u.Opaque != "" {
		// Non-hierarchical URL such as about:blank or mailto:x.
		p.Pathname = u.Opaque
		p.Origin = "null"
		p.Href = p.Protocol + p.Pathname + p.Search + p.Hash
		return p
	}
	hostname := strings.ToLower(u.Hostname())
	if strings.Contains(hostname, ":") {
		hostname = "[" + hostname + "]" // IPv6 literal keeps its brackets
	}
	port := u.Port()
	if port == defaultPorts[scheme] {
		port = ""
	}
	p.Hostname = hostname
	p.Port = port
	p.Host = hostname
	if port != "" {
		p.Host += ":" + port
	}
	p.Pathname = u.EscapedPath()
	_, special := defaultPorts[scheme]
	if p.Pathname == "" && (special || scheme == "file") {
		p.Pathname = "/"
	}
	if special {
		p.Origin = p.Protocol + "//" + p.Host
	} else {
		// file: and other schemes have an opaque origin.
		p.Origin = "null"
	}
	auth := ""
	if u.User != nil {
		auth = u.User.String() + "@"
	}
	p.Href = p.Protocol + "//" + auth + p.Host + p.Pathname + p.Search + p.Hash
	return p
}

// storageOrigin is the webstorage bucket key for u. Pages with a
// tuple origin share one bucket per origin. file: pages share a
// single bucket (browsers give every file an opaque origin of its
// own, but a local browser is friendlier with one), and a page with
// no URL is about:blank. Any other opaque origin is keyed by scheme
// so unrelated pages do not share data by accident.
func storageOrigin(u *url.URL) string {
	if u == nil {
		return "about:blank"
	}
	if origin := newLocationParts(u).Origin; origin != "null" {
		return origin
	}
	if strings.EqualFold(u.Scheme, "file") {
		return "file://"
	}
	if strings.EqualFold(u.Scheme, "about") {
		return u.String()
	}
	return "opaque:" + strings.ToLower(u.Scheme)
}
