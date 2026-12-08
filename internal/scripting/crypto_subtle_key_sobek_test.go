//go:build asagao_js

package scripting

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
	"time"
)

// Issue #569: the DPoP-sized slice of SubtleCrypto — ECDSA P-256
// generateKey, exportKey("jwk") and sign (SHA-256, raw R||S).
// API clients (Mercari) build a DPoP proof for every request with
// exactly these three calls.
func TestSubtleKeyOps(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, ``), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var subtle = crypto.subtle;
		console.log("surface", typeof subtle.generateKey, typeof subtle.exportKey,
			typeof subtle.sign, typeof subtle.importKey, typeof subtle.verify,
			typeof CryptoKey);
		var data = new TextEncoder().encode("dpop-proof");
		subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, false, ["sign", "verify"])
		.then(function(pair) {
			console.log("pair", pair.publicKey.type, pair.privateKey.type,
				pair.publicKey instanceof CryptoKey, pair.privateKey instanceof CryptoKey);
			console.log("props", pair.publicKey.algorithm.name,
				pair.publicKey.algorithm.namedCurve,
				pair.privateKey.extractable, pair.publicKey.extractable,
				pair.privateKey.usages.join(","), pair.publicKey.usages.join(","));
			return subtle.exportKey("jwk", pair.publicKey).then(function(jwk) {
				console.log("jwk", jwk.kty, jwk.crv, jwk.x.length, jwk.y.length,
					"d" in jwk, jwk.ext, jwk.key_ops.join(","));
				return pair;
			});
		}).then(function(pair) {
			return subtle.sign({name: "ECDSA", hash: "SHA-256"}, pair.privateKey, data)
			.then(function(sig) {
				console.log("sign", sig instanceof ArrayBuffer, sig.byteLength);
				return pair;
			});
		}).then(function(pair) {
			return subtle.sign({name: "ECDSA", hash: {name: "SHA-256"}}, pair.privateKey, data)
			.then(function(sig) { console.log("sign-objhash", sig.byteLength); return pair; });
		}).then(function(pair) {
			return subtle.exportKey("jwk", pair.privateKey).then(function() {
				console.log("export-priv-nonext", "resolved");
			}, function(e) { console.log("export-priv-nonext", e.name); });
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, true, ["sign"])
			.then(function(pair) {
				return subtle.exportKey("jwk", pair.privateKey);
			}).then(function(jwk) {
				console.log("jwk-priv", jwk.d.length, jwk.x.length, jwk.ext,
					jwk.key_ops.join(","));
			});
		}).then(function() {
			return subtle.generateKey({name: "RSA-OAEP"}, true, ["encrypt"]).then(function() {
				console.log("rsa", "resolved");
			}, function(e) { console.log("rsa", e.name, e instanceof DOMException); });
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-384"}, true, ["sign"]).then(function() {
				console.log("p384", "resolved");
			}, function(e) { console.log("p384", e.name); });
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, true, []).then(function() {
				console.log("empty-usages", "resolved");
			}, function(e) { console.log("empty-usages", e.name); });
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, true, ["encrypt"]).then(function() {
				console.log("bad-usage", "resolved");
			}, function(e) { console.log("bad-usage", e.name); });
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, true, ["sign"])
			.then(function(pair) {
				return subtle.exportKey("raw", pair.publicKey).then(function() {
					console.log("raw-format", "resolved");
				}, function(e) { console.log("raw-format", e.name); });
			});
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, true, ["sign"])
			.then(function(pair) {
				return subtle.sign({name: "ECDSA", hash: "SHA-384"}, pair.privateKey, data)
				.then(function() {
					console.log("sha384", "resolved");
				}, function(e) { console.log("sha384", e.name); });
			});
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, true, ["sign", "verify"])
			.then(function(pair) {
				return subtle.sign({name: "ECDSA", hash: "SHA-256"}, pair.publicKey, data)
				.then(function() {
					console.log("sign-pubkey", "resolved");
				}, function(e) { console.log("sign-pubkey", e.name); });
			});
		}).then(function() {
			return subtle.exportKey("jwk", {not: "a key"}).then(function() {
				console.log("export-nonkey", "resolved");
			}, function(e) { console.log("export-nonkey", e.name); });
		}).then(function() {
			return subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, false, ["sign"])
			.then(function(pair) {
				pair.privateKey.extractable = true;
				pair.privateKey.type = "public";
				console.log("readonly", pair.privateKey.extractable, pair.privateKey.type);
			});
		}).then(function() {
			console.log("chain-end");
		});
	`}})
	s.sync(func() {})
	want := strings.Join([]string{
		"log: surface function function function undefined undefined function",
		"log: pair public private true true",
		"log: props ECDSA P-256 false true sign verify",
		"log: jwk EC P-256 43 43 false true verify",
		"log: sign true 64",
		"log: sign-objhash 64",
		"log: export-priv-nonext InvalidAccessError",
		"log: jwk-priv 43 43 true sign",
		"log: rsa NotSupportedError true",
		"log: p384 NotSupportedError",
		"log: empty-usages SyntaxError",
		"log: bad-usage SyntaxError",
		"log: raw-format NotSupportedError",
		"log: sha384 NotSupportedError",
		"log: sign-pubkey InvalidAccessError",
		"log: export-nonkey InvalidAccessError",
		"log: readonly false private",
		"log: chain-end",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// TestSubtleSignVerifiesInGo runs the DPoP flow in the page, then
// checks the signature on the Go side: the JWK coordinates must be
// the public key that verifies the raw R||S signature.
func TestSubtleSignVerifiesInGo(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, ``), nil, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var data = new TextEncoder().encode("verify-me");
		crypto.subtle.generateKey({name: "ECDSA", namedCurve: "P-256"}, true, ["sign", "verify"])
		.then(function(pair) {
			return crypto.subtle.exportKey("jwk", pair.publicKey).then(function(jwk) {
				globalThis.__jwk = jwk;
				return crypto.subtle.sign({name: "ECDSA", hash: "SHA-256"}, pair.privateKey, data);
			});
		}).then(function(sig) {
			globalThis.__sig = Array.from(new Uint8Array(sig));
		});
	`}})
	var jwkX, jwkY string
	var sig []byte
	s.sync(func() {
		jwk := s.vm.Get("__jwk").Export().(map[string]interface{})
		jwkX, jwkY = jwk["x"].(string), jwk["y"].(string)
		for _, n := range s.vm.Get("__sig").Export().([]interface{}) {
			sig = append(sig, byte(n.(int64)))
		}
	})
	if len(sig) != 64 {
		t.Fatalf("signature length = %d, want 64", len(sig))
	}
	xb, err := base64.RawURLEncoding.DecodeString(jwkX)
	if err != nil || len(xb) != 32 {
		t.Fatalf("jwk x: len %d, err %v", len(xb), err)
	}
	yb, err := base64.RawURLEncoding.DecodeString(jwkY)
	if err != nil || len(yb) != 32 {
		t.Fatalf("jwk y: len %d, err %v", len(yb), err)
	}
	pub := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(xb),
		Y:     new(big.Int).SetBytes(yb),
	}
	if !elliptic.P256().IsOnCurve(pub.X, pub.Y) {
		t.Fatal("jwk point is not on P-256")
	}
	digest := sha256.Sum256([]byte("verify-me"))
	r := new(big.Int).SetBytes(sig[:32])
	sg := new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, digest[:], r, sg) {
		t.Fatal("raw R||S signature does not verify against the exported JWK key")
	}
	// The same signature must not verify for different data.
	other := sha256.Sum256([]byte("verify-me-not"))
	if ecdsa.Verify(pub, other[:], r, sg) {
		t.Fatal("signature verified against different data")
	}
}
