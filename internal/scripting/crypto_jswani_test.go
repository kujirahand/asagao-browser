//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// Issue #80: the basic Web Crypto surface — getRandomValues,
// randomUUID and subtle.digest.
func TestCryptoBasics(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, ``), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var a = new Uint8Array(64);
		var ret = crypto.getRandomValues(a);
		console.log("same", ret === a);
		var allZero = a.every(function(x) { return x === 0; });
		var b = new Uint8Array(64);
		crypto.getRandomValues(b);
		var sameFill = a.every(function(x, i) { return x === b[i]; });
		console.log("filled", !allZero, "differ", !sameFill);

		var buf = new Uint8Array(8);
		var view = new Uint8Array(buf.buffer, 2, 3);
		crypto.getRandomValues(view);
		console.log("offset-untouched", buf[0] === 0 && buf[1] === 0 &&
			buf[5] === 0 && buf[6] === 0 && buf[7] === 0);

		var big = new Uint32Array(4);
		crypto.getRandomValues(big);
		console.log("u32", big.some(function(x) { return x !== 0; }));

		try { crypto.getRandomValues(new Float64Array(2)); console.log("float", "no-throw"); }
		catch (e) { console.log("float", e.name); }
		try { crypto.getRandomValues(new DataView(new ArrayBuffer(4))); console.log("dv", "no-throw"); }
		catch (e) { console.log("dv", e.name); }
		try { crypto.getRandomValues(new Uint8Array(65537)); console.log("quota", "no-throw"); }
		catch (e) { console.log("quota", e.name); }
		crypto.getRandomValues(new Uint8Array(65536));
		console.log("quota-boundary", "ok");

		var u1 = crypto.randomUUID(), u2 = crypto.randomUUID();
		var re = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
		console.log("uuid", re.test(u1), u1 !== u2);
	`}})
	s.sync(func() {})
	want := strings.Join([]string{
		"log: same true",
		"log: filled true differ true",
		"log: offset-untouched true",
		"log: u32 true",
		"log: float TypeError",
		"log: dv TypeError",
		"log: quota QuotaExceededError",
		"log: quota-boundary ok",
		"log: uuid true true",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestSubtleDigest(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, ``), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		function hex(ab) {
			return Array.from(new Uint8Array(ab)).map(function(x) {
				return x.toString(16).padStart(2, "0");
			}).join("");
		}
		var abc = new Uint8Array([97, 98, 99]);
		crypto.subtle.digest("SHA-256", abc).then(function(ab) {
			console.log("sha256", ab instanceof ArrayBuffer, hex(ab));
		});
		crypto.subtle.digest({name: "sha-512"}, abc).then(function(ab) {
			console.log("sha512-len", ab.byteLength);
		});
		crypto.subtle.digest("SHA-1", abc.buffer).then(function(ab) {
			console.log("sha1", hex(ab));
		});
		crypto.subtle.digest("MD5", abc).then(function() {
			console.log("md5", "resolved");
		}, function(e) {
			console.log("md5", e.name);
		});
		crypto.subtle.digest("SHA-256", 42).then(function() {
			console.log("bad-data", "resolved");
		}, function(e) {
			console.log("bad-data", e.name);
		});
		console.log("sync-end");
	`}})
	s.sync(func() {})
	want := strings.Join([]string{
		"log: sync-end",
		"log: sha256 true ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"log: sha512-len 64",
		"log: sha1 a9993e364706816aba3e25717850c26c9cd0d89d",
		"log: md5 NotSupportedError",
		"log: bad-data TypeError",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
