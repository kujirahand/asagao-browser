package dom

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// MetaRefresh is a declarative navigation from the original HTML.
// An empty URL means to reload the page itself.
type MetaRefresh struct {
	Delay      time.Duration
	URL        string
	InNoscript bool
}

// parseMetaRefresh parses the HTML declarative refresh syntax. Compatibility
// forms include a bare URL, a comma separator, and fractional seconds
// (only the integral part is used).
func parseMetaRefresh(content string) (MetaRefresh, bool) {
	const ws = " \t\n\r\f"
	content = strings.TrimLeft(content, ws)
	i := 0
	for i < len(content) && content[i] >= '0' && content[i] <= '9' {
		i++
	}
	if i == 0 && (content == "" || content[0] != '.') {
		return MetaRefresh{}, false
	}
	var seconds uint64
	if i != 0 {
		n, err := strconv.ParseUint(content[:i], 10, 64)
		if err != nil || n > uint64(math.MaxInt64/int64(time.Second)) {
			return MetaRefresh{}, false
		}
		seconds = n
	}
	for i < len(content) && (content[i] == '.' || content[i] >= '0' && content[i] <= '9') {
		i++
	}
	rest := content[i:]
	if rest != "" && !strings.ContainsRune(ws+";,", rune(rest[0])) {
		return MetaRefresh{}, false
	}
	rest = strings.TrimLeft(rest, ws)
	if rest != "" && (rest[0] == ';' || rest[0] == ',') {
		rest = strings.TrimLeft(rest[1:], ws)
	}
	if len(rest) >= 3 && strings.EqualFold(rest[:3], "url") {
		if after := strings.TrimLeft(rest[3:], ws); strings.HasPrefix(after, "=") {
			rest = strings.TrimLeft(after[1:], ws)
		}
	}
	if rest != "" && (rest[0] == '\'' || rest[0] == '"') {
		quote := rest[0]
		rest = rest[1:]
		if end := strings.IndexByte(rest, quote); end >= 0 {
			rest = rest[:end]
		}
	}
	return MetaRefresh{Delay: time.Duration(seconds) * time.Second, URL: strings.Trim(rest, ws)}, true
}
