// Package fontdefaults holds the per-OS, per-language default font table
// (defaults.json, embedded) and resolves it to generic-family assignments.
// It depends only on the standard library.
package fontdefaults

import (
	"bytes"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed defaults.json
var embedded []byte

const maxDownloadSize = 64 << 20

// genericKeys are the CSS generic family names a mapping may define.
var genericKeys = []string{
	"cursive", "default", "fantasy", "monospace", "sans-serif", "serif",
	"system-ui", "ui-monospace", "ui-rounded", "ui-sans-serif", "ui-serif",
}

// GenericKeys returns the allowed generic family names, sorted.
func GenericKeys() []string {
	return append([]string(nil), genericKeys...)
}

func isGeneric(key string) bool {
	for _, k := range genericKeys {
		if k == key {
			return true
		}
	}
	return false
}

// File is one file of a downloadable zip package.
type File struct {
	SHA256 string `json:"sha256"`
}

// Download describes where a font package can be fetched from.
type Download struct {
	URL    string          `json:"url"`
	SHA256 string          `json:"sha256"`
	Size   int64           `json:"size"`
	Format string          `json:"format"`
	Files  map[string]File `json:"files"`
}

// Package is a font package referenced by fallbackFonts.
type Package struct {
	Families    map[string]string `json:"families"`
	License     string            `json:"license"`
	LicenseFile string            `json:"licenseFile"`
	Homepage    string            `json:"homepage"`
	Download    *Download         `json:"download"`
}

// Table is a parsed and validated defaults table.
type Table struct {
	Version       int                                       `json:"version"`
	Profiles      map[string]map[string]map[string][]string `json:"profiles"`
	FallbackFonts map[string][]string                       `json:"fallbackFonts"`
	Packages      map[string]Package                        `json:"packages"`
}

// Source is the environment a Resolve call runs for.
type Source struct {
	GOOS         string
	Lang         string            // normalized tag ("ja-JP", "zh-Hant-HK"); "" is unknown
	ExplicitLang bool              // whether Lang was set explicitly in config.toml
	User         map[string]string // config.toml [fonts] (may be nil)
}

// Choice records the family picked for one generic name.
type Choice struct {
	Generic, Family, From string // From: config|os+lang|lang|os|global|fallback
}

var (
	embeddedOnce  sync.Once
	embeddedTable *Table
	embeddedErr   error
)

// Embedded parses the embedded defaults.json on first use.
func Embedded() (*Table, error) {
	embeddedOnce.Do(func() { embeddedTable, embeddedErr = Parse(embedded) })
	return embeddedTable, embeddedErr
}

// Parse decodes and validates a defaults table. Unknown fields are
// rejected so a misspelled key in defaults.json cannot pass silently.
func Parse(data []byte) (*Table, error) {
	var t Table
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("fontdefaults: %w", err)
	}
	if dec.More() {
		return nil, fmt.Errorf("fontdefaults: trailing data after the table")
	}
	if err := t.validate(); err != nil {
		return nil, fmt.Errorf("fontdefaults: %w", err)
	}
	return &t, nil
}

func validLangKey(k string) bool {
	if k == "*" {
		return true
	}
	lang, script, hasScript := strings.Cut(k, "-")
	if len(lang) < 2 || len(lang) > 3 {
		return false
	}
	for _, r := range lang {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	if !hasScript {
		return true
	}
	if len(script) != 4 || script[0] < 'A' || script[0] > 'Z' {
		return false
	}
	for _, r := range script[1:] {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

func validSHA256(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (t *Table) validate() error {
	if t.Version != 1 {
		return fmt.Errorf("unsupported version %d", t.Version)
	}
	// OS keys are not validated so that new GOOS values can be added.
	for _, osKey := range sortedKeys(t.Profiles) {
		langs := t.Profiles[osKey]
		for _, lang := range sortedKeys(langs) {
			if !validLangKey(lang) {
				return fmt.Errorf("profiles[%q]: invalid language key %q", osKey, lang)
			}
			for _, generic := range sortedKeys(langs[lang]) {
				where := fmt.Sprintf("profiles[%q][%q][%q]", osKey, lang, generic)
				if !isGeneric(generic) {
					return fmt.Errorf("%s: unknown generic family", where)
				}
				if err := validNames(langs[lang][generic]); err != nil {
					return fmt.Errorf("%s: %w", where, err)
				}
			}
		}
	}
	if _, ok := t.Profiles["*"]["*"]; !ok {
		return fmt.Errorf(`profiles["*"]["*"] is required`)
	}
	for _, lang := range sortedKeys(t.FallbackFonts) {
		if !validLangKey(lang) {
			return fmt.Errorf("fallbackFonts: invalid language key %q", lang)
		}
		for _, id := range t.FallbackFonts[lang] {
			if _, ok := t.Packages[id]; !ok {
				return fmt.Errorf("fallbackFonts[%q]: unknown package %q", lang, id)
			}
		}
	}
	for _, id := range sortedKeys(t.Packages) {
		pkg := t.Packages[id]
		for generic := range pkg.Families {
			if !isGeneric(generic) {
				return fmt.Errorf("packages[%q].families: unknown generic family %q", id, generic)
			}
		}
		if pkg.Download != nil {
			if err := pkg.Download.validate(); err != nil {
				return fmt.Errorf("packages[%q].download: %w", id, err)
			}
		}
	}
	return nil
}

func validNames(names []string) error {
	if len(names) == 0 {
		return fmt.Errorf("empty candidate list")
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("blank font name")
		}
		// Family lookup trims and lower-cases, so duplicates are judged
		// on the normalized name ("Arial" and " arial " are one family).
		key := strings.ToLower(strings.TrimSpace(name))
		if seen[key] {
			return fmt.Errorf("duplicate font name %q", name)
		}
		seen[key] = true
	}
	return nil
}

func (d *Download) validate() error {
	if !strings.HasPrefix(d.URL, "https://") {
		return fmt.Errorf("url must start with https://")
	}
	if !validSHA256(d.SHA256) {
		return fmt.Errorf("sha256 must be 64 hex digits")
	}
	if d.Size < 1 || d.Size > maxDownloadSize {
		return fmt.Errorf("size %d out of range 1..%d", d.Size, maxDownloadSize)
	}
	switch d.Format {
	case "file":
	case "zip":
		for _, name := range sortedKeys(d.Files) {
			if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
				return fmt.Errorf("files key %q must be a plain file name", name)
			}
			if !validSHA256(d.Files[name].SHA256) {
				return fmt.Errorf("files[%q]: sha256 must be 64 hex digits", name)
			}
		}
	default:
		return fmt.Errorf("format %q must be file or zip", d.Format)
	}
	return nil
}

// langKeys returns the keys to try for a normalized tag, dropping trailing
// subtags one at a time ("zh-Hant-HK" -> zh-Hant-HK, zh-Hant, zh).
func langKeys(lang string) []string {
	var keys []string
	for lang != "" {
		keys = append(keys, lang)
		i := strings.LastIndex(lang, "-")
		if i < 0 {
			break
		}
		lang = lang[:i]
	}
	return keys
}

// FallbackPackageIDs returns the fallback package IDs for a normalized
// language tag, most specific first (langKeys order, ending at "*"),
// duplicates removed.
func (t *Table) FallbackPackageIDs(lang string) []string {
	keys := append(langKeys(lang), "*")
	var ids []string
	seen := make(map[string]bool)
	for _, k := range keys {
		for _, id := range t.FallbackFonts[k] {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// step is one level of the lookup order.
type step struct {
	from  string
	label string // language part of the diagnostic ("ja", "*")
	table map[string][]string
}

// profile returns the first profile of os matching one of keys.
func (t *Table) profile(os string, keys []string) (string, map[string][]string) {
	for _, k := range keys {
		if tbl, ok := t.Profiles[os][k]; ok {
			return k, tbl
		}
	}
	return "", nil
}

// Resolve picks a family for every allowed generic name. has reports whether a
// family is installed. It returns the assignments, how each was chosen (sorted
// by generic name), and diagnostics for the user.
func (t *Table) Resolve(src Source, has func(string) bool) (families map[string]string, choices []Choice, diags []string) {
	keys := langKeys(src.Lang)
	fallbackKeys := append(append([]string(nil), keys...), "*")

	// Lookup order, most specific first. A step's table may lack a generic.
	var steps []step
	if k, tbl := t.profile(src.GOOS, keys); tbl != nil {
		steps = append(steps, step{"os+lang", k, tbl})
	}
	if k, tbl := t.profile("*", keys); tbl != nil {
		steps = append(steps, step{"lang", k, tbl})
	}
	if tbl, ok := t.Profiles[src.GOOS]["*"]; ok {
		steps = append(steps, step{"os", "*", tbl})
	}
	if tbl, ok := t.Profiles["*"]["*"]; ok {
		steps = append(steps, step{"global", "*", tbl})
	}

	if src.ExplicitLang && len(keys) > 0 {
		known := false
		for _, langs := range t.Profiles {
			for _, k := range keys {
				if _, ok := langs[k]; ok {
					known = true
				}
			}
		}
		if !known {
			diags = append(diags, fmt.Sprintf("language %q has no font defaults; using %s defaults", keys[len(keys)-1], src.GOOS))
		}
	}

	families = make(map[string]string)
	for _, generic := range genericKeys {
		if name := strings.TrimSpace(src.User[generic]); name != "" {
			if has(name) {
				families[generic] = name
				choices = append(choices, Choice{generic, name, "config"})
				continue
			}
			diags = append(diags, fmt.Sprintf("font family %q is unavailable", name))
		}
		tried, found := false, false
		triedLabel := ""
		for _, st := range steps {
			cands := st.table[generic]
			if len(cands) == 0 {
				continue
			}
			if !tried {
				tried, triedLabel = true, st.label
			}
			if name := firstInstalled(cands, has); name != "" {
				families[generic] = name
				choices = append(choices, Choice{generic, name, st.from})
				found = true
				break
			}
			if name := t.fallbackFor(fallbackKeys, generic, has); name != "" {
				families[generic] = name
				choices = append(choices, Choice{generic, name, "fallback"})
				found = true
				break
			}
		}
		if tried && !found {
			diags = append(diags, fmt.Sprintf("no installed font for %s (%s/%s); using automatic selection", generic, src.GOOS, triedLabel))
		}
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].Generic < choices[j].Generic })
	return families, choices, diags
}

func firstInstalled(names []string, has func(string) bool) string {
	for _, name := range names {
		if strings.TrimSpace(name) != "" && has(name) {
			return name
		}
	}
	return ""
}

// fallbackFor returns the first installed family among the packages listed
// for the language, trying the keys most specific first and ending at "*".
// A key whose packages provide no installed family for generic does not
// stop the search; the next key is tried.
func (t *Table) fallbackFor(keys []string, generic string, has func(string) bool) string {
	for _, k := range keys {
		for _, id := range t.FallbackFonts[k] {
			if name := t.Packages[id].Families[generic]; name != "" && has(name) {
				return name
			}
		}
	}
	return ""
}
