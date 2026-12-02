//go:build asagao_js

package scripting

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestEncodingAndBlobAPIs(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		// btoa / atob
		var b64 = btoa("Hello, world!");
		console.log("b64", b64, atob(b64));
		try { btoa("あ"); console.log("bad-btoa"); } catch (e) { console.log("btoa-err", e.name); }

		// structuredClone
		var orig = { a: 1, nested: [2, 3] };
		var cp = structuredClone(orig);
		orig.nested.push(99);
		console.log("clone", cp.a, cp.nested.join(","));

		// TextEncoder / TextDecoder
		var enc = new TextEncoder();
		var bytes = enc.encode("こんにちは");
		var dec = new TextDecoder("utf-8");
		console.log("encdec", enc.encoding, bytes.length, dec.decode(bytes));

		var dest = new Uint8Array(6);
		var into = enc.encodeInto("あいう", dest);
		console.log("into", into.read, into.written);

		// Blob & File
		var b = new Blob(["hello ", new Uint8Array([119, 111, 114, 108, 100])], { type: "text/plain" });
		console.log("blob", b instanceof Blob, b.size, b.type);
		var sliced = b.slice(0, 5, "text/plain");
		var f = new File(["file-body"], "note.txt", { type: "text/plain", lastModified: 12345 });
		console.log("file", f instanceof File, f instanceof Blob, f.name, f.lastModified, f.size);

		Promise.all([b.text(), sliced.text(), f.text()]).then(function(res) {
			console.log("texts", res.join("|"));
		});

		// FileReader
		var fr = new FileReader();
		fr.onload = function() {
			console.log("fr-text", fr.readyState, fr.result);
		};
		fr.readAsText(f);

		var fr2 = new FileReader();
		fr2.onload = function() {
			console.log("fr-url", fr2.result);
		};
		fr2.readAsDataURL(new Blob(["hi"], { type: "text/plain" }));
	`}})

	waitUntil(t, 2*time.Second, func() bool {
		s := ts.logs.String()
		return strings.Contains(s, "log: fr-text ") && strings.Contains(s, "log: fr-url ")
	})

	got := ts.logs.String()
	for _, want := range []string{
		"log: b64 SGVsbG8sIHdvcmxkIQ== Hello, world!",
		"log: btoa-err InvalidCharacterError",
		"log: clone 1 2,3",
		"log: encdec utf-8 15 こんにちは",
		"log: into 2 6",
		"log: blob true 11 text/plain",
		"log: file true true note.txt 12345 9",
		"log: texts hello world|hello|file-body",
		"log: fr-text 2 file-body",
		"log: fr-url data:text/plain;base64,aGk=",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestStreamsAPI(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var bl = new ByteLengthQueuingStrategy({ highWaterMark: 1024 });
		var cq = new CountQueuingStrategy({ highWaterMark: 4 });
		console.log("strat", bl.highWaterMark, bl.size(new Uint8Array(5)), cq.highWaterMark, cq.size("x"));

		// ReadableStream -> TransformStream -> WritableStream
		var rs = new ReadableStream({
			start: function(controller) {
				controller.enqueue("hello");
				controller.enqueue("world");
				controller.close();
			}
		});
		var upper = new TransformStream({
			transform: function(chunk, controller) {
				controller.enqueue(chunk.toUpperCase());
			}
		});
		var collected = [];
		var ws = new WritableStream({
			write: function(chunk) { collected.push(chunk); },
			close: function() { console.log("piped", collected.join("-")); }
		});
		rs.pipeThrough(upper).pipeTo(ws);

		// Blob.stream() + tee()
		var blob = new Blob(["abc"]);
		var branches = blob.stream().tee();
		var r1 = branches[0].getReader();
		var r2 = branches[1].getReader();
		Promise.all([r1.read(), r2.read()]).then(function(pair) {
			var dec = new TextDecoder();
			console.log("tee", dec.decode(pair[0].value), dec.decode(pair[1].value));
		});
	`}})

	waitUntil(t, 2*time.Second, func() bool {
		s := ts.logs.String()
		return strings.Contains(s, "log: piped ") && strings.Contains(s, "log: tee ")
	})

	got := ts.logs.String()
	for _, want := range []string{
		"log: strat 1024 5 4 1",
		"log: piped HELLO-WORLD",
		"log: tee abc abc",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestStreamsBackpressureAndLockRelease(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var pulls = 0;
		var src = new ReadableStream({
			pull: function(c) { pulls++; c.enqueue(pulls); }
		});
		var branches = src.tee();
		console.log("pulls-idle", pulls);
		var r1 = branches[0].getReader();
		r1.read().then(function(res) {
			console.log("b1-first", res.value);
			console.log("pulls-after-read", pulls);
		});

		// releaseLock rejects a pending read.
		var src2 = new ReadableStream({ start: function(c) {} });
		var r2 = src2.getReader();
		var pending = r2.read();
		r2.releaseLock();
		pending.then(function() {
			console.log("pending resolved");
		}, function(e) {
			console.log("pending", e.name);
		});
		// A new reader can be acquired after release.
		var r3 = src2.getReader();
		console.log("relocked", src2.locked);
		r3.releaseLock();
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: pulls-idle 1",
		"log: b1-first 1",
		"log: pending TypeError",
		"log: relocked true",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// After one branch read, only a bounded number of extra pulls may
	// have happened (no runaway draining of the source).
	for _, line := range strings.Split(got, "|") {
		if strings.HasPrefix(line, "log: pulls-after-read ") {
			var n int
			if _, err := fmt.Sscanf(line, "log: pulls-after-read %d", &n); err != nil || n > 3 {
				t.Fatalf("pulls-after-read = %q (n=%d), want <= 3", line, n)
			}
		}
	}
}

func TestWritableStreamSerializesWrites(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var order = [];
		var ws = new WritableStream({
			write: function(chunk) {
				order.push("start-" + chunk);
				if (chunk === "a") {
					// Completes a microtask later; without
					// serialization "b" would start first.
					return Promise.resolve().then(function() { order.push("end-a"); });
				}
				order.push("end-" + chunk);
			},
			close: function() { order.push("close"); }
		});
		var w = ws.getWriter();
		var p1 = w.write("a");
		var p2 = w.write("b");
		var pc = w.close();
		Promise.all([p1, p2, pc]).then(function() {
			console.log("order", order.join(","));
		});
	`}})
	waitUntil(t, 3*time.Second, func() bool {
		return strings.Contains(ts.logs.String(), "log: order ")
	})
	got := ts.logs.String()
	if !strings.Contains(got, "log: order start-a,end-a,start-b,end-b,close") {
		t.Fatalf("writes not serialized:\n%s", got)
	}
}

func TestTextDecoderStreamAndFileReaderEncoding(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var td = new TextDecoder("utf-8");
		var part1 = td.decode(new Uint8Array([0xE3, 0x81]), { stream: true });
		var part2 = td.decode(new Uint8Array([0x82]));
		console.log("streamed", JSON.stringify(part1), JSON.stringify(part2));

		var td16 = new TextDecoder("utf-16");
		// FE FF BOM + BE "a" (0x0061)
		console.log("utf16-be", td16.decode(new Uint8Array([0xFE, 0xFF, 0x00, 0x61])));

		var fr = new FileReader();
		fr.onload = function() { console.log("filereader", JSON.stringify(fr.result)); };
		fr.readAsText(new Blob([new Uint8Array([0xFF, 0xFE, 0x61, 0x00])]), "utf-16");
	`}})
	ts.waitJob(t) // initial run
	ts.waitJob(t) // FileReader completion task
	got := ts.logs.String()
	for _, want := range []string{
		`log: streamed "" "あ"`,
		"log: utf16-be a",
		`log: filereader "a"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
