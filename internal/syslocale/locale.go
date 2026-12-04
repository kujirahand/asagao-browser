// Package syslocale determines the system language as a BCP 47 style tag.
// It is used to pick per-language default fonts.
package syslocale

import (
	"os"
	"strings"
)

// Normalize converts a locale string such as "ja_JP.UTF-8" or "zh_TW.Big5"
// into a BCP 47 style tag ("ja-JP", "zh-Hant-TW"). The codeset (after ".") and
// modifier (after "@") are dropped. Chinese gets a script subtag: zh-CN, zh-SG
// and zh-MY become zh-Hans-*, zh-TW, zh-HK and zh-MO become zh-Hant-*, and a
// bare zh becomes zh-Hans. Long names such as "japanese" are aliased. Any
// malformed subtag makes the whole input unparsable. It returns "" for
// empty, "C", "POSIX" and unparsable input (unknown).
func Normalize(locale string) string {
	s := strings.TrimSpace(locale)
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "_", "-")
	if s == "" || strings.EqualFold(s, "c") || strings.EqualFold(s, "posix") {
		return ""
	}
	parts := strings.Split(s, "-")
	lang := strings.ToLower(parts[0])
	if alias, ok := localeAliases[lang]; ok {
		lang = alias
	}
	if len(lang) < 2 || len(lang) > 3 || !isAlpha(lang) {
		return ""
	}
	script, region := "", ""
	for _, p := range parts[1:] {
		switch {
		case script == "" && region == "" && len(p) == 4 && isAlpha(p):
			script = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		case region == "" && len(p) == 2 && isAlpha(p):
			region = strings.ToUpper(p)
		case region == "" && len(p) == 3 && isDigit(p):
			region = p
		case isVariant(p):
			// A variant (e.g. "1901" in de-1901) ends the part we model;
			// it does not change the language, script or region.
		default:
			return ""
		}
	}
	if lang == "zh" && script == "" {
		switch region {
		case "TW", "HK", "MO":
			script = "Hant"
		default:
			script = "Hans"
		}
	}
	tag := lang
	if script != "" {
		tag += "-" + script
	}
	if region != "" {
		tag += "-" + region
	}
	return tag
}

// Key returns the default-table lookup key for a normalized tag: the language
// ("ja-JP" -> "ja", "en-US" -> "en"), plus the script for Chinese
// ("zh-Hant-HK" -> "zh-Hant"). A language absent from the table is the
// caller's to treat as "*". An unknown (empty) tag yields "".
// Callers wanting prefix fallback can drop trailing subtags from the key.
func Key(tag string) string {
	parts := strings.Split(tag, "-")
	if parts[0] == "" {
		return ""
	}
	if parts[0] == "zh" && len(parts) > 1 && len(parts[1]) == 4 {
		return parts[0] + "-" + parts[1]
	}
	return parts[0]
}

// Detect returns the normalized language tag, or "" if unknown. Priority:
// explicit (if non-empty), then LC_ALL, LC_CTYPE, LANG (C/POSIX are skipped as
// unknown), then the OS API.
func Detect(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return Normalize(explicit)
	}
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if tag := Normalize(os.Getenv(name)); tag != "" {
			return tag
		}
	}
	return Normalize(osLocale())
}

// localeAliases maps long locale names used by some systems (glibc locale
// names such as "japanese") to their language subtag.
var localeAliases = map[string]string{
	"japanese": "ja",
	"english":  "en",
}

// isVariant reports whether p is a BCP 47 variant subtag: 5-8 alphanumeric
// characters, or a digit followed by 3 alphanumeric characters.
func isVariant(p string) bool {
	if len(p) >= 5 && len(p) <= 8 {
		return isAlnum(p)
	}
	if len(p) == 4 && p[0] >= '0' && p[0] <= '9' {
		return isAlnum(p)
	}
	return false
}

func isAlnum(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return len(s) > 0
}

func isAlpha(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

func isDigit(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// firstDefaultsElement extracts the first element from the output of
// `defaults read -g AppleLanguages` (a plist-style array) or a bare value such
// as ja_JP from AppleLocale.
func firstDefaultsElement(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.Trim(strings.TrimSpace(line), "(),;")
		line = strings.Trim(strings.TrimSpace(line), "\"")
		if line != "" {
			return line
		}
	}
	return ""
}
