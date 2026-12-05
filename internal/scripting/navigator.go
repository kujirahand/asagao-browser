package scripting

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/locale"
)

// DefaultUserAgent is the User-Agent string shared by HTTP requests and
// navigator.userAgent.
const DefaultUserAgent = "Mozilla/5.0 (compatible; asagao-browser/0.1; +https://github.com/kujirahand/asagao-browser)"

// MaxUserAgentBytes bounds a configured User-Agent. Real browser UA
// strings are a few hundred bytes; the bound keeps a configuration
// mistake from turning into an oversized header on every request.
const MaxUserAgentBytes = 1024

// ValidateUserAgent checks a User-Agent configured by the user (Issue
// #393). An empty string is valid and means "not configured" (the
// caller resolves it to DefaultUserAgent). Control characters — CR and
// LF above all — are rejected so a configured value can never inject
// extra headers, non-ASCII data is rejected because a UA is an ASCII
// token string in practice, and a value of only spaces counts as a
// configuration mistake rather than as "unset".
func ValidateUserAgent(ua string) error {
	if ua == "" {
		return nil
	}
	if len(ua) > MaxUserAgentBytes {
		return fmt.Errorf("user agent exceeds %d bytes", MaxUserAgentBytes)
	}
	hasNonSpace := false
	for i := 0; i < len(ua); i++ {
		b := ua[i]
		if b < 0x20 || b == 0x7f {
			return fmt.Errorf("user agent contains a control character at byte %d", i)
		}
		if b > 0x7e {
			return fmt.Errorf("user agent contains non-ASCII data at byte %d", i)
		}
		if b != ' ' {
			hasNonSpace = true
		}
	}
	if !hasNonSpace {
		return fmt.Errorf("user agent must not consist only of spaces")
	}
	return nil
}

// ResolveUserAgent returns ua when it names a configured User-Agent
// and DefaultUserAgent otherwise. It assumes ua has passed
// ValidateUserAgent.
func ResolveUserAgent(ua string) string {
	if ua == "" {
		return DefaultUserAgent
	}
	return ua
}

// navigatorInfo holds the static values exposed on the JS navigator object.
// It is pure Go so its helpers can be tested without the asagao_js tag.
type navigatorInfo struct {
	UserAgent           string
	AppName             string
	AppCodeName         string
	AppVersion          string
	Product             string
	ProductSub          string
	Vendor              string
	VendorSub           string
	Platform            string
	Language            string
	Languages           []string
	OnLine              bool
	CookieEnabled       bool
	HardwareConcurrency int
	MaxTouchPoints      int
	Webdriver           bool
}

func newNavigatorInfo() navigatorInfo {
	langs := detectLanguages(os.Getenv, locale.DisplayLanguage)
	cpus := runtime.NumCPU()
	if cpus < 1 {
		cpus = 1
	}
	return navigatorInfo{
		UserAgent:           DefaultUserAgent,
		AppName:             "Netscape",
		AppCodeName:         "Mozilla",
		AppVersion:          strings.TrimPrefix(DefaultUserAgent, "Mozilla/"),
		Product:             "Gecko",
		ProductSub:          "20030107",
		Vendor:              "",
		VendorSub:           "",
		Platform:            navigatorPlatform(runtime.GOOS, runtime.GOARCH),
		Language:            langs[0],
		Languages:           langs,
		OnLine:              true,
		CookieEnabled:       true,
		HardwareConcurrency: cpus,
		MaxTouchPoints:      0,
		Webdriver:           false,
	}
}

func navigatorPlatform(goos, goarch string) string {
	switch goos {
	case "darwin":
		return "MacIntel"
	case "windows":
		return "Win32"
	case "linux":
		switch goarch {
		case "amd64":
			return "Linux x86_64"
		case "arm64":
			return "Linux aarch64"
		case "386":
			return "Linux i686"
		default:
			return "Linux " + goarch
		}
	default:
		if goarch == "" {
			return goos
		}
		return goos + " " + goarch
	}
}

// detectLanguages converts POSIX locale variables (LC_ALL, LC_MESSAGES,
// LANG) into a BCP 47 language list such as ["ja-JP", "ja"]. It falls back
// to the native display language if available, then to ["en-US", "en"].
func detectLanguages(getenv func(string) string, displayLanguage func() string) []string {
	var raw string
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			raw = v
			break
		}
	}
	tag := parseLocaleTag(raw)
	if tag == "" {
		tag = displayLanguage()
	}
	if tag == "" {
		return []string{"en-US", "en"}
	}
	if i := strings.IndexByte(tag, '-'); i > 0 {
		return []string{tag, tag[:i]}
	}
	return []string{tag}
}

func parseLocaleTag(raw string) string {
	if raw == "" {
		return ""
	}
	if i := strings.IndexAny(raw, ".@"); i >= 0 {
		raw = raw[:i]
	}
	raw = strings.TrimSpace(raw)
	upper := strings.ToUpper(raw)
	if raw == "" || upper == "C" || upper == "POSIX" {
		return ""
	}
	parts := strings.Split(strings.ReplaceAll(raw, "_", "-"), "-")
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	parts[0] = strings.ToLower(parts[0])
	if len(parts) >= 2 && len(parts[1]) == 2 {
		parts[1] = strings.ToUpper(parts[1])
	}
	return strings.Join(parts, "-")
}
