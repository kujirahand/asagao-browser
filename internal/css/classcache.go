package css

import "sync"

// Limits of classTokenCache: class attributes longer than
// classCacheMaxLen are never cached, and the cache is cleared once it
// holds classCacheMaxEntries entries, so it cannot grow without bound.
const (
	classCacheMaxLen     = 4096
	classCacheMaxEntries = 8192
)

// classTokenCache maps a class attribute string to the set of its
// whitespace-separated tokens, split exactly as scanWords splits them
// (Issue #739). Concurrent cascades share it, so mu guards sets.
type classTokenCache struct {
	mu   sync.RWMutex
	sets map[string]map[string]struct{}
}

var classTokens = &classTokenCache{sets: map[string]map[string]struct{}{}}

// get returns the token set of have. ok is false when have is too long to
// cache; the caller then scans have itself. The returned map is shared
// and must not be modified.
func (c *classTokenCache) get(have string) (set map[string]struct{}, ok bool) {
	if len(have) > classCacheMaxLen {
		return nil, false
	}
	c.mu.RLock()
	set, ok = c.sets[have]
	c.mu.RUnlock()
	if ok {
		return set, true
	}
	set = map[string]struct{}{}
	scanWords(have, func(w string) bool {
		set[w] = struct{}{}
		return true
	})
	c.mu.Lock()
	if prev, hit := c.sets[have]; hit {
		set = prev // another goroutine stored it first
	} else {
		if len(c.sets) >= classCacheMaxEntries {
			c.sets = map[string]map[string]struct{}{}
		}
		c.sets[have] = set
	}
	c.mu.Unlock()
	return set, true
}

// size reports the number of cached entries (for tests).
func (c *classTokenCache) size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.sets)
}
