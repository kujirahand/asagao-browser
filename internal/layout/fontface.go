package layout

import (
	"io"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/text"
)

const (
	maxFontFaceFileSize = 32 << 20
	maxFontFaceBytes    = 64 << 20
	maxFontFaceFiles    = 64

	// maxResolvedFaces bounds documentFonts.resolved; like FontSet's
	// resolve cache it is cleared when full.
	maxResolvedFaces = 1024
)

// documentFontFiles bounds and deduplicates font-file reads across a layout
// and its frames. A document's family registrations are never shared.
type documentFontFiles struct {
	faces map[string]*text.Face
	bytes int64
}

type documentFonts struct {
	rules map[string][]fontFaceRule
	cache map[fontFaceKey]*text.Face
	opt   Options

	// resolved memoizes face() per style. The document, its styles and the
	// FontSet do not change during a layout, so no invalidation is needed.
	// face() is reachable from outside the layouter (Page.MarginFace), so
	// the map is guarded by a mutex rather than assumed single-goroutine.
	resolvedMu sync.Mutex
	resolved   map[resolvedFaceKey]*text.Face

	// resolveMu serializes cache-miss resolution. lookup's cache map is
	// not otherwise synchronized, and face() may be called concurrently
	// (Page.MarginFace), so misses must not run in parallel. Hits never
	// take this lock, and misses are bounded by maxResolvedFaces.
	resolveMu sync.Mutex

	// last memoizes the most recent resolution. face() is called once per
	// rune while measuring text, and consecutive calls almost always carry
	// the same style values, so this avoids building the map key (a joined
	// string) on the hot path. The style values are rechecked on every hit
	// against a private copy, so a mutated Style cannot be served stale.
	// Guarded by resolvedMu.
	lastFonts    *text.FontSet
	lastFamilies []string
	lastWeight   int
	lastStyle    string
	lastFace     *text.Face
}

// resolvedFaceKey holds every input of face(): the FontSet, the family
// list (joined with NUL, which cannot occur in a family name), and the
// raw weight and style. Bold()/Italic() are pure functions of
// weight/style, so they add nothing and cannot drift out of the key if
// their rules change.
type resolvedFaceKey struct {
	fonts    *text.FontSet
	families string
	weight   int
	style    string
}

type fontFaceRule struct {
	css.FontFace
	weight int
	style  string
}

type fontFaceKey struct {
	name   string
	weight int
	style  string
}

func newDocumentFonts(rules []css.FontFace, opt Options) *documentFonts {
	if len(rules) == 0 {
		return nil
	}
	f := &documentFonts{
		rules:    make(map[string][]fontFaceRule),
		cache:    make(map[fontFaceKey]*text.Face),
		resolved: make(map[resolvedFaceKey]*text.Face),
		opt:      opt,
	}
	for _, rule := range rules {
		if len(rule.Src) == 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(rule.Family))
		weight := 400
		switch rule.Weight {
		case "bold":
			weight = 700
		case "", "normal":
		default:
			w, err := strconv.Atoi(rule.Weight)
			if err != nil || w < 1 || w > 1000 {
				continue
			}
			weight = w
		}
		style := rule.Style
		switch style {
		case "":
			style = "normal"
		case "normal", "italic", "oblique":
		default:
			continue
		}
		f.rules[name] = append(f.rules[name], fontFaceRule{rule, weight, style})
	}
	return f
}

func (f *documentFonts) face(fonts *text.FontSet, st *css.Style) *text.Face {
	if f != nil {
		f.resolvedMu.Lock()
		if f.lastFace != nil && f.lastFonts == fonts && f.lastWeight == st.FontWeight &&
			f.lastStyle == st.FontStyle && slices.Equal(f.lastFamilies, st.FontFamily) {
			face := f.lastFace
			f.resolvedMu.Unlock()
			return face
		}
		key := resolvedFaceKey{fonts, strings.Join(st.FontFamily, "\x00"), st.FontWeight, st.FontStyle}
		face, ok := f.resolved[key]
		f.resolvedMu.Unlock()
		if !ok {
			// FaceForWith bypasses FontSet's own cache when given a
			// document callback, so the result is cached here, per
			// document. Resolution is serialized (see resolveMu).
			f.resolveMu.Lock()
			face = fonts.FaceForWith(st.FontFamily, st.Bold(), st.Italic(), func(name string) *text.Face {
				return f.lookup(name, st.FontWeight, st.FontStyle)
			})
			f.resolveMu.Unlock()
		}
		f.resolvedMu.Lock()
		if len(f.resolved) >= maxResolvedFaces {
			clear(f.resolved)
			f.lastFace = nil
		}
		f.resolved[key] = face
		f.lastFonts = fonts
		f.lastFamilies = slices.Clone(st.FontFamily)
		f.lastWeight = st.FontWeight
		f.lastStyle = st.FontStyle
		f.lastFace = face
		f.resolvedMu.Unlock()
		return face
	}
	return fonts.FaceFor(st.FontFamily, st.Bold(), st.Italic())
}

// lookup selects slant first, then searches the prescribed CSS weight
// order among fixed-weight faces. The last rule wins in case of a tie.
func (f *documentFonts) lookup(name string, weight int, style string) *text.Face {
	rules := f.rules[name]
	if len(rules) == 0 {
		return nil
	}
	key := fontFaceKey{name, weight, style}
	if face, ok := f.cache[key]; ok {
		return face
	}
	score := func(r fontFaceRule) int {
		slant := 0
		if r.style != style {
			slant = 1
			if r.style == "normal" || (style == "normal" && r.style == "italic") {
				slant = 2
			}
		}
		return slant*4000 + fontWeightRank(weight, r.weight)
	}
	// Use a copy so future lookups still have the original source order.
	ranked := make([]fontFaceRule, len(rules))
	for i, rule := range rules {
		ranked[len(rules)-1-i] = rule
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return score(ranked[i]) < score(ranked[j])
	})
	for _, rule := range ranked {
		dir := rule.BaseDir
		if dir == "" {
			dir = f.opt.BaseDir
		}
		for _, src := range rule.Src {
			if face := f.opt.fontFiles.load(f.opt.RootDir, dir, src, f.opt.AllowExternalFiles); face != nil {
				f.cache[key] = face
				return face
			}
		}
	}
	f.cache[key] = nil
	return nil
}

// fontWeightRank orders fixed weights by the CSS search for a target:
// 400–500 tries upward to 500, then downward, then above 500. Outside
// that range it searches toward the nearer end of the weight scale first.
func fontWeightRank(want, have int) int {
	switch {
	case want < 400:
		if have <= want {
			return want - have
		}
		return 1000 + have - want
	case want <= 500:
		switch {
		case want <= have && have <= 500:
			return have - want
		case have < want:
			return 1000 + want - have
		default:
			return 2000 + have - 500
		}
	default:
		if have >= want {
			return have - want
		}
		return 1000 + want - have
	}
}

// load accepts only file paths, including paths previously localized by the
// browser's network loader. A stylesheet cannot perform network access here.
func (f *documentFontFiles) load(root, dir, src string, allowExternal bool) *text.Face {
	if css.IsURL(src) || filex.IsNetworkPath(src) {
		return nil
	}
	rawPath, _, _ := strings.Cut(src, "#")
	rawPath, _, _ = strings.Cut(rawPath, "?")
	path, err := url.PathUnescape(rawPath)
	if err != nil || path == "" || css.IsURL(path) || filex.IsNetworkPath(path) {
		return nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil
	}
	if face, ok := f.faces[path]; ok {
		return face
	}
	limit := min(maxFontFaceFileSize, maxFontFaceBytes-f.bytes)
	if len(f.faces) >= maxFontFaceFiles || limit <= 0 {
		return nil
	}
	if f.faces == nil {
		f.faces = make(map[string]*text.Face)
	}
	f.faces[path] = nil
	file, err := filex.OpenUnder(root, path, allowExternal)
	if err != nil {
		return nil
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || info.Size() > limit {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	f.bytes += int64(len(data))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	face, err := text.ParseFileFace(data, path)
	if err != nil {
		return nil
	}
	f.faces[path] = face
	return face
}
