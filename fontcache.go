package html2pdf

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/text"
)

// fontSetCache holds FontSets for the lifetime of the process, keyed by the
// font parameters of Options. Loading a FontSet costs about 19ms (directory
// scan and font parsing), which dominates small documents and batch
// conversions.
var fontSetCache = struct {
	sync.Mutex
	m map[string]*text.FontSet
}{m: map[string]*text.FontSet{}}

// fontSetKey builds the cache key from the five font parameters. Fields are
// joined with NUL, which cannot appear in a path, and the number of
// directories is prefixed so the directory list and the file fields cannot
// run into each other. A nil and an empty FontDirs share a key because
// LoadFonts treats both as "use the default directories".
func fontSetKey(opts *Options) string {
	return strconv.Itoa(len(opts.FontDirs)) + "\x00" +
		strings.Join(opts.FontDirs, "\x00") + "\x00" +
		strings.Join([]string{opts.FontFile, opts.FontFileBold, opts.FontFileItalic, opts.FontFileBoldItalic}, "\x00")
}

// loadFontSetCached returns the FontSet for the font parameters in opts,
// reusing a process-wide instance when one was already loaded. Only
// successful loads are cached. The cache is never invalidated: font files
// changed on disk are picked up on the next process start, like other
// per-process font caches.
//
// When opts.OnFontUse is non-nil the cache is bypassed and a fresh FontSet is
// loaded, because OnUse and its dedup state are per-call. The callback wiring
// happens here, on that fresh instance only, so a cached instance can never
// carry a callback.
func loadFontSetCached(opts *Options) (*text.FontSet, error) {
	load := func() (*text.FontSet, error) {
		// Clone the directories: a FontSet keeps the slice and reads it
		// lazily (family index, emoji), possibly during a later call,
		// while the caller may reuse or mutate its Options meanwhile.
		return text.LoadFontSet(slices.Clone(opts.FontDirs), opts.FontFile, opts.FontFileBold, opts.FontFileItalic, opts.FontFileBoldItalic)
	}
	if opts.OnFontUse != nil {
		fs, err := load()
		if err != nil {
			return nil, err
		}
		fs.OnUse = func(family string, bold, italic bool, path string) {
			opts.OnFontUse(FontUse{Family: family, Bold: bold, Italic: italic, Path: path})
		}
		return fs, nil
	}
	key := fontSetKey(opts)
	fontSetCache.Lock()
	fs, ok := fontSetCache.m[key]
	fontSetCache.Unlock()
	if ok {
		return fs, nil
	}
	fs, err := load()
	if err != nil {
		return nil, err
	}
	fontSetCache.Lock()
	defer fontSetCache.Unlock()
	if prev, ok := fontSetCache.m[key]; ok {
		return prev, nil // another goroutine finished first
	}
	fontSetCache.m[key] = fs
	return fs, nil
}
