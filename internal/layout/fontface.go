package layout

import (
	"io"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/text"
)

const (
	maxFontFaceFileSize = 32 << 20
	maxFontFaceBytes    = 64 << 20
	maxFontFaceFiles    = 64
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
		rules: make(map[string][]fontFaceRule),
		cache: make(map[fontFaceKey]*text.Face),
		opt:   opt,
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
		return fonts.FaceForWith(st.FontFamily, st.Bold(), st.Italic(), func(name string) *text.Face {
			return f.lookup(name, st.FontWeight, st.FontStyle)
		})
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
