package css

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/filex"
)

// maxCSSFileSize caps the size of a linked stylesheet.
const maxCSSFileSize = 32 << 20

var urlScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// IsURL reports whether ref is a URL rather than a file path: it starts with
// "//" or with a scheme such as https:, data:, about: or blob:.
func IsURL(ref string) bool {
	return strings.HasPrefix(ref, "//") || urlScheme.MatchString(ref)
}

// Sheet is one resolved stylesheet: its text and the media attribute of
// the element that referenced it (empty means all media).
type Sheet struct {
	Text  string
	Media string
}

// SheetsOf wraps plain stylesheet texts as Sheets with no media
// restriction.
func SheetsOf(texts []string) []Sheet {
	out := make([]Sheet, len(texts))
	for i, t := range texts {
		out[i] = Sheet{Text: t}
	}
	return out
}

// ResolveSheets returns doc's stylesheets in document order, ready for
// ComputeStyles. Linked sheets are read from the local file system,
// relative paths resolved against baseDir. Unless allowExternal is set, a
// sheet must lie inside rootDir (see filex.ReadUnder); rootDir is the
// outermost document's directory, so a frame document may use sheets from
// anywhere in the same tree. Links that are URLs rather than file paths (see
// IsURL) are ignored. A local file that cannot be read is an error.
func ResolveSheets(doc *dom.Document, baseDir, rootDir string, allowExternal bool) ([]Sheet, error) {
	var out []Sheet
	for _, s := range doc.Sheets {
		if s.Href == "" {
			out = append(out, Sheet{Text: s.Text, Media: s.Media})
			continue
		}
		if IsURL(s.Href) || filex.IsNetworkPath(s.Href) {
			continue
		}
		p := s.Href
		if !filepath.IsAbs(p) {
			p = filepath.Join(baseDir, p)
		}
		data, err := filex.ReadUnder(rootDir, p, maxCSSFileSize, allowExternal)
		if err != nil {
			return nil, fmt.Errorf("css: read stylesheet: %w", err)
		}
		out = append(out, Sheet{Text: string(data), Media: s.Media})
	}
	return out, nil
}
