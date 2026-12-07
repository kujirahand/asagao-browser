package scripting

import (
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/syslocale"
)

// ResolveLanguages returns the language preference list for the given
// explicit language (a config.toml [locale] language value, or ""). The
// primary tag comes from syslocale.Detect, so an explicit value beats
// the environment and the OS. The list is the primary tag, its base
// language when the tag has a region or script ("ja-JP" -> "ja"), and
// then "en-US" and "en" as fallbacks, deduplicated: a bare "en" still
// gains "en-US" behind it, and "en-US" gains "en". An unresolvable
// primary tag yields ["en-US", "en"] (Issue #458).
func ResolveLanguages(explicit string) []string {
	primary := syslocale.Detect(explicit)
	if primary == "" {
		return []string{"en-US", "en"}
	}
	base := primary
	if i := strings.IndexByte(primary, '-'); i > 0 {
		base = primary[:i]
	}
	cand := []string{primary, base, "en-US", "en"}
	var out []string
	seen := map[string]bool{}
	for _, l := range cand {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}

// DefaultLanguages is ResolveLanguages with no explicit language.
func DefaultLanguages() []string { return ResolveLanguages("") }

// AcceptLanguageHeader formats langs as an Accept-Language value: the
// first tag as is, the rest with q=0.9, 0.8, ... falling by 0.1 (never
// below 0.1), e.g. "ja,en-US;q=0.9,en;q=0.8".
func AcceptLanguageHeader(langs []string) string {
	var b strings.Builder
	for i, l := range langs {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(l)
		if i > 0 {
			q := 10 - i
			if q < 1 {
				q = 1
			}
			b.WriteString(";q=0." + strconv.Itoa(q))
		}
	}
	return b.String()
}

// ResolveAcceptLanguage returns explicit (an already formatted header
// value) when it is non-empty, and the header for DefaultLanguages
// otherwise, mirroring ResolveUserAgent.
func ResolveAcceptLanguage(explicit string) string {
	if explicit != "" {
		return explicit
	}
	return AcceptLanguageHeader(DefaultLanguages())
}
