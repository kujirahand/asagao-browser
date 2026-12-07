package netload

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/cachestore"
)

func memTestEntry(body string) *cachestore.Entry {
	return &cachestore.Entry{
		URL: "http://example.com/", Status: 200,
		Header: http.Header{}, StoredAt: time.Now(), Body: []byte(body),
	}
}

func TestMemCacheBounds(t *testing.T) {
	c := newMemCache()
	// More entries than the cap: the count stays bounded and the
	// oldest are evicted.
	for i := 0; i < maxMemCacheEntries+50; i++ {
		c.put(fmt.Sprintf("k%d", i), memTestEntry("x"))
	}
	if got := len(c.items); got > maxMemCacheEntries {
		t.Fatalf("entries = %d, want <= %d", got, maxMemCacheEntries)
	}
	if _, ok := c.get("k0"); ok {
		t.Fatal("oldest entry was not evicted")
	}
	if _, ok := c.get(fmt.Sprintf("k%d", maxMemCacheEntries+49)); !ok {
		t.Fatal("newest entry missing")
	}
	// An oversized single entry is never admitted.
	big := memTestEntry(string(make([]byte, maxMemCacheEntryBytes+1)))
	c.put("big", big)
	if _, ok := c.get("big"); ok {
		t.Fatal("oversized entry admitted")
	}
	// Delete frees the entry.
	c.put("a", memTestEntry("1"))
	c.delete("a")
	if _, ok := c.get("a"); ok {
		t.Fatal("deleted entry still present")
	}
}

func TestMemCacheLRUOrder(t *testing.T) {
	c := newMemCache()
	// Five 7MB entries exceed the 32MB byte cap; the least recently
	// used is evicted. Touching "one" before the fifth put makes
	// "two" the victim instead.
	body := string(make([]byte, 7<<20))
	for _, k := range []string{"one", "two", "three", "four"} {
		c.put(k, memTestEntry(body))
	}
	if _, ok := c.get("one"); !ok {
		t.Fatal("one missing before eviction")
	}
	c.put("five", memTestEntry(body))
	if _, ok := c.get("two"); ok {
		t.Fatal("two should have been evicted (least recently used)")
	}
	if _, ok := c.get("one"); !ok {
		t.Fatal("one was touched and must survive")
	}
	if _, ok := c.get("five"); !ok {
		t.Fatal("five missing")
	}
}

func TestMemCacheOversizedPutEvictsOld(t *testing.T) {
	c := newMemCache()
	c.put("k", memTestEntry("small"))
	if _, ok := c.get("k"); !ok {
		t.Fatal("small entry missing")
	}
	big := memTestEntry(string(make([]byte, maxMemCacheEntryBytes+1)))
	c.put("k", big)
	if _, ok := c.get("k"); ok {
		t.Fatal("stale small entry survived an oversized replacement")
	}
}
