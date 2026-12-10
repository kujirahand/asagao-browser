package css

import "strings"

// vendorPrefixes are the vendor prefixes of properties and
// pseudo-elements (Issue #721).
var vendorPrefixes = []string{"-webkit-", "-moz-", "-ms-", "-o-"}

// isVendorPrefixed reports whether a lower-case name starts with a
// vendor prefix.
func isVendorPrefixed(name string) bool {
	for _, p := range vendorPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// vendorPropAliases maps prefixed properties whose standard name is not
// simply the unprefixed one.
var vendorPropAliases = map[string]string{
	"-webkit-column-break-after":  "break-after",
	"-webkit-column-break-before": "break-before",
	"-webkit-column-break-inside": "break-inside",
}

// normalizeVendorProp maps a vendor-prefixed property to its supported
// standard name. Unprefixed names are returned as they are. A prefixed
// name with no supported standard counterpart returns ("", false) and
// is ignored silently.
func normalizeVendorProp(prop string) (string, bool) {
	if !isVendorPrefixed(prop) {
		return prop, true
	}
	if std, ok := vendorPropAliases[prop]; ok {
		return std, true
	}
	for _, p := range vendorPrefixes {
		if rest, ok := strings.CutPrefix(prop, p); ok {
			if after, ok := strings.CutPrefix(rest, "column-break-"); ok {
				rest = "break-" + after
			}
			if _, ok := supported[rest]; ok {
				return rest, true
			}
			break
		}
	}
	return "", false
}

// vendorPseudoAliases maps vendor pseudo-elements to their standard name.
var vendorPseudoAliases = map[string]string{
	"-moz-selection": "selection",
}

// normalizePseudoElem replaces a vendor pseudo-element by its standard
// name when it has one.
func normalizePseudoElem(name string) string {
	if std, ok := vendorPseudoAliases[name]; ok {
		return std
	}
	return name
}
