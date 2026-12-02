//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func TestIndexedDBCRUDAndIndexes(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		console.log("inst", indexedDB instanceof IDBFactory);
		console.log("cmp", indexedDB.cmp(1, 2), indexedDB.cmp("a", 1), indexedDB.cmp([1, "a"], [1, "a"]));

		var req = indexedDB.open("mydb", 1);
		console.log("req-inst", req instanceof IDBOpenDBRequest, req instanceof IDBRequest);

		req.onupgradeneeded = function(e) {
			var db = e.target.result;
			console.log("upgrade", e.oldVersion, e.newVersion, db instanceof IDBDatabase);
			var store = db.createObjectStore("users", { keyPath: "id", autoIncrement: true });
			store.createIndex("by_email", "email", { unique: true });
			store.createIndex("by_tag", "tags", { multiEntry: true });
			console.log("stores", db.objectStoreNames.contains("users"), db.objectStoreNames.length);
		};

		req.onsuccess = function(e) {
			var db = e.target.result;
			var tx = db.transaction("users", "readwrite");
			var store = tx.objectStore("users");

			var r1 = store.add({ name: "Alice", email: "a@example.com", tags: ["go", "js"] });
			r1.onsuccess = function() { console.log("added1", r1.result); };

			var r2 = store.add({ name: "Bob", email: "b@example.com", tags: ["js"] });
			r2.onsuccess = function() { console.log("added2", r2.result); };

			// Duplicate unique index should error
			var rDup = store.add({ name: "Alice2", email: "a@example.com", tags: [] });
			rDup.onerror = function() { console.log("dup-err", rDup.error.name); };

			tx.oncomplete = function() {
				console.log("tx1-complete");
				var tx2 = db.transaction("users", "readonly");
				var st2 = tx2.objectStore("users");
				st2.get(1).onsuccess = function(ev) {
					console.log("get1", ev.target.result.name, ev.target.result.id);
				};
				st2.count().onsuccess = function(ev) {
					console.log("count", ev.target.result);
				};
				st2.index("by_email").get("b@example.com").onsuccess = function(ev) {
					console.log("by-email", ev.target.result.name);
				};
				st2.index("by_tag").getAll("js").onsuccess = function(ev) {
					console.log("by-tag-js", ev.target.result.map(function(u){return u.name;}).join(","));
				};
				tx2.oncomplete = function() {
					indexedDB.databases().then(function(list) {
						console.log("dbs", list.length, list[0].name, list[0].version);
						var del = indexedDB.deleteDatabase("mydb");
						del.onsuccess = function() {
							indexedDB.databases().then(function(after) {
								console.log("dbs-after-del", after.length);
							});
						};
					});
				};
			};
		};
	`}})

	waitUntil(t, 3*time.Second, func() bool {
		return strings.Contains(ts.logs.String(), "log: dbs-after-del ")
	})

	got := ts.logs.String()
	for _, want := range []string{
		"log: inst true",
		"log: cmp -1 1 0",
		"log: req-inst true true",
		"log: upgrade 0 1 true",
		"log: stores true 1",
		"log: added1 1",
		"log: added2 2",
		"log: dup-err ConstraintError",
		"log: tx1-complete",
		"log: get1 Alice 1",
		"log: count 2",
		"log: by-email Bob",
		"log: by-tag-js Alice,Bob",
		"log: dbs 1 mydb 1",
		"log: dbs-after-del 0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestIndexedDBCursorKeyRangeAndAbort(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var req = indexedDB.open("rangeDB", 1);
		req.onupgradeneeded = function(e) {
			e.target.result.createObjectStore("items");
		};
		req.onsuccess = function(e) {
			var db = e.target.result;
			var tx = db.transaction("items", "readwrite");
			var st = tx.objectStore("items");
			st.put("v10", 10);
			st.put("v20", 20);
			st.put("v30", 30);
			st.put("v40", 40);
			tx.oncomplete = function() {
				var range = IDBKeyRange.bound(15, 35);
				console.log("includes", range.includes(20), range.includes(40));

				var tx2 = db.transaction("items", "readonly");
				var seen = [];
				tx2.objectStore("items").openCursor(range, "prev").onsuccess = function(ev) {
					var cur = ev.target.result;
					if (cur) {
						seen.push(cur.key + ":" + cur.value);
						cur.continue();
					} else {
						console.log("cursor-prev", seen.join(","));
					}
				};
				tx2.oncomplete = function() {
					// Test abort rollback
					var tx3 = db.transaction("items", "readwrite");
					tx3.objectStore("items").put("v99", 99);
					tx3.abort();
					tx3.onabort = function() {
						var tx4 = db.transaction("items", "readonly");
						tx4.objectStore("items").get(99).onsuccess = function(ev) {
							console.log("after-abort", typeof ev.target.result);
						};
					};
				};
			};
		};
	`}})

	waitUntil(t, 3*time.Second, func() bool {
		return strings.Contains(ts.logs.String(), "log: after-abort ")
	})

	got := ts.logs.String()
	for _, want := range []string{
		"log: includes true false",
		"log: cursor-prev 30:v30,20:v20",
		"log: after-abort undefined",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}
