//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// TestStorageBasics drives the Web Storage API the way a page would:
// methods, property access, ordering, removal and clearing.
func TestStorageBasics(t *testing.T) {
	u, _ := url.Parse("https://example.com/page")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		localStorage.setItem("name", "asagao");
		localStorage.setItem("n", 42);
		localStorage.extra = "prop";
		console.log(localStorage.getItem("name"), localStorage.getItem("n"),
			localStorage.getItem("missing"), localStorage.length);
		console.log(localStorage.name, localStorage["extra"], localStorage.key(0), localStorage.key(2));
		console.log(Object.keys(localStorage).join(","));
		localStorage.setItem("name", "renamed");
		console.log(localStorage.key(0), localStorage.length);
		localStorage.removeItem("n");
		delete localStorage.extra;
		console.log(localStorage.length, localStorage.getItem("n"), localStorage.extra);
		console.log("name" in localStorage, "n" in localStorage, typeof localStorage.getItem);
		localStorage.setItem("getItem", "shadow?");
		console.log(typeof localStorage.getItem, localStorage.getItem("getItem"));
		sessionStorage.setItem("s", "1");
		console.log(sessionStorage.getItem("s"), localStorage.getItem("s"));
		localStorage.clear();
		console.log(localStorage.length, localStorage.getItem("name"));
	`}})
	want := []string{
		"log: asagao 42 null 3",
		"log: asagao prop name extra",
		"log: name,n,extra",
		"log: name 3",
		"log: 1 null undefined",
		"log: true false function",
		"log: function shadow?",
		"log: 1 null",
		"log: 0 null",
	}
	if got := logs.String(); got != strings.Join(want, "|") {
		t.Errorf("logs:\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
}

// TestStorageSharedAcrossSessions: localStorage lives in the store,
// so a later page (a new Session) on the same origin sees it, while
// another origin does not. sessionStorage also survives navigation
// within the same store (the tab session).
func TestStorageSharedAcrossSessions(t *testing.T) {
	store := webstorage.Memory()
	u1, _ := url.Parse("https://example.com/a")
	u2, _ := url.Parse("https://other.example/a")
	run := func(u *url.URL, src string) string {
		logs := &syncLog{}
		s := startSession(parseDoc(t, `<p>x</p>`), u, store, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
		defer s.close()
		s.run([]Script{{Name: "inline", Source: src}})
		return logs.String()
	}
	run(u1, `localStorage.setItem("k", "v1"); sessionStorage.setItem("t", "s1");`)
	if got := run(u1, `console.log(localStorage.getItem("k"), sessionStorage.getItem("t"));`); got != "log: v1 s1" {
		t.Errorf("same origin: got %s", got)
	}
	if got := run(u2, `console.log(localStorage.getItem("k"), sessionStorage.getItem("t"));`); got != "log: null null" {
		t.Errorf("other origin: got %s", got)
	}
}

// TestStorageFileOrigin: file: pages share one bucket.
func TestStorageFileOrigin(t *testing.T) {
	store := webstorage.Memory()
	u1, _ := url.Parse("file:///tmp/a.html")
	u2, _ := url.Parse("file:///var/b.html")
	run := func(u *url.URL, src string) string {
		logs := &syncLog{}
		s := startSession(parseDoc(t, `<p>x</p>`), u, store, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
		defer s.close()
		s.run([]Script{{Name: "inline", Source: src}})
		return logs.String()
	}
	run(u1, `localStorage.setItem("f", "yes");`)
	if got := run(u2, `console.log(localStorage.getItem("f"));`); got != "log: yes" {
		t.Errorf("file origin: got %s", got)
	}
}

// TestStorageQuota: an oversize value throws a QuotaExceededError
// and stores nothing.
func TestStorageQuota(t *testing.T) {
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		try {
			localStorage.setItem("big", "x".repeat(6 * 1024 * 1024));
			console.log("no throw");
		} catch (e) {
			console.log("threw:", e.name, String(e.message || e).includes("QuotaExceededError"));
		}
		console.log(localStorage.getItem("big"), localStorage.length);
	`}})
	want := "log: threw: QuotaExceededError true|log: null 0"
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// TestStoragePrototypeAndSymbol checks Object.prototype methods and
// Symbol property access through the Proxy traps.
func TestStoragePrototypeAndSymbol(t *testing.T) {
	u, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), u, webstorage.Memory(), logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		localStorage.setItem("k", "v");
		const sym = Symbol("s");
		localStorage[sym] = "ignored";
		console.log(typeof String(localStorage), localStorage.hasOwnProperty("k"), localStorage.hasOwnProperty("missing"));
		console.log("toString" in localStorage, typeof localStorage[sym], localStorage.length);
	`}})
	want := "log: string true false|log: true undefined 1"
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
