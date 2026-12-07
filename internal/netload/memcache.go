package netload

import (
	"container/list"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/cachestore"
)

// Bounds for the in-memory layer in front of the disk cache. The disk
// store remains the source of truth across processes; this layer only
// avoids re-reading and re-parsing entries within one process (repeat
// visits, back/forward, the same subresource used by several pages).
// The scope is deliberately per-process, like a browser's memory
// cache: an invalidation or update made by ANOTHER process sharing
// the cache directory is not seen here until the entry is evicted,
// while every invalidation in this process drops both layers.
const (
	maxMemCacheBytes   = 32 << 20
	maxMemCacheEntries = 256
	// A single entry larger than this is disk-only, so one huge
	// response cannot flush the whole memory layer.
	maxMemCacheEntryBytes = 8 << 20
)

// memCache is a small LRU of cache entries keyed like the disk store.
// Entries are shared pointers: a stored entry is never mutated after
// it is put (revalidation stores a fresh entry), so the disk and
// memory layers can hold the same value safely.
type memCache struct {
	mu    sync.Mutex
	items map[string]*list.Element
	order *list.List // front = most recently used; elements hold memEntry
	bytes int
}

type memEntry struct {
	key   string
	entry *cachestore.Entry
	size  int // entrySize at put time; the unit bytes is counted in
}

// entrySize estimates an entry's memory footprint: the body plus the
// key, URL and header names and values, so maxMemCacheBytes bounds
// more than just bodies.
func entrySize(key string, e *cachestore.Entry) int {
	n := len(key) + len(e.URL) + len(e.Body)
	for name, values := range e.Header {
		n += len(name)
		for _, v := range values {
			n += len(v)
		}
	}
	return n
}

func newMemCache() *memCache {
	return &memCache{
		items: map[string]*list.Element{},
		order: list.New(),
	}
}

func (c *memCache) get(key string) (*cachestore.Entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(memEntry).entry, true
}

func (c *memCache) put(key string, e *cachestore.Entry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(e.Body) > maxMemCacheEntryBytes {
		// Disk-only, and any older memory copy of this key must go:
		// leaving it would keep serving the previous response.
		c.deleteLocked(key)
		return
	}
	size := entrySize(key, e)
	if el, ok := c.items[key]; ok {
		c.bytes -= el.Value.(memEntry).size
		el.Value = memEntry{key: key, entry: e, size: size}
		c.bytes += size
		c.order.MoveToFront(el)
	} else {
		el := c.order.PushFront(memEntry{key: key, entry: e, size: size})
		c.items[key] = el
		c.bytes += size
	}
	for len(c.items) > maxMemCacheEntries || c.bytes > maxMemCacheBytes {
		back := c.order.Back()
		if back == nil {
			break
		}
		me := back.Value.(memEntry)
		delete(c.items, me.key)
		c.order.Remove(back)
		c.bytes -= me.size
	}
}

func (c *memCache) delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deleteLocked(key)
}

func (c *memCache) deleteLocked(key string) {
	if el, ok := c.items[key]; ok {
		c.bytes -= el.Value.(memEntry).size
		delete(c.items, key)
		c.order.Remove(el)
	}
}
