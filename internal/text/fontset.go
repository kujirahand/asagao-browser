package text

import (
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/syslocale"
)

// genericFamilies are the CSS generic family names. They never match a font
// by name; FaceFor skips them.
var genericFamilies = map[string]bool{
	"serif": true, "sans-serif": true, "monospace": true, "cursive": true, "fantasy": true,
	"system-ui": true, "ui-serif": true, "ui-sans-serif": true, "ui-monospace": true, "ui-rounded": true,
}

// resolveKey identifies one cached family-list resolution: the family
// names joined with NUL (a byte CSS family names cannot contain), plus
// the requested style.
type resolveKey struct {
	families string
	bold     bool
	italic   bool
}

// maxResolveCache bounds the FaceFor resolution cache; it is cleared
// when full, like the Measure cache in face.go.
const maxResolveCache = 1024

// FontSet resolves CSS font-family lists to faces, falling back to the base slots.
type FontSet struct {
	Regular, Bold, Italic, BoldItalic *Face
	generic                           map[string]string

	dirs []string // directories searched by name; empty means the defaults

	// autoItalicFamily is the lower-cased base regular family whose italic
	// faces fill the empty Italic / BoldItalic slots; "" disables that.
	autoItalicFamily                   string
	explicitItalic, explicitBoldItalic bool
	italicOnce                         sync.Once

	once  sync.Once
	index map[string]*family // lower-cased family name -> faces on disk
	famMu sync.Mutex         // guards the slots and candidates of index families

	mu    sync.Mutex
	faces map[string]map[int]*Face // loaded faces by file and face number

	// resolve caches FaceFor results (family list + style -> face) for
	// resolutions that do not consult a document's @font-face faces.
	resolveMu sync.Mutex
	resolve   map[resolveKey]*Face

	// defaultFallback makes the configured generic "default" family the last
	// resort before the base face when no requested family resolves.
	defaultFallback bool

	// OnUse, if set, is called once for each distinct (family, bold, italic, path)
	// that FaceFor returns. family is the matched index family name, or ""
	// for the base faces. Calls are serialized.
	OnUse func(family string, bold, italic bool, path string)

	useMu sync.Mutex
	used  map[useKey]bool

	emojiOnce sync.Once
	emoji     *EmojiFont // color emoji font, found on first use; nil if none

	monoMu   sync.Mutex
	monoDone [4]bool // cached per weight and slant
	mono     [4]*Face
}

// SetGenericFamilies assigns installed font families to CSS generic families.
// It must be called before the FontSet is used. Unavailable names are returned.
func (s *FontSet) SetGenericFamilies(families map[string]string) []string {
	// The generic mapping feeds resolution, so cached results computed
	// under a previous mapping must not survive it.
	s.resolveMu.Lock()
	clear(s.resolve)
	s.resolveMu.Unlock()

	s.generic = make(map[string]string, len(families))
	var missing []string
	for generic, name := range families {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		fam := s.lookup(strings.ToLower(name))
		if fam == nil || s.loadFamily(fam, false, false) == nil {
			missing = append(missing, name)
			continue
		}
		s.generic[generic] = name
	}
	sort.Strings(missing)
	return missing
}

// SetDefaultFallback makes FaceFor fall back to the configured generic
// "default" family, ahead of the base face, when none of the requested
// families is installed or substituted. Like SetGenericFamilies, it must be
// called before the FontSet is used.
func (s *FontSet) SetDefaultFallback(on bool) {
	// The flag feeds resolution, so cached results must not survive it.
	s.resolveMu.Lock()
	clear(s.resolve)
	s.resolveMu.Unlock()
	s.defaultFallback = on
}

// HasFamily reports whether name is indexed and its regular face loads.
// It uses the same check as SetGenericFamilies.
func (s *FontSet) HasFamily(name string) bool {
	fam := s.lookup(strings.ToLower(strings.TrimSpace(name)))
	return fam != nil && s.loadFamily(fam, false, false) != nil
}

type useKey struct {
	family string
	bold   bool
	italic bool
	path   string
}

// report records the face f returned for family (see OnUse), once per
// distinct combination, and returns f.
func (s *FontSet) report(family string, bold, italic bool, f *Face) *Face {
	if s.OnUse == nil || f == nil || f.path == "" {
		return f
	}
	k := useKey{family, bold, italic, f.path}
	s.useMu.Lock()
	defer s.useMu.Unlock()
	if s.used[k] {
		return f
	}
	if s.used == nil {
		s.used = map[useKey]bool{}
	}
	s.used[k] = true
	s.OnUse(family, bold, italic, f.path)
	return f
}

// faceRef locates one face: a font file and the face number within it (0
// unless the file is a collection). The zero value means "absent".
type faceRef struct {
	path string
	idx  int
}

// family is the faces found for one family name.
type family struct {
	regular, bold, italic, boldItalic faceRef // zero value if absent

	// cands are the faces the slots are chosen from (see choose). A face
	// that turns out not to load is removed and the slots chosen again
	// (loadFamily), since the index reads only names (scanFaces).
	cands []faceInfo
}

// LoadFontSet builds a FontSet. If regularFile is set it is loaded as the
// base regular face (failure is an error); otherwise the base faces come from
// LoadFonts(dirs). boldFile likewise overrides the base bold face. When
// regularFile is set without boldFile, bold text uses the regular face.
// Italic slots are searched in the base regular family unless regularFile is set.
// Explicit italic paths override those slots. Families are indexed in dirs
// (or the default directories if dirs is empty).
func LoadFontSet(dirs []string, regularFile, boldFile, italicFile, boldItalicFile string) (*FontSet, error) {
	fs := &FontSet{dirs: dirs}
	if regularFile == "" {
		base, err := LoadFonts(dirs)
		if err != nil {
			return nil, err
		}
		fs.Regular, fs.Bold = base.Regular, base.Bold
		// The italic slots are resolved on first use (see baseItalics), so
		// documents without italic text do not pay for indexing the fonts.
		fs.autoItalicFamily = strings.ToLower(fs.Regular.family)
	} else {
		f, err := loadFace(regularFile)
		if err != nil {
			return nil, err
		}
		fs.Regular, fs.Bold = f, f
	}
	if boldFile != "" {
		f, err := loadFace(boldFile)
		if err != nil {
			return nil, err
		}
		fs.Bold = f
	}
	if italicFile != "" {
		f, err := loadFace(italicFile)
		if err != nil {
			return nil, err
		}
		fs.Italic = f
	}
	if boldItalicFile != "" {
		f, err := loadFace(boldItalicFile)
		if err != nil {
			return nil, err
		}
		fs.BoldItalic = f
	}
	fs.explicitItalic = italicFile != ""
	fs.explicitBoldItalic = boldItalicFile != ""
	return fs, nil
}

// NewFontSet builds a FontSet whose base faces are the given in-memory faces
// instead of fonts found on disk (Issue #339: the browser's embedded-font
// rescue). A nil bold uses regular for bold text. The italic slots stay empty,
// so BaseFace falls back to regular/bold. dirs are still searched by family
// name. It returns nil if regular is nil.
func NewFontSet(dirs []string, regular, bold *Face) *FontSet {
	if regular == nil {
		return nil
	}
	if bold == nil {
		bold = regular
	}
	return &FontSet{Regular: regular, Bold: bold, dirs: dirs}
}

// baseItalics fills the Italic and BoldItalic slots that were not given
// explicitly from the base regular family, once, the first time an italic
// face is requested.
func (s *FontSet) baseItalics() {
	s.italicOnce.Do(func() {
		if s.autoItalicFamily == "" {
			return
		}
		fam := s.lookup(s.autoItalicFamily)
		if fam == nil {
			return
		}
		if !s.explicitItalic {
			s.Italic = s.loadSlot(fam, func(f *family) faceRef { return f.italic })
		}
		if !s.explicitBoldItalic {
			s.BoldItalic = s.loadSlot(fam, func(f *family) faceRef { return f.boldItalic })
		}
	})
}

// BaseFace resolves the requested style using the base slots.
func (s *FontSet) BaseFace(bold, italic bool) *Face {
	if italic {
		s.baseItalics()
	}
	if bold {
		if italic && s.BoldItalic != nil {
			return s.BoldItalic
		}
		if s.Bold != nil {
			return s.Bold
		}
		return s.Regular
	}
	if italic && s.Italic != nil {
		return s.Italic
	}
	return s.Regular
}

func (f *family) path(bold, italic bool) faceRef {
	if bold {
		if italic && f.boldItalic.path != "" {
			return f.boldItalic
		}
		if f.bold.path != "" {
			return f.bold
		}
		return f.regular
	}
	if italic && f.italic.path != "" {
		return f.italic
	}
	if f.regular.path != "" {
		return f.regular
	}
	return f.bold
}

// UIFont locates a face for the UI chrome: the font file and the face's
// index inside it (0 for a single font, the member number for a TTC).
type UIFont struct {
	Path  string
	Index int
}

// UIFonts returns the faces for drawing the UI chrome, best first:
// sans-serif regular (the default face of a Gio collection), then sans-serif
// bold, then the base regular and bold faces. The UI only uses the default
// family's regular and bold; anything missing is covered by Gio's system
// font fallback, so serif, monospace and italic are left out (this also
// avoids building the italic index at startup). Faces without a file are
// left out and each (Path, Index) appears once.
func (s *FontSet) UIFonts() []UIFont {
	sans := []string{"sans-serif"}
	faces := []*Face{
		s.FaceFor(sans, false, false),
		s.FaceFor(sans, true, false),
		s.BaseFace(false, false),
		s.BaseFace(true, false),
	}
	var fonts []UIFont
	seen := map[UIFont]bool{}
	for _, f := range faces {
		if f == nil || f.Path() == "" {
			continue
		}
		u := UIFont{Path: f.Path(), Index: f.Index()}
		if seen[u] {
			continue
		}
		seen[u] = true
		fonts = append(fonts, u)
	}
	return fonts
}

// UIFontFiles returns the file paths of UIFonts, each file once.
func (s *FontSet) UIFontFiles() []string {
	var files []string
	seen := map[string]bool{}
	for _, u := range s.UIFonts() {
		if !seen[u.Path] {
			seen[u.Path] = true
			files = append(files, u.Path)
		}
	}
	return files
}

// FallbackFor returns a substitute face (same weight) that has a glyph for r
// when face does not; otherwise nil. Candidates are tried in order: the base
// face, the configured default family, then the configured sans-serif family.
// Generic families that are not configured (CLI and library use) are skipped.
func (s *FontSet) FallbackFor(face *Face, r rune, bold bool) *Face {
	if face != nil && face.GlyphID(r) != 0 {
		return nil
	}
	base := s.Regular
	if bold {
		base = s.Bold
	}
	for _, fb := range []*Face{base, s.faceForGenericName("default", bold), s.faceForGenericName("sans-serif", bold)} {
		if fb != nil && fb != face && fb.GlyphID(r) != 0 {
			return fb
		}
	}
	return nil
}

// faceForGenericName returns the face of the family configured for the
// generic key (see SetGenericFamilies), or nil if it is unset or unavailable.
func (s *FontSet) faceForGenericName(key string, bold bool) *Face {
	name := s.generic[key]
	if name == "" {
		return nil
	}
	fam := s.lookup(strings.ToLower(name))
	if fam == nil {
		return nil
	}
	return s.loadFamily(fam, bold, false)
}

// FaceFor returns the face for the first family in families that names an
// installed font (case-insensitively), choosing its bold/italic face. The
// generic name monospace resolves through monospace; other generic names
// such as serif are skipped. If none match it returns the base face for
// the requested style; with SetDefaultFallback enabled, the configured
// default family is tried before the base face.
func (s *FontSet) FaceFor(families []string, bold, italic bool) *Face {
	return s.FaceForWith(families, bold, italic, nil)
}

// FaceForWith optionally resolves a requested family in the current
// document before trying installed fonts. The callback, unlike FontSet,
// is not shared by pages or documents.
//
// Resolutions without a document callback are cached by family list and
// style (see resolveKey): layout resolves the same few lists for every
// text run, and an uncached call repeats the lower-casing, the generic
// checks and, for uninstalled families, the substitute pass. Results
// obtained through a document callback are never cached, because they
// belong to that document alone.
func (s *FontSet) FaceForWith(families []string, bold, italic bool, documentFace func(string) *Face) *Face {
	if documentFace != nil {
		return s.faceForWith(families, bold, italic, documentFace)
	}
	key := resolveKey{families: strings.Join(families, "\x00"), bold: bold, italic: italic}
	s.resolveMu.Lock()
	f, ok := s.resolve[key]
	s.resolveMu.Unlock()
	if ok {
		return f
	}
	f = s.faceForWith(families, bold, italic, nil)
	s.resolveMu.Lock()
	if s.resolve == nil {
		s.resolve = make(map[resolveKey]*Face)
	} else if len(s.resolve) >= maxResolveCache {
		clear(s.resolve)
	}
	s.resolve[key] = f
	s.resolveMu.Unlock()
	return f
}

func (s *FontSet) faceForWith(families []string, bold, italic bool, documentFace func(string) *Face) *Face {
	if len(families) == 0 && s.generic["default"] != "" {
		documentFace = nil // a configured default names an installed font
		families = []string{s.generic["default"]}
	}
	for _, name := range families {
		key := strings.ToLower(strings.TrimSpace(name))
		if documentFace != nil && key != "" && !genericFamilies[key] {
			if f := documentFace(key); f != nil {
				return s.report(key, bold, italic, f)
			}
		}
		if configured := s.generic[key]; configured != "" {
			key = strings.ToLower(configured)
		}
		if key == "monospace" {
			if f := s.monospace(bold, italic); f != nil {
				return s.report(key, bold, italic, f)
			}
			continue
		}
		if key == "" || genericFamilies[key] {
			continue
		}
		if fam := s.lookup(key); fam != nil {
			if f := s.loadFamily(fam, bold, italic); f != nil {
				return s.report(key, bold, italic, f)
			}
		}
	}
	// Second pass: no requested family is installed, so try the substitutes
	// of well-known Latin families. Reported under the requested name.
	for _, name := range families {
		// CSS parsing already unquotes family names, but direct callers may
		// pass them quoted; strip surrounding quotes as well as whitespace.
		key := strings.ToLower(strings.Trim(strings.TrimSpace(name), `"'`))
		if key == "" || genericFamilies[key] {
			continue
		}
		for _, cand := range familyAliases[key] {
			if fam := s.lookup(cand); fam != nil {
				if f := s.loadFamily(fam, bold, italic); f != nil {
					return s.report(key, bold, italic, f)
				}
			}
		}
	}
	if s.defaultFallback {
		if name := s.generic["default"]; name != "" {
			key := strings.ToLower(name)
			if fam := s.lookup(key); fam != nil {
				if f := s.loadFamily(fam, bold, italic); f != nil {
					return s.report(key, bold, italic, f)
				}
			}
		}
	}
	return s.report("", bold, italic, s.BaseFace(bold, italic))
}

var (
	aliasSans  = []string{"liberation sans", "dejavu sans", "noto sans"}
	aliasSerif = []string{"liberation serif", "dejavu serif", "noto serif"}
	aliasMono1 = []string{"liberation mono", "dejavu sans mono", "noto sans mono"}
	aliasMono2 = []string{"dejavu sans mono", "liberation mono", "noto sans mono"}
)

// familyAliases maps lower-cased names of well-known Latin font families to
// substitute family index keys, in preference order. Substitutions apply only
// when none of the requested families is installed (an installed family
// anywhere in the list always wins). They mirror the substitution that
// fontconfig and browsers perform on Linux, so that e.g. "Arial" or "Verdana"
// lays out with metric-compatible Liberation Sans instead of the base face.
// The first installed candidate wins. CJK family names are deliberately absent.
var familyAliases = buildFamilyAliases()

func buildFamilyAliases() map[string][]string {
	m := map[string][]string{}
	add := func(cands []string, names ...string) {
		for _, n := range names {
			m[n] = cands
		}
	}
	add(aliasSans, "verdana", "geneva", "tahoma", "arial", "helvetica", "helvetica neue",
		"arial narrow", "arimo", "segoe ui", "roboto", "open sans", "source sans 3",
		"source sans pro", "source sans", "lato", "inter", "ubuntu", "fira sans",
		"trebuchet ms", "lucida grande", "lucida sans unicode", "lucida sans", "calibri",
		"candara", "corbel", "comic sans ms", "comic sans", "comic neue")
	add(aliasSerif, "times new roman", "times", "georgia", "cambria", "charter",
		"palatino linotype", "book antiqua", "constantia", "tinos", "gelasio")
	add(aliasMono1, "courier new", "courier", "cousine")
	add(aliasMono2, "source code pro", "menlo", "consolas", "monaco", "roboto mono",
		"ubuntu mono", "fira code", "fira mono", "jetbrains mono", "hack", "sf mono",
		"andale mono", "lucida console")
	return m
}

type monoLocaleClass int

const (
	monoLocaleUnknown monoLocaleClass = iota
	monoLocaleJapanese
	monoLocaleWestern
)

// detectMonoLocaleClass classifies the locale from the environment only
// (LC_ALL, then LC_CTYPE, then LANG; the first non-empty value wins, as it
// always has). A Japanese locale receives Japanese browser-style defaults;
// other known locales receive Western defaults; an unknown (C/POSIX/unset)
// one is unknown. Unlike syslocale.Detect it never consults the OS API, so
// the monospace defaults do not change on systems without locale variables.
func detectMonoLocaleClass() monoLocaleClass {
	raw := ""
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			raw = value
			break
		}
	}
	switch syslocale.Key(syslocale.Normalize(raw)) {
	case "":
		return monoLocaleUnknown
	case "ja":
		return monoLocaleJapanese
	}
	return monoLocaleWestern
}

// preferredMonoNames returns the fixed-font defaults a web browser would
// use for an OS and locale class, modelled on Chrome's per-locale settings:
// MS Gothic on Japanese Windows, Courier New on English Windows, Osaka-Mono
// on Japanese macOS, Courier on English macOS, and the usual fontconfig
// choices on Linux (Noto Sans Mono CJK JP for Japanese, DejaVu/Liberation
// Mono for Western). The names are lower-cased index keys, tried in order.
// The lists are owned by internal/fontdefaults/defaults.json.
//
// When the locale class is unknown (no locale in the environment, common
// for GUI apps and daemons), the lists are merged in the order that is
// harmless on that OS: Windows tries Courier New first because it always
// ships with Windows while MS Gothic may not; macOS tries the Japanese
// list first because Osaka-Mono rarely exists on non-Japanese Macs; other
// systems try Noto Sans Mono CJK JP first, then the Western list, then the
// remaining Japanese candidates, without duplicates.
func preferredMonoNames(goos string, class monoLocaleClass) []string {
	// The lists come from internal/fontdefaults/defaults.json, the single
	// owner of the table. Any OS other than windows and darwin uses the
	// linux profile (these are the fontconfig-style choices).
	platform := goos
	if platform != "windows" && platform != "darwin" {
		platform = "linux"
	}
	japanese := monoDefaults(platform, "ja")
	western := monoDefaults(platform, "en")

	mergeUnique := func(groups ...[]string) []string {
		seen := make(map[string]bool)
		var names []string
		for _, group := range groups {
			for _, name := range group {
				if !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			}
		}
		return names
	}

	switch class {
	case monoLocaleJapanese:
		return japanese
	case monoLocaleWestern:
		return western
	}
	switch platform {
	case "windows":
		return mergeUnique(western, japanese)
	case "darwin":
		return mergeUnique(japanese, western)
	}
	var japaneseRest []string
	if len(japanese) > 1 {
		japaneseRest = japanese[1:]
	}
	return mergeUnique([]string{"noto sans mono cjk jp"}, western, japaneseRest)
}

// monoDefaults returns the lower-cased monospace candidates of the embedded
// fontdefaults table for an OS key (windows, darwin or linux) and a language
// ("ja" or "en"). On a table error it returns nil, and monospace falls back
// to its generic scan.
func monoDefaults(osKey, lang string) []string {
	t, err := fontdefaults.Embedded()
	if err != nil {
		return nil
	}
	var names []string
	for _, name := range t.Profiles[osKey][lang]["monospace"] {
		names = append(names, strings.ToLower(name))
	}
	return names
}

// monospace returns an installed monospace face, or nil if there is none.
// It first tries the browser-style defaults for the current OS and locale
// (see preferredMonoNames). If none of them is installed, it falls back to
// a generic scan of families whose lower-cased name contains "mono": names
// containing "cjk" or "jp" come first, then the rest alphabetically, and a
// face with Japanese glyphs is preferred. The result is cached per weight.
func (s *FontSet) monospace(bold, italic bool) *Face {
	w := 0
	if bold {
		w = 1
	}
	if italic {
		w += 2
	}
	s.monoMu.Lock()
	defer s.monoMu.Unlock()
	if s.monoDone[w] {
		return s.mono[w]
	}
	s.once.Do(s.buildIndex)

	fromFamily := func(fam *family) *Face {
		if fam == nil {
			return nil
		}
		return s.loadFamily(fam, bold, italic)
	}

	for _, name := range preferredMonoNames(runtime.GOOS, detectMonoLocaleClass()) {
		if f := fromFamily(s.index[name]); f != nil {
			s.mono[w], s.monoDone[w] = f, true
			return f
		}
	}

	var names []string
	for k := range s.index {
		if strings.Contains(k, "mono") {
			names = append(names, k)
		}
	}
	tier := func(k string) int {
		if strings.Contains(k, "cjk") || strings.Contains(k, "jp") {
			return 0
		}
		return 1
	}
	sort.Slice(names, func(i, j int) bool {
		if ti, tj := tier(names[i]), tier(names[j]); ti != tj {
			return ti < tj
		}
		return names[i] < names[j]
	})
	var faces []*Face
	for _, k := range names {
		if f := fromFamily(s.index[k]); f != nil {
			faces = append(faces, f)
		}
	}
	var res *Face
	for _, f := range faces {
		if hasJapaneseGlyphs(f) {
			res = f
			break
		}
	}
	if res == nil && len(faces) > 0 {
		res = faces[0]
	}
	s.mono[w], s.monoDone[w] = res, true
	return res
}

func (s *FontSet) lookup(key string) *family {
	s.once.Do(s.buildIndex)
	return s.index[key]
}

// load returns the face at ref, caching it; nil if ref is absent or the face
// cannot be loaded.
func (s *FontSet) load(ref faceRef) *Face {
	if ref.path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if faces, ok := s.faces[ref.path]; ok {
		return faces[ref.idx]
	}
	loaded, _ := loadAllFaces(ref.path)
	faces := make(map[int]*Face, len(loaded))
	for _, f := range loaded {
		faces[f.index] = f
	}
	if s.faces == nil {
		s.faces = make(map[string]map[int]*Face)
	}
	s.faces[ref.path] = faces
	return faces[ref.idx]
}

// buildIndex loads the family index from the disk cache when possible
// (see fontindex_cache.go), and otherwise scans the font directories and
// records the family name and boldness of every face of every font file;
// each face of a collection is indexed under its own family name. Only
// the names are read (scanFaces), so building the index does not load
// the fonts themselves (Issue #635); a face is loaded when it is first
// used (loadFamily). See family.choose for how a family's slots are
// filled.
func (s *FontSet) buildIndex() {
	s.index = map[string]*family{}
	dirs := s.dirs
	if len(dirs) == 0 {
		dirs = DefaultFontDirs()
	}
	files, fingerprint := scanFontFiles(dirs)
	if fontIndexCacheEnabled {
		if idx, ok := loadFontIndexCache(fingerprint, files); ok {
			s.index = idx
			return
		}
	}
	for _, p := range files {
		faces, err := scanFaces(p)
		if err != nil {
			continue
		}
		for _, f := range faces {
			if f.family == "" {
				continue
			}
			key := strings.ToLower(f.family)
			fam := s.index[key]
			if fam == nil {
				fam = &family{}
				s.index[key] = fam
			}
			fam.cands = append(fam.cands, f)
		}
	}
	for _, fam := range s.index {
		fam.choose()
	}
	if fontIndexCacheEnabled {
		saveFontIndexCache(fingerprint, s.index)
	}
}

// loadFamily returns fam's face for the style, or nil if the family has no
// face that loads. The index reads only names, so a chosen face may still
// fail to load (an outline or cmap that sfnt rejects); it is then dropped
// from the candidates and the family's slots are chosen again.
func (s *FontSet) loadFamily(fam *family, bold, italic bool) *Face {
	return s.loadSlot(fam, func(f *family) faceRef { return f.path(bold, italic) })
}

// loadSlot is loadFamily for the face that slot selects from fam.
func (s *FontSet) loadSlot(fam *family, slot func(*family) faceRef) *Face {
	for {
		s.famMu.Lock()
		ref := slot(fam)
		s.famMu.Unlock()
		if ref.path == "" {
			return nil
		}
		if f := s.load(ref); f != nil {
			return f
		}
		s.famMu.Lock()
		dropped := fam.drop(ref)
		s.famMu.Unlock()
		if !dropped {
			// Another caller may already have dropped ref and chosen a
			// different face for the slot; retry with that face instead
			// of reporting the family as missing.
			s.famMu.Lock()
			cur := slot(fam)
			s.famMu.Unlock()
			if cur.path == "" || cur == ref {
				return nil
			}
		}
	}
}

// drop removes the candidate at ref and chooses the slots again. It
// reports false if ref was not a candidate (nothing changed).
func (fam *family) drop(ref faceRef) bool {
	for i, c := range fam.cands {
		if c.path == ref.path && c.index == ref.idx {
			fam.cands = append(fam.cands[:i:i], fam.cands[i+1:]...)
			fam.choose()
			return true
		}
	}
	return false
}

// choose fills the family's slots from its candidates. Within a weight the
// most plain face wins: an upright face beats an oblique/italic one, and a
// face whose subfamily is exactly the weight ("regular"/"book", resp.
// "bold") beats other weights that share the slot (e.g. a Black face is not
// bold-flagged but must not become the family's regular face). Among equal
// scores the first candidate in scan order wins.
func (fam *family) choose() {
	fam.regular, fam.bold, fam.italic, fam.boldItalic = faceRef{}, faceRef{}, faceRef{}, faceRef{}
	var regScore, boldScore, italicScore, boldItalicScore int
	pick := func(slot *faceRef, best *int, f faceInfo, weight string) {
		if sc := styleScore(f.subfamily, weight); slot.path == "" || sc < *best {
			*slot, *best = faceRef{f.path, f.index}, sc
		}
	}
	for _, f := range fam.cands {
		isItalic := strings.Contains(f.subfamily, "italic") || strings.Contains(f.subfamily, "oblique")
		switch {
		case isItalic && f.bold:
			pick(&fam.boldItalic, &boldItalicScore, f, "bold")
		case isItalic:
			pick(&fam.italic, &italicScore, f, "regular")
		case f.bold:
			pick(&fam.bold, &boldScore, f, "bold")
		default:
			pick(&fam.regular, &regScore, f, "regular")
		}
	}
	// A family whose files are all italic/oblique would otherwise resolve
	// to nothing for plain text; keep them as its regular/bold candidates.
	if fam.regular.path == "" && fam.bold.path == "" {
		fam.regular, fam.bold = fam.italic, fam.boldItalic
	}
}

// styleScore ranks a face for a family's regular or bold slot; lower is a
// plainer representative of the weight. An exact-weight face wins; other
// weights are ordered by their distance from the slot's weight so that,
// when a family has no exact face, a Medium or Light is picked rather
// than whichever of e.g. Medium and Black happens to be scanned first.
func styleScore(sub, weight string) int {
	sc := 0
	if strings.Contains(sub, "oblique") || strings.Contains(sub, "italic") {
		sc += 4
	}
	plain := sub == weight ||
		(weight == "regular" && (sub == "" || sub == "book" || sub == "roman" ||
			strings.HasPrefix(sub, "regular ") || sub == "w3")) ||
		(weight == "bold" && (strings.HasPrefix(sub, "bold ") || sub == "w6"))
	if plain {
		return sc
	}
	sc++
	switch {
	case strings.Contains(sub, "black") || strings.Contains(sub, "heavy"):
		sc += 3
	case strings.Contains(sub, "extrabold") || strings.Contains(sub, "ultrabold"):
		sc += 2
	case strings.Contains(sub, "semibold") || strings.Contains(sub, "demibold") ||
		strings.Contains(sub, "medium"):
		sc += 2
		if weight == "bold" {
			sc--
		}
	case strings.Contains(sub, "light") || strings.Contains(sub, "thin"):
		sc++
	}
	if weight == "bold" && !strings.Contains(sub, "bold") {
		// In the bold slot only via the OS/2 bold bit, with a subfamily
		// that does not claim bold at all: rank it below true bold
		// designs and their near neighbours.
		sc += 2
	}
	return sc
}
