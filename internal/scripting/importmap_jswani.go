//go:build asagao_js

package scripting

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// importMap is the document's <script type="importmap"> table (Issue
// #440). Only the top-level "imports" object is honoured; "scopes" is
// ignored in this iteration, so a scoped override never applies.
type importMap struct {
	imports map[string]string
	// blocked holds keys whose value was null: the spec treats them
	// as "blocked", so resolving them is an error, not a fetch of the
	// document URL.
	blocked map[string]bool
	// keys is imports' keys, longest first, for prefix matching.
	keys []string
	// base resolves the mapped values (the document base URL).
	base *url.URL
}

// documentImportMap returns the map of the first <script
// type="importmap"> in doc whose JSON parses, or nil when there is none.
func documentImportMap(doc *dom.Document, base *url.URL) *importMap {
	if doc == nil {
		return nil
	}
	for _, sc := range doc.Scripts {
		if !strings.EqualFold(strings.TrimSpace(sc.Type), "importmap") {
			continue
		}
		if m, err := parseImportMap(sc.Text, base); err == nil {
			return m
		}
	}
	return nil
}

// parseImportMap parses the JSON text of an import map.
func parseImportMap(text string, base *url.URL) (*importMap, error) {
	var raw struct {
		Imports map[string]json.RawMessage `json:"imports"`
	}
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, err
	}
	m := &importMap{imports: map[string]string{}, blocked: map[string]bool{}, base: base}
	for k, v := range raw.Imports {
		if string(v) == "null" {
			m.blocked[k] = true
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			// A non-string value invalidates only its own entry
			// (the spec ignores it with a warning), not the whole map.
			continue
		}
		m.imports[k] = s
	}
	for k := range m.imports {
		m.keys = append(m.keys, k)
	}
	sort.Slice(m.keys, func(i, j int) bool {
		if len(m.keys[i]) != len(m.keys[j]) {
			return len(m.keys[i]) > len(m.keys[j])
		}
		return m.keys[i] < m.keys[j]
	})
	return m, nil
}

// resolve maps a bare specifier to an absolute URL: an exact key wins,
// otherwise the longest key ending in "/" that prefixes spec has that
// prefix replaced by its value. The value is resolved against the
// document base URL. A nil map has no entries.
func (m *importMap) resolve(spec string) (*url.URL, error) {
	if m == nil {
		return nil, fmt.Errorf("cannot resolve bare specifier %q: the page has no import map", spec)
	}
	if m.blocked[spec] {
		return nil, fmt.Errorf("cannot resolve bare specifier %q: blocked by the import map (null entry)", spec)
	}
	target, ok := m.imports[spec]
	if !ok {
		for _, k := range m.keys {
			if strings.HasSuffix(k, "/") && strings.HasPrefix(spec, k) {
				target = m.imports[k] + spec[len(k):]
				ok = true
				break
			}
		}
	}
	if !ok {
		return nil, fmt.Errorf("cannot resolve bare specifier %q: not in the import map", spec)
	}
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil {
		return nil, fmt.Errorf("import map entry for %q: %v", spec, err)
	}
	if m.base != nil {
		u = m.base.ResolveReference(u)
	}
	if !u.IsAbs() {
		return nil, fmt.Errorf("import map entry for %q (%q) is not an absolute URL", spec, target)
	}
	return u, nil
}
