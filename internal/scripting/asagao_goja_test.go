//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/bookmarks"
)

// Issue #238: window.asagao.bookmarks on the internal bookmarks page.
func TestAsagaoBookmarksAPI(t *testing.T) {
	store, err := bookmarks.Open("")
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncLog{}
	doc := parseDoc(t, ``)
	s := newSessionBookmarks(doc, nil, nil, logs.add, store).(*gojaSession)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		console.log("version", window.asagao.version);
		(async function() {
			await window.asagao.bookmarks.add({title: "Example", url: "https://example.com/"});
			await window.asagao.bookmarks.add({title: "Dup", url: "https://example.com/"});
			await window.asagao.bookmarks.add({title: "Two", url: "https://example.org/"});
			var items = await window.asagao.bookmarks.list();
			console.log("count", items.length);
			console.log("first", items[0].title, items[0].url, typeof items[0].addedAt);
			console.log("contains", await window.asagao.bookmarks.contains("https://example.org/"),
				await window.asagao.bookmarks.contains("https://missing.example/"));
			await window.asagao.bookmarks.update("https://example.org/", {title: "Renamed"});
			await window.asagao.bookmarks.remove("https://example.com/");
			items = await window.asagao.bookmarks.list();
			console.log("after", items.length, items[0].title);
			try {
				await window.asagao.bookmarks.add({});
				console.log("bad-add", "no-throw");
			} catch (e) {
				console.log("bad-add", "rejected");
			}
		})();
	`}})
	s.sync(func() {})
	// Promise continuations are microtasks of the run job; give the loop
	// a chance to drain them before reading the log.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(logs.String(), "bad-add") {
			break
		}
		s.sync(func() {})
		time.Sleep(10 * time.Millisecond)
	}
	want := strings.Join([]string{
		"log: version 1",
		"log: count 2",
		"log: first Example https://example.com/ string",
		"log: contains true false",
		"log: after 1 Renamed",
		"log: bad-add rejected",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
	if got := store.List(); len(got) != 1 || got[0].Title != "Renamed" {
		t.Errorf("store after API calls: %+v", got)
	}
}

// The API must not leak into ordinary pages: a plain session has no
// window.asagao at all.
func TestAsagaoAbsentOnOrdinaryPages(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, ``), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `console.log("asagao", typeof window.asagao);`}})
	s.sync(func() {})
	if got, want := logs.String(), "log: asagao undefined"; got != want {
		t.Errorf("logs: got %s, want %s", got, want)
	}
}
