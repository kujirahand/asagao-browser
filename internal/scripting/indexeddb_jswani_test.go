//go:build asagao_js

package scripting

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

func TestIndexedDBPersistsCommittedDataByOrigin(t *testing.T) {
	if !idbDiskSupported {
		t.Skip("IndexedDB disk storage is unavailable")
	}
	path := filepath.Join(t.TempDir(), "localstorage.json")
	run := func(rawURL, src, want string) {
		t.Helper()
		store, err := webstorage.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(rawURL)
		if err != nil {
			t.Fatal(err)
		}
		logs := &syncLog{}
		session := startSession(parseDoc(t, "<p>Test</p>"), u, store, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
		defer session.close()
		session.run([]Script{{Name: "test", Source: src}})
		waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logs.String(), "log: result ") })
		if !strings.Contains(logs.String(), "log: result "+want) {
			t.Fatalf("got %q, want %q", logs.String(), want)
		}
	}
	run("https://example.com/write", `
const req = indexedDB.open("notes");
req.onupgradeneeded = () => req.result.createObjectStore("notes");
req.onsuccess = () => {
  const tx = req.result.transaction("notes", "readwrite");
  tx.objectStore("notes").put({text:"検証メモ", tags:["draft"]}, 1);
  tx.oncomplete = () => {
    const aborted = req.result.transaction("notes", "readwrite");
    aborted.objectStore("notes").put({text:"do not save"}, 1).onsuccess = () => aborted.abort();
    aborted.onabort = () => console.log("result committed");
  };
};
`, "committed")
	run("https://example.com/read", `
const req = indexedDB.open("notes");
req.onupgradeneeded = () => console.log("result unexpected upgrade");
req.onsuccess = () => {
  const get = req.result.transaction("notes").objectStore("notes").get(1);
  get.onsuccess = () => console.log("result", get.result.text, get.result.tags[0]);
};
`, "検証メモ draft")
	run("https://other.example/read", `
indexedDB.databases().then(dbs => console.log("result", dbs.length));
`, "0")
}

// Overlapping readwrite transactions on one store in a single connection
// are serialized by the IndexedDB specification: both must commit, in
// creation order, even though disk persistence keeps each transaction's
// writes private until it commits.
func TestIndexedDBOverlappingReadWriteTransactionsBothCommit(t *testing.T) {
	if !idbDiskSupported {
		t.Skip("IndexedDB disk storage is unavailable")
	}
	path := filepath.Join(t.TempDir(), "localstorage.json")
	run := func(src, want string) {
		t.Helper()
		store, err := webstorage.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse("https://example.com/")
		if err != nil {
			t.Fatal(err)
		}
		logs := &syncLog{}
		session := startSession(parseDoc(t, "<p>Test</p>"), u, store, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
		defer session.close()
		session.run([]Script{{Name: "test", Source: src}})
		waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logs.String(), "log: result ") })
		if !strings.Contains(logs.String(), "log: result "+want) {
			t.Fatalf("got %q, want %q", logs.String(), want)
		}
	}
	run(`
const req = indexedDB.open("notes");
req.onupgradeneeded = () => req.result.createObjectStore("notes");
req.onsuccess = () => {
  const db = req.result;
  const tx1 = db.transaction("notes", "readwrite");
  tx1.objectStore("notes").put("from1", 1);
  const tx2 = db.transaction("notes", "readwrite");
  tx2.objectStore("notes").put("from2", 2);
  let finished = 0;
  const done = () => {
    if (++finished < 2) return;
    const st = db.transaction("notes").objectStore("notes");
    st.get(1).onsuccess = e => {
      st.get(2).onsuccess = e2 => console.log("result", e.target.result, e2.target.result);
    };
  };
  tx1.oncomplete = done;
  tx1.onabort = () => console.log("result tx1 aborted");
  tx2.oncomplete = done;
  tx2.onabort = () => console.log("result tx2 aborted");
};
`, "from1 from2")
	// Both writes survive a restart as well.
	run(`
const req = indexedDB.open("notes");
req.onsuccess = () => {
  const st = req.result.transaction("notes").objectStore("notes");
  st.get(1).onsuccess = e => {
    st.get(2).onsuccess = e2 => console.log("result", e.target.result, e2.target.result);
  };
};
`, "from1 from2")
}

// Two connections in one session: after one connection commits, the
// other connection must still be able to write and read (real browsers
// never fail a normal readwrite commit just because another connection
// committed first).
func TestIndexedDBTwoConnectionsInOneSession(t *testing.T) {
	if !idbDiskSupported {
		t.Skip("IndexedDB disk storage is unavailable")
	}
	path := filepath.Join(t.TempDir(), "localstorage.json")
	store, err := webstorage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse("https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncLog{}
	session := startSession(parseDoc(t, "<p>Test</p>"), u, store, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer session.close()
	session.run([]Script{{Name: "test", Source: `
var dbA, dbB;
var openA = indexedDB.open("notes");
openA.onupgradeneeded = () => openA.result.createObjectStore("notes");
openA.onsuccess = () => {
  dbA = openA.result;
  var openB = indexedDB.open("notes");
  openB.onsuccess = () => {
    dbB = openB.result;
    var tx = dbA.transaction("notes", "readwrite");
    tx.objectStore("notes").put("fromA", 1);
    tx.oncomplete = () => {
      var tx2 = dbB.transaction("notes", "readwrite");
      tx2.objectStore("notes").put("fromB", 2);
      tx2.onabort = () => console.log("result B aborted");
      tx2.oncomplete = () => {
        var tx3 = dbA.transaction("notes", "readwrite");
        tx3.objectStore("notes").put("fromA2", 3);
        tx3.onabort = () => console.log("result A2 aborted");
        tx3.oncomplete = () => {
          var st = dbB.transaction("notes").objectStore("notes");
          var out = [];
          st.get(1).onsuccess = e => { out.push(e.target.result); };
          st.get(2).onsuccess = e => { out.push(e.target.result); };
          st.get(3).onsuccess = e => console.log("result", out.join(" "), e.target.result);
        };
      };
    };
  };
};
`}})
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logs.String(), "log: result ") })
	if !strings.Contains(logs.String(), "log: result fromA fromB fromA2") {
		t.Fatalf("got %q, want both connections to commit", logs.String())
	}
}

// Two sessions sharing one profile (the asagao equivalent of two tabs,
// or a page and an iframe with separate runtimes) hold independent
// in-memory connections. Session A opens the database, session B opens
// it and commits, and then session A commits again. In a real browser
// A's commit succeeds against the latest committed state; asagao used
// to abort it with "IndexedDB changed in another connection" (Issue
// #836).
func TestIndexedDBSecondSessionCommitDoesNotBreakFirst(t *testing.T) {
	if !idbDiskSupported {
		t.Skip("IndexedDB disk storage is unavailable")
	}
	path := filepath.Join(t.TempDir(), "localstorage.json")
	openSession := func() (*jswaniSession, *syncLog) {
		t.Helper()
		store, err := webstorage.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse("https://example.com/")
		if err != nil {
			t.Fatal(err)
		}
		logs := &syncLog{}
		s := startSession(parseDoc(t, "<p>Test</p>"), u, store, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
		t.Cleanup(s.close)
		return s, logs
	}
	a, logsA := openSession()
	a.run([]Script{{Name: "a1", Source: `
var dbA;
var reqA = indexedDB.open("notes");
reqA.onupgradeneeded = () => reqA.result.createObjectStore("notes");
reqA.onsuccess = () => {
  dbA = reqA.result;
  var tx = dbA.transaction("notes", "readwrite");
  tx.objectStore("notes").put("fromA", 1);
  tx.oncomplete = () => console.log("a-ready done");
  tx.onabort = () => console.log("a-ready aborted");
};
`}})
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logsA.String(), "a-ready") })
	if !strings.Contains(logsA.String(), "a-ready done") {
		t.Fatalf("session A setup failed: %q", logsA.String())
	}
	b, logsB := openSession()
	b.run([]Script{{Name: "b1", Source: `
var reqB = indexedDB.open("notes");
reqB.onsuccess = () => {
  var tx = reqB.result.transaction("notes", "readwrite");
  tx.objectStore("notes").put("fromB", 2);
  tx.oncomplete = () => console.log("b-ready done");
  tx.onabort = () => console.log("b-ready aborted");
};
`}})
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logsB.String(), "b-ready") })
	if !strings.Contains(logsB.String(), "b-ready done") {
		t.Fatalf("session B setup failed: %q", logsB.String())
	}
	// A's in-memory snapshot is now stale on disk. Its next commit must
	// still succeed and must not lose B's write.
	a.run([]Script{{Name: "a2", Source: `
var tx2 = dbA.transaction("notes", "readwrite");
tx2.objectStore("notes").put("fromA2", 3);
tx2.onabort = () => console.log("result A2 aborted");
tx2.oncomplete = () => {
  var st = dbA.transaction("notes").objectStore("notes");
  var out = [];
  st.get(2).onsuccess = e => { out.push(e.target.result); };
  st.get(3).onsuccess = e => console.log("result A2 complete", out.join(" "), e.target.result);
};
`}})
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logsA.String(), "log: result ") })
	if !strings.Contains(logsA.String(), "log: result A2 complete fromB fromA2") {
		t.Fatalf("session A second commit failed or its view was not refreshed: %q", logsA.String())
	}
	c, logsC := openSession()
	c.run([]Script{{Name: "c1", Source: `
var reqC = indexedDB.open("notes");
reqC.onsuccess = () => {
  var st = reqC.result.transaction("notes").objectStore("notes");
  var out = [];
  st.get(1).onsuccess = e => { out.push(e.target.result); };
  st.get(2).onsuccess = e => { out.push(e.target.result); };
  st.get(3).onsuccess = e => console.log("result", out.join(" "), e.target.result);
};
`}})
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logsC.String(), "log: result ") })
	if !strings.Contains(logsC.String(), "log: result fromA fromB fromA2") {
		t.Fatalf("merged data wrong: %q", logsC.String())
	}
}

// commitIDBWithMerge at the Go level: a stale readwrite transaction
// merges onto the newest disk state (here two generations newer: the
// other connection updated one key and deleted another, neither of
// which this transaction touched), while a version mismatch and a
// database deleted by the other connection keep the strict error.
func TestCommitIDBWithMerge(t *testing.T) {
	if !idbDiskSupported {
		t.Skip("IndexedDB disk storage is unavailable")
	}
	mkDB := func(recs ...idbRecord) *idbDatabaseData {
		st := &idbStoreData{name: "notes", indexes: map[string]*idbIndexData{}}
		st.records = append(st.records, recs...)
		return &idbDatabaseData{name: "notes", version: 1,
			stores: map[string]*idbStoreData{"notes": st}, storeOrder: []string{"notes"}}
	}
	dir := t.TempDir()
	base := mkDB(idbRecord{key: float64(1), val: "v0"}, idbRecord{key: float64(9), val: "gone"})
	if err := commitIDB(dir, base, false); err != nil {
		t.Fatal(err)
	}
	// This transaction's working state, started from base: it only
	// adds key 3. Its snapshot is base's store contents.
	work := mkDB(idbRecord{key: float64(1), val: "v0"}, idbRecord{key: float64(3), val: "mine"},
		idbRecord{key: float64(9), val: "gone"})
	work.revision = base.revision
	snap := mkDB(idbRecord{key: float64(1), val: "v0"}, idbRecord{key: float64(9), val: "gone"}).stores["notes"].snapshot()
	scope := map[string]bool{"notes": true}
	// Two newer generations from another connection: key 1 updated,
	// key 9 deleted, key 2 added.
	gen1 := mkDB(idbRecord{key: float64(1), val: "v1"}, idbRecord{key: float64(9), val: "gone"})
	gen1.revision = base.revision
	if err := commitIDB(dir, gen1, false); err != nil {
		t.Fatal(err)
	}
	gen2 := mkDB(idbRecord{key: float64(1), val: "v1"}, idbRecord{key: float64(2), val: "theirs"})
	gen2.revision = gen1.revision
	if err := commitIDB(dir, gen2, false); err != nil {
		t.Fatal(err)
	}
	if err := commitIDBWithMerge(dir, work, map[string]idbStoreSnapshot{"notes": snap}, scope, "readwrite"); err != nil {
		t.Fatalf("merge commit: %v", err)
	}
	got, err := loadIDB(idbFile(dir, "notes"))
	if err != nil || got == nil {
		t.Fatalf("load merged: %v (%v)", got, err)
	}
	byKey := map[float64]string{}
	for _, r := range got.stores["notes"].records {
		byKey[r.key.(float64)] = r.val.(string)
	}
	want := map[float64]string{1: "v1", 2: "theirs", 3: "mine"}
	if len(byKey) != len(want) {
		t.Fatalf("merged records = %v, want %v", byKey, want)
	}
	for k, v := range want {
		if byKey[k] != v {
			t.Fatalf("merged records = %v, want %v", byKey, want)
		}
	}
	// A versionchange transaction never merges.
	vc := mkDB(idbRecord{key: float64(1), val: "v0"})
	vc.version = 2
	vc.revision = base.revision
	if err := commitIDBWithMerge(dir, vc, map[string]idbStoreSnapshot{"notes": snap}, scope, "versionchange"); err == nil {
		t.Fatal("versionchange merged onto a moved base")
	}
	// A version mismatch refuses the merge and leaves the file alone.
	stale := mkDB(idbRecord{key: float64(1), val: "v0"})
	stale.version = 5
	stale.revision = base.revision
	if err := commitIDBWithMerge(dir, stale, map[string]idbStoreSnapshot{"notes": snap}, scope, "readwrite"); err == nil {
		t.Fatal("version mismatch merged")
	}
	// A database deleted by the other connection refuses the merge.
	dir2 := t.TempDir()
	lonely := mkDB(idbRecord{key: float64(1), val: "v0"})
	if err := commitIDB(dir2, lonely, false); err != nil {
		t.Fatal(err)
	}
	rev := lonely.revision
	if err := os.Remove(idbFile(dir2, "notes")); err != nil {
		t.Fatal(err)
	}
	orphan := mkDB(idbRecord{key: float64(1), val: "v0"}, idbRecord{key: float64(2), val: "x"})
	orphan.revision = rev
	osnap := mkDB(idbRecord{key: float64(1), val: "v0"}).stores["notes"].snapshot()
	if err := commitIDBWithMerge(dir2, orphan, map[string]idbStoreSnapshot{"notes": osnap}, scope, "readwrite"); err == nil {
		t.Fatal("commit onto a deleted database merged")
	}
	if got, err := loadIDB(idbFile(dir2, "notes")); err != nil || got != nil {
		t.Fatalf("deleted database resurrected: %+v, %v", got, err)
	}
}

func TestIndexedDBRejectsStaleDiskCommit(t *testing.T) {
	if !idbDiskSupported {
		t.Skip("IndexedDB disk storage is unavailable")
	}
	dir := t.TempDir()
	db := &idbDatabaseData{name: "notes", version: 1}
	if err := commitIDB(dir, db, false); err != nil {
		t.Fatal(err)
	}
	stale := *db
	db.version++
	if err := commitIDB(dir, db, false); err != nil {
		t.Fatal(err)
	}
	if err := commitIDB(dir, &stale, true); err == nil {
		t.Fatal("stale connection deleted a newer database")
	}
	if got, err := loadIDB(idbFile(dir, db.name)); err != nil || got == nil || got.version != 2 {
		t.Fatalf("database = %+v, %v; want version 2", got, err)
	}
}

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

			// Duplicate unique index should error; canceling the
			// error event keeps the transaction alive (spec behavior).
			var rDup = store.add({ name: "Alice2", email: "a@example.com", tags: [] });
			rDup.onerror = function(e) { e.preventDefault(); console.log("dup-err", rDup.error.name); };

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

func TestIndexedDBSpecFixes(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		// Non-integer version must be a TypeError.
		try { indexedDB.open("badver", 1.5); console.log("ver accepted"); }
		catch (e) { console.log("ver", e.name); }

		var req = indexedDB.open("specdb", 1);
		req.onupgradeneeded = function(e) {
			var db = e.target.result;
			var st = db.createObjectStore("items", { keyPath: "id" });
			st.createIndex("by_g", "g", { unique: false });
			// Compound keyPath + autoIncrement is InvalidAccessError.
			try {
				db.createObjectStore("bad", { keyPath: ["a", "b"], autoIncrement: true });
				console.log("compound accepted");
			} catch (e2) { console.log("compound", e2.name); }
		};
		req.onsuccess = function(e) {
			var db = e.target.result;
			// Seed two records.
			var tx = db.transaction("items", "readwrite");
			var store = tx.objectStore("items");
			store.put({ id: 1, g: "x" });
			store.put({ id: 2, g: "x" });
			tx.oncomplete = function() {
				// get/delete without a key throw DataError synchronously.
				var tx2 = db.transaction("items", "readwrite");
				var s2 = tx2.objectStore("items");
				try { s2.get(); console.log("get accepted"); }
				catch (e3) { console.log("get-nokey", e3.name); }
				try { s2.delete(); console.log("delete accepted"); }
				catch (e4) { console.log("delete-nokey", e4.name); }
				// Cyclic value cannot be stored.
				var cyc = { id: 9 }; cyc.self = cyc;
				try { s2.put(cyc); console.log("cyclic accepted"); }
				catch (e5) { console.log("cyclic", e5.name); }
				tx2.oncomplete = function() {
					// Rollback: first put succeeds, second violates a
					// unique index without preventDefault -> abort.
					var tx3 = db.transaction("items", "readwrite");
					var s3 = tx3.objectStore("items");
					s3.createIndex; // no-op reference
					var idxTx = db.transaction("items", "readwrite");
					idxTx.oncomplete = function() {};
					var txu = db.transaction("items", "readwrite");
					var su = txu.objectStore("items");
					su.put({ id: 3, g: "y" });
					var dup = su.add({ id: 3, g: "z" });
					dup.onerror = function() { console.log("rollback-dup", dup.error.name); };
					txu.onabort = function() {
						console.log("tx-aborted", txu.error ? txu.error.name : "none");
						var tx4 = db.transaction("items", "readonly");
						var s4 = tx4.objectStore("items");
						s4.count().onsuccess = function(ev) {
							console.log("count-after-abort", ev.target.result);
						};
						s4.get(3).onsuccess = function(ev) {
							console.log("get3-after-abort", ev.target.result === undefined ? "missing" : "present");
						};
					};
					txu.oncomplete = function() { console.log("txu-completed-unexpectedly"); };
				};
			};
		};
	`}})
	waitUntil(t, 3*time.Second, func() bool {
		return strings.Contains(ts.logs.String(), "log: get3-after-abort ")
	})
	got := ts.logs.String()
	for _, want := range []string{
		"log: ver TypeError",
		"log: compound InvalidAccessError",
		"log: get-nokey DataError",
		"log: delete-nokey DataError",
		"log: cyclic DataCloneError",
		"log: rollback-dup ConstraintError",
		"log: tx-aborted ConstraintError",
		"log: count-after-abort 2",
		"log: get3-after-abort missing",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
	if strings.Contains(got, "txu-completed-unexpectedly") {
		t.Errorf("aborted transaction fired complete:\n%s", got)
	}
}

func TestIndexedDBCursorUpdateKeyAndUniqueIndexCreation(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var req = indexedDB.open("curdb", 1);
		req.onupgradeneeded = function(e) {
			e.target.result.createObjectStore("items", { keyPath: "id" });
		};
		req.onsuccess = function(e) {
			var db = e.target.result;
			var tx = db.transaction("items", "readwrite");
			var store = tx.objectStore("items");
			store.put({ id: 1, v: "a" });
			store.put({ id: 2, v: "b" });
			tx.oncomplete = function() {
				var tx2 = db.transaction("items", "readwrite");
				var s2 = tx2.objectStore("items");
				s2.openCursor().onsuccess = function(ev) {
					var cur = ev.target.result;
					if (!cur) { return; }
					if (cur.key === 1) {
						try {
							cur.update({ id: 99, v: "moved" });
							console.log("update-mismatch accepted");
						} catch (e2) { console.log("update-mismatch", e2.name); }
						cur.update({ id: 1, v: "a2" });
					}
					cur.continue();
				};
				tx2.oncomplete = function() {
					var tx3 = db.transaction("items", "readonly");
					tx3.objectStore("items").get(1).onsuccess = function(ev) {
						console.log("after-update", ev.target.result.v);
					};
					tx3.objectStore("items").count().onsuccess = function(ev) {
						console.log("count", ev.target.result);
						// A unique index created over existing
						// duplicated values must fail at creation.
						var r0 = indexedDB.open("uidx", 1);
						r0.onupgradeneeded = function(e0) {
							e0.target.result.createObjectStore("s", { keyPath: "id" });
						};
						r0.onsuccess = function(e0) {
							var db0 = e0.target.result;
							var t0 = db0.transaction("s", "readwrite");
							var s0 = t0.objectStore("s");
							s0.put({ id: 1, v: "x" });
							s0.put({ id: 2, v: "x" });
							t0.oncomplete = function() {
								db0.close();
								var req2 = indexedDB.open("uidx", 2);
								req2.onupgradeneeded = function(e2) {
									var us = e2.target.transaction.objectStore("s");
									try {
										us.createIndex("by_v", "v", { unique: true });
										console.log("unique-index accepted");
									} catch (e3) { console.log("unique-index", e3.name); }
								};
								req2.onsuccess = function() { console.log("v2-opened"); };
							};
						};
					};
				};
			};
		};
	`}})
	waitUntil(t, 3*time.Second, func() bool {
		got := ts.logs.String()
		return strings.Contains(got, "log: unique-index ") || strings.Contains(got, "log: unique-index accepted")
	})
	got := ts.logs.String()
	for _, want := range []string{
		"log: update-mismatch DataError",
		"log: after-update a2",
		"log: count 2",
		"log: unique-index ConstraintError",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}
