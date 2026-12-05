package css

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
)

// maxCSSFileSize caps the size of a linked stylesheet.
const maxCSSFileSize = 32 << 20

var urlScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// IsURL reports whether ref is a URL rather than a file path: it starts with
// "//" or with a scheme such as https:, data:, about: or blob:.
func IsURL(ref string) bool {
	// An absolute Windows drive path begins with a letter and a colon,
	// but it must go through the same confinement as other local paths.
	return strings.HasPrefix(ref, "//") || (!filepath.IsAbs(ref) && urlScheme.MatchString(ref))
}

// Sheet is one resolved stylesheet: its text and the media query
// lists that restrict it. A sheet pulled in by @import carries its
// own list plus the lists of every sheet that imported it, and all
// of them must match (the CSS AND of nested conditions); an empty
// chain matches everything.
type Sheet struct {
	Text  string
	Media []string
	// BaseDir is the directory of the stylesheet (the document directory for inline sheets).
	BaseDir string
}

// MatchesMedia reports whether every media list attached to the
// sheet matches the environment.
func (s Sheet) MatchesMedia(m Media) bool {
	for _, list := range s.Media {
		if !m.MatchesAttr(list) {
			return false
		}
	}
	return true
}

// mediaChain returns the restriction chain for an imported sheet:
// the importing sheet's chain plus the import's own media list, if
// it has one. The parent chain is copied, never shared, so sibling
// imports cannot overwrite each other's last element.
func mediaChain(parent []string, own string) []string {
	if own == "" {
		return parent
	}
	out := make([]string, len(parent)+1)
	copy(out, parent)
	out[len(parent)] = own
	return out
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
	budget := maxImports
	for _, s := range doc.Sheets {
		var chain []string
		if s.Media != "" {
			chain = []string{s.Media}
		}
		if s.Href == "" {
			out = append(out, expandImports(s.Text, chain, baseDir, rootDir, allowExternal, 0, &budget)...)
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
		out = append(out, expandImports(string(data), chain, filepath.Dir(p), rootDir, allowExternal, 0, &budget)...)
	}
	return out, nil
}

const (
	// maxImportDepth bounds @import nesting and maxImports the number of
	// imported files per document, so import chains cannot run away.
	maxImportDepth = 8
	maxImports     = 64
)

// importStmt is one top-level @import statement: the target and the media
// query list that follows it.
type importStmt struct {
	url   string
	media string
}

// expandImports returns the sheets for text: the sheets its local @import
// statements load (in order, recursively, relative to dir), followed by
// text itself with the @import statements removed. media is the chain of
// media lists that applies to text; an imported sheet's chain extends it
// with the import's own list, so every level's condition must hold.
// Remote imports and unreadable files are skipped.
func expandImports(text string, media []string, dir, rootDir string, allowExternal bool, depth int, budget *int) []Sheet {
	if !strings.Contains(strings.ToLower(text), "@import") {
		return []Sheet{{Text: text, Media: media, BaseDir: dir}}
	}
	rest, imps := splitImports(text)
	var out []Sheet
	if depth < maxImportDepth {
		for _, im := range imps {
			if im.url == "" || IsURL(im.url) || filex.IsNetworkPath(im.url) || *budget <= 0 {
				continue
			}
			p := im.url
			if !filepath.IsAbs(p) {
				p = filepath.Join(dir, p)
			}
			*budget--
			data, err := filex.ReadUnder(rootDir, p, maxCSSFileSize, allowExternal)
			if err != nil {
				continue
			}
			m := mediaChain(media, im.media)
			out = append(out, expandImports(string(data), m, filepath.Dir(p), rootDir, allowExternal, depth+1, budget)...)
		}
	}
	return append(out, Sheet{Text: rest, Media: media, BaseDir: dir})
}

// splitImports removes the top-level @import statements from text (keeping
// its line count) and returns them with the remaining text.
func splitImports(text string) (string, []importStmt) {
	src := stripComments(text)
	var out strings.Builder
	var imps []importStmt
	depth := 0
	var quote byte
	for i := 0; i < len(src); {
		c := src[i]
		if quote != 0 {
			out.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				out.WriteByte(src[i+1])
				i += 2
				continue
			}
			if c == quote {
				quote = 0
			}
			i++
			continue
		}
		switch {
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			if depth > 0 {
				depth--
			}
		case c == '@' && depth == 0 && len(src)-i >= 7 && strings.EqualFold(src[i:i+7], "@import") &&
			(i+7 == len(src) || !isIdentChar(src[i+7])):
			end := importEnd(src, i+7)
			imps = append(imps, parseImport(src[i+7:end]))
			out.WriteString(strings.Repeat("\n", strings.Count(src[i:end], "\n")))
			i = end + 1
			continue
		}
		out.WriteByte(c)
		i++
	}
	return out.String(), imps
}

// importEnd returns the index of the ";" ending the statement that starts
// before from, or len(src) when there is none.
func importEnd(src string, from int) int {
	depth := 0
	var quote byte
	for i := from; i < len(src); i++ {
		c := src[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ';':
			if depth == 0 {
				return i
			}
		}
	}
	return len(src)
}

// parseImport reads `url(...)|"..." [layer(...)] [supports(...)] [media]`.
// The layer and supports parts are dropped.
func parseImport(stmt string) importStmt {
	s := strings.TrimSpace(stmt)
	var im importStmt
	switch {
	case len(s) >= 4 && strings.EqualFold(s[:4], "url("):
		end := matchClose(s, 3, '(', ')')
		if end < 0 {
			return im
		}
		im.url, _ = parseCSSURL(s[:end+1])
		s = s[end+1:]
	case len(s) >= 2 && (s[0] == '"' || s[0] == '\''):
		end := strings.IndexByte(s[1:], s[0])
		if end < 0 {
			return im
		}
		im.url = s[1 : 1+end]
		s = s[end+2:]
	default:
		return im
	}
	s = strings.TrimSpace(s)
	for {
		ls := strings.ToLower(s)
		switch {
		case strings.HasPrefix(ls, "layer(") || strings.HasPrefix(ls, "supports("):
			end := matchClose(s, strings.IndexByte(s, '('), '(', ')')
			if end < 0 {
				return im
			}
			s = strings.TrimSpace(s[end+1:])
			continue
		case ls == "layer" || strings.HasPrefix(ls, "layer "):
			s = strings.TrimSpace(s[len("layer"):])
			continue
		}
		break
	}
	im.media = s
	return im
}
