package css

import (
	"container/list"
	"crypto/sha256"
	"strconv"
	"strings"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/warn"
)

// A parsed-stylesheet cache (Issue #482 Q6). A site's shared external
// stylesheet is re-parsed on every page load; parsing a 400KB sheet
// costs ~20ms. The cache stores one sheet's parse in a
// document-independent form and replays it into the caller's
// sheetState, so a repeat parse is a slice copy and a layer remap.
//
// The parse of one sheet is NOT self-contained: the parser registers
// @layer names, @font-face rules, @page contributions and @property
// registrations into a sheetState shared by all of a document's
// sheets, in encounter order, and a rule's layer field is an ID in
// that shared registry. The cached entry therefore keeps the parse
// against a FRESH sheetState (local layer IDs plus the local layer
// name list), and replaying re-registers everything into the real
// state in the same order a direct parse would have, remapping layer
// IDs as it goes. Anonymous layers are renamed on replay from the
// real state's counter, exactly as the parser generates them.
// Warnings the parse emitted are captured and replayed into the
// caller's collector (which dedupes, so replay is exact).
//
// Safety: cached rule slices (decls, selectors) are shared with the
// copies handed out, so nothing downstream may mutate them; the
// cascade only reads them (it rewrites layer and sheet on the rule
// structs themselves, which are copied). FontFace and Page values
// are copied by the replay appends and merges.

const (
	maxSheetCacheEntries  = 64
	maxSheetCacheSrcBytes = 16 << 20
	maxSheetCacheEntrySrc = 2 << 20
)

type sheetCacheKey struct {
	hash  [32]byte
	media Media
}

type namedPageContrib struct {
	name string
	page Page
}

type sheetCacheEntry struct {
	rules     []rule // layer fields hold cache-local layer IDs
	layers    []string
	faces     []FontFace
	keyframes []string
	named     []namedPageContrib
	props     map[string]propRegistration
	page      Page
	warns     []warn.Warning
	srcLen    int
}

type sheetCache struct {
	mu    sync.Mutex
	items map[sheetCacheKey]*list.Element
	order *list.List // front = most recently used; elements hold sheetCacheKV
	bytes int
}

type sheetCacheKV struct {
	key   sheetCacheKey
	entry *sheetCacheEntry
}

var parsedSheets = &sheetCache{
	items: map[sheetCacheKey]*list.Element{},
	order: list.New(),
}

func (c *sheetCache) get(key sheetCacheKey) (*sheetCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(sheetCacheKV).entry, true
}

func (c *sheetCache) put(key sheetCacheKey, e *sheetCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.bytes -= el.Value.(sheetCacheKV).entry.srcLen
		el.Value = sheetCacheKV{key: key, entry: e}
		c.bytes += e.srcLen
		c.order.MoveToFront(el)
		return
	}
	el := c.order.PushFront(sheetCacheKV{key: key, entry: e})
	c.items[key] = el
	c.bytes += e.srcLen
	for len(c.items) > maxSheetCacheEntries || c.bytes > maxSheetCacheSrcBytes {
		back := c.order.Back()
		if back == nil {
			break
		}
		kv := back.Value.(sheetCacheKV)
		delete(c.items, kv.key)
		c.order.Remove(back)
		c.bytes -= kv.entry.srcLen
	}
}

// sheetCacheEnabled gates the cache; tests turn it off to produce a
// direct-parse reference to compare cached runs against.
var sheetCacheEnabled = true

// parseSheetCached parses one sheet into st, using the parsed-sheet
// cache when possible. The result is identical to calling
// parseSheetState with st directly, including st's new registrations
// and the warnings added to w.
func parseSheetCached(text string, w *warn.Collector, media *Media, st *sheetState) ([]rule, Page) {
	if !sheetCacheEnabled || len(text) > maxSheetCacheEntrySrc {
		return parseSheetState(stripComments(text), w, media, 1, st, parseCtx{})
	}
	key := sheetCacheKey{hash: sha256.Sum256([]byte(text)), media: *media}
	if ent, ok := parsedSheets.get(key); ok {
		return ent.replay(w, st)
	}
	local := newSheetState()
	wc := &warn.Collector{}
	rules, pg := parseSheetState(stripComments(text), wc, media, 1, local, parseCtx{})
	ent := &sheetCacheEntry{
		rules:     rules,
		layers:    append([]string(nil), local.layers...),
		faces:     append([]FontFace(nil), local.fontFaces...),
		keyframes: append([]string(nil), local.keyframes...),
		props:     local.props,
		page:      pg,
		warns:     wc.Sorted(),
		srcLen:    len(text),
	}
	for name, p := range local.namedPages {
		ent.named = append(ent.named, namedPageContrib{name: name, page: p})
	}
	parsedSheets.put(key, ent)
	return ent.replay(w, st)
}

// replay applies a cached parse to st and returns the rules (with
// layer IDs remapped into st's registry) and the @page contribution.
func (e *sheetCacheEntry) replay(w *warn.Collector, st *sheetState) ([]rule, Page) {
	idmap := make([]int, len(e.layers)+1)
	// Anonymous layers are named "\x00anon<N>" from a counter in the
	// state, possibly as one segment of a nested path
	// ("parent.\x00anon1"). Each distinct cache-local anonymous
	// segment is renamed to a fresh number from the real counter, in
	// registration order, exactly as the parser would have generated
	// it; the map keeps one local segment consistent within a replay.
	anonSegs := map[string]string{}
	for i, name := range e.layers {
		if strings.Contains(name, "\x00anon") {
			segs := strings.Split(name, ".")
			for j, seg := range segs {
				if !strings.HasPrefix(seg, "\x00anon") {
					continue
				}
				fresh, ok := anonSegs[seg]
				if !ok {
					st.anon++
					fresh = "\x00anon" + strconv.Itoa(st.anon)
					anonSegs[seg] = fresh
				}
				segs[j] = fresh
			}
			name = strings.Join(segs, ".")
		}
		idmap[i+1] = st.layerID(name)
	}
	st.fontFaces = append(st.fontFaces, e.faces...)
	st.keyframes = append(st.keyframes, e.keyframes...)
	if len(e.named) > 0 {
		if st.namedPages == nil {
			st.namedPages = map[string]Page{}
		}
		for _, nc := range e.named {
			p := st.namedPages[nc.name]
			p.merge(nc.page)
			st.namedPages[nc.name] = p
		}
	}
	for name, reg := range e.props {
		st.props[name] = reg
	}
	rules := make([]rule, len(e.rules))
	for i, r := range e.rules {
		if r.layer != unlayeredRank && r.layer > 0 && r.layer < len(idmap) {
			r.layer = idmap[r.layer]
		}
		rules[i] = r
	}
	for _, wn := range e.warns {
		// Add is the collector's only aggregation entry point, and a
		// stored warning may aggregate several occurrences in the
		// sheet (e.g. the same unsupported property in two rules):
		// replay each occurrence so the count survives.
		for i := 0; i < wn.Count; i++ {
			w.Add(wn.Kind, wn.Key, wn.Message)
		}
	}
	return rules, e.page
}
