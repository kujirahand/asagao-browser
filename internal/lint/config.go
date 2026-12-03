package lint

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// KnownCodes is every finding code a rule can name: the warning kinds
// of the engine plus the codes lint itself reports. A config naming
// anything else is rejected, so a typo cannot silently disable the
// rule it meant to set.
var KnownCodes = map[string]bool{
	"css-property": true, "css-value": true, "css-at-rule": true,
	"html-attribute": true, "remote-resource": true,
	"image-decode": true, "image-decode-budget": true, "missing-glyph": true,
	"html-parse": true, "layout": true, "load": true,
	"html-unclosed": true, "html-unmatched-end-tag": true,
	"html-table-structure": true, "html-doctype": true,
	"svg-parse": true, "svg-render": true, "svg-viewbox": true,
	"svg-script": true, "svg-text": true, "svg-size": true,
}

// Config is the rule configuration of a lint run, read from a JSON
// file (conventionally .asagaolint.json). Rules maps a finding code
// to "off", "warning" or "error": "off" drops the findings with that
// code, the others replace their severity. Strict makes warnings
// count as failures, like the -strict flag.
type Config struct {
	Strict bool              `json:"strict"`
	Rules  map[string]string `json:"rules"`
}

// LoadConfig reads and validates a config file. Unknown fields,
// unknown rule codes and unknown severities are errors.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	for code, sev := range c.Rules {
		if !KnownCodes[code] {
			return Config{}, fmt.Errorf("%s: unknown rule %q", path, code)
		}
		switch sev {
		case "off", SeverityWarning, SeverityError:
		default:
			return Config{}, fmt.Errorf("%s: rule %q: unknown severity %q (want off, warning or error)", path, code, sev)
		}
	}
	return c, nil
}

// Apply returns the findings with the rule configuration applied:
// findings whose code is "off" are dropped, the others get the
// configured severity. The input slice is not modified, and the order
// is kept.
func (c Config) Apply(fs []Finding) []Finding {
	if len(c.Rules) == 0 {
		return fs
	}
	out := make([]Finding, 0, len(fs))
	for _, f := range fs {
		sev, ok := c.Rules[f.Code]
		if !ok {
			out = append(out, f)
			continue
		}
		if sev == "off" {
			continue
		}
		f.Severity = sev
		out = append(out, f)
	}
	return out
}
