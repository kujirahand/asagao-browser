//go:build asagao_js

package scripting

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"math/big"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"
)

// This file implements the DPoP-sized slice of SubtleCrypto (Issue
// #569): ECDSA P-256 generateKey, exportKey("jwk") and sign
// (SHA-256, raw R||S output), plus the CryptoKey interface.

// cryptoKeyState is the Go side of a JS CryptoKey. The private key is
// held only on private keys; a public key carries just pub.
type cryptoKeyState struct {
	private     bool
	extractable bool
	usages      []string
	pub         *ecdsa.PublicKey
	priv        *ecdsa.PrivateKey
}

// installCryptoKey defines the global CryptoKey interface (not
// constructible) and the registry that maps JS objects to key state.
func (s *jswaniSession) installCryptoKey() {
	v, err := s.vm.RunString(`(function CryptoKey() { throw new TypeError('Illegal constructor'); })`)
	if err != nil {
		panic(err)
	}
	ctor := v.(*jswani.Object)
	proto := ctor.Get("prototype").(*jswani.Object)
	_ = proto.Set("constructor", ctor)
	_ = proto.DefineDataPropertySymbol(jswani.SymToStringTag, s.vm.ToValue("CryptoKey"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = s.vm.Set("CryptoKey", ctor)
	s.cryptoKeyProto = proto
	s.cryptoKeys = map[*jswani.Object]*cryptoKeyState{}
}

// newCryptoKey builds the JS CryptoKey object for st.
func (s *jswaniSession) newCryptoKey(st *cryptoKeyState) *jswani.Object {
	vm := s.vm
	o := vm.CreateObject(s.cryptoKeyProto)
	typ := "public"
	if st.private {
		typ = "private"
	}
	alg := vm.NewObject()
	_ = alg.Set("name", "ECDSA")
	_ = alg.Set("namedCurve", "P-256")
	usages := make([]interface{}, len(st.usages))
	for i, u := range st.usages {
		usages[i] = u
	}
	// The four attributes are read-only in Web IDL; define them as
	// non-writable, non-configurable data properties. (The usages
	// array and algorithm object themselves stay mutable, unlike the
	// frozen objects browsers hand out; the Go state is authoritative
	// for every operation, so page-side mutation grants nothing.)
	def := func(name string, val jswani.Value) {
		_ = o.DefineDataProperty(name, val,
			jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	}
	def("type", vm.ToValue(typ))
	def("extractable", vm.ToValue(st.extractable))
	def("algorithm", alg)
	def("usages", vm.NewArray(usages...))
	s.cryptoKeys[o] = st
	return o
}

// algName reads the name of an AlgorithmIdentifier (string or object).
func algName(v jswani.Value) string {
	if v == nil || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return ""
	}
	if obj, ok := v.(*jswani.Object); ok {
		n := obj.Get("name")
		if n == nil || jswani.IsUndefined(n) {
			return ""
		}
		return n.String()
	}
	return v.String()
}

// stringList reads a JS array of strings.
func stringList(v jswani.Value) ([]string, bool) {
	obj, ok := v.(*jswani.Object)
	if !ok {
		return nil, false
	}
	lv := obj.Get("length")
	if lv == nil || jswani.IsUndefined(lv) {
		return nil, false
	}
	n := int(lv.ToInteger())
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		e := obj.Get(itoa(i))
		if e == nil {
			return nil, false
		}
		out = append(out, e.String())
	}
	return out, true
}

// subtleGenerateKey implements crypto.subtle.generateKey for ECDSA P-256.
func (s *jswaniSession) subtleGenerateKey(algorithm, extractable, usages jswani.Value) jswani.Value {
	vm := s.vm
	promise, resolve, reject := vm.NewPromise()

	obj, isObj := algorithm.(*jswani.Object)
	if !isObj || !strings.EqualFold(algName(algorithm), "ECDSA") ||
		obj.Get("namedCurve") == nil || obj.Get("namedCurve").String() != "P-256" {
		_ = reject(s.domException("NotSupportedError",
			"subtle.generateKey: only ECDSA with namedCurve P-256 is supported"))
		return vm.ToValue(promise)
	}
	list, ok := stringList(usages)
	if !ok {
		_ = reject(vm.NewTypeError("subtle.generateKey: keyUsages is not a sequence"))
		return vm.ToValue(promise)
	}
	var signU, verifyU []string
	for _, u := range list {
		switch u {
		case "sign":
			signU = append(signU, u)
		case "verify":
			verifyU = append(verifyU, u)
		default:
			_ = reject(s.domException("SyntaxError", "subtle.generateKey: unsupported key usage "+u))
			return vm.ToValue(promise)
		}
	}
	if len(list) == 0 {
		_ = reject(s.domException("SyntaxError", "subtle.generateKey: keyUsages must not be empty"))
		return vm.ToValue(promise)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		_ = reject(s.domException("OperationError", err.Error()))
		return vm.ToValue(promise)
	}
	ext := extractable != nil && extractable.ToBoolean()
	// The public key is always extractable, as in the spec.
	pub := s.newCryptoKey(&cryptoKeyState{extractable: true, usages: verifyU, pub: &key.PublicKey})
	priv := s.newCryptoKey(&cryptoKeyState{private: true, extractable: ext, usages: signU,
		pub: &key.PublicKey, priv: key})
	pair := vm.NewObject()
	_ = pair.Set("publicKey", pub)
	_ = pair.Set("privateKey", priv)
	_ = pair.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("CryptoKeyPair"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = resolve(pair)
	return vm.ToValue(promise)
}

// keyState returns the Go state of v if it is a CryptoKey.
func (s *jswaniSession) keyState(v jswani.Value) *cryptoKeyState {
	o, ok := v.(*jswani.Object)
	if !ok {
		return nil
	}
	return s.cryptoKeys[o]
}

// subtleExportKey implements crypto.subtle.exportKey("jwk", key).
func (s *jswaniSession) subtleExportKey(format, key jswani.Value) jswani.Value {
	vm := s.vm
	promise, resolve, reject := vm.NewPromise()

	if format == nil || format.String() != "jwk" {
		_ = reject(s.domException("NotSupportedError", "subtle.exportKey: only the jwk format is supported"))
		return vm.ToValue(promise)
	}
	st := s.keyState(key)
	if st == nil {
		_ = reject(s.domException("InvalidAccessError", "subtle.exportKey: key is not a CryptoKey"))
		return vm.ToValue(promise)
	}
	if !st.extractable {
		_ = reject(s.domException("InvalidAccessError", "subtle.exportKey: key is not extractable"))
		return vm.ToValue(promise)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	jwk := vm.NewObject()
	_ = jwk.Set("kty", "EC")
	_ = jwk.Set("crv", "P-256")
	_ = jwk.Set("x", b64(st.pub.X.FillBytes(make([]byte, 32))))
	_ = jwk.Set("y", b64(st.pub.Y.FillBytes(make([]byte, 32))))
	// The spec's JWK export also carries the key's usages and
	// extractable flag (key_ops / ext), which JOSE consumers read.
	ops := make([]interface{}, len(st.usages))
	for i, u := range st.usages {
		ops[i] = u
	}
	_ = jwk.Set("key_ops", vm.NewArray(ops...))
	_ = jwk.Set("ext", st.extractable)
	if st.private {
		_ = jwk.Set("d", b64(st.priv.D.FillBytes(make([]byte, 32))))
	}
	_ = resolve(jwk)
	return vm.ToValue(promise)
}

// subtleSign implements crypto.subtle.sign for ECDSA / SHA-256. The
// signature is the raw R||S form (64 bytes), not ASN.1 DER.
func (s *jswaniSession) subtleSign(algorithm, key, data jswani.Value) jswani.Value {
	vm := s.vm
	promise, resolve, reject := vm.NewPromise()

	obj, isObj := algorithm.(*jswani.Object)
	if !isObj || !strings.EqualFold(algName(algorithm), "ECDSA") {
		_ = reject(s.domException("NotSupportedError", "subtle.sign: only ECDSA is supported"))
		return vm.ToValue(promise)
	}
	hashName := ""
	if hv := obj.Get("hash"); hv != nil {
		hashName = algName(hv)
	}
	if !strings.EqualFold(hashName, "SHA-256") {
		_ = reject(s.domException("NotSupportedError", "subtle.sign: only SHA-256 is supported"))
		return vm.ToValue(promise)
	}
	st := s.keyState(key)
	canSign := false
	if st != nil && st.private {
		for _, u := range st.usages {
			if u == "sign" {
				canSign = true
			}
		}
	}
	if !canSign {
		_ = reject(s.domException("InvalidAccessError", "subtle.sign: key is not a private key usable for signing"))
		return vm.ToValue(promise)
	}
	buf, offset, length, ok := viewBytes(data)
	if !ok {
		_ = reject(vm.NewTypeError("subtle.sign: data is not a BufferSource"))
		return vm.ToValue(promise)
	}
	digest := sha256.Sum256(buf[offset : offset+length])
	der, err := ecdsa.SignASN1(rand.Reader, st.priv, digest[:])
	if err != nil {
		_ = reject(s.domException("OperationError", err.Error()))
		return vm.ToValue(promise)
	}
	var sig struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &sig); err != nil {
		_ = reject(s.domException("OperationError", err.Error()))
		return vm.ToValue(promise)
	}
	raw := make([]byte, 64)
	sig.R.FillBytes(raw[:32])
	sig.S.FillBytes(raw[32:])
	_ = resolve(s.newArrayBuffer(raw))
	return vm.ToValue(promise)
}
