//go:build asagao_js

package scripting

import (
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
