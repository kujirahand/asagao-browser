//go:build asagao_js

package scripting

import (
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"hash"
	"strings"

	"github.com/dop251/goja"
)

// This file implements the basic Web Crypto surface (Issue #80):
// crypto.getRandomValues, crypto.randomUUID and
// crypto.subtle.digest (SHA-1/256/384/512). The rest of
// SubtleCrypto (encryption, signing, key management) is not
// implemented; subtle carries only digest.

// maxRandomBytes is the getRandomValues quota from the spec.
const maxRandomBytes = 65536

// integerArrays are the typed array kinds getRandomValues accepts.
var integerArrays = map[string]bool{
	"Int8Array": true, "Uint8Array": true, "Uint8ClampedArray": true,
	"Int16Array": true, "Uint16Array": true,
	"Int32Array": true, "Uint32Array": true,
	"BigInt64Array": true, "BigUint64Array": true,
}

// installCrypto exposes the crypto object on the global object.
func (s *gojaSession) installCrypto() {
	vm := s.vm
	cryptoObj := vm.NewObject()

	_ = cryptoObj.Set("getRandomValues", func(call goja.FunctionCall) goja.Value {
		return s.getRandomValues(call.Argument(0))
	})
	_ = cryptoObj.Set("randomUUID", func() string {
		return randomUUID()
	})

	subtle := vm.NewObject()
	_ = subtle.Set("digest", func(call goja.FunctionCall) goja.Value {
		return s.subtleDigest(call.Argument(0), call.Argument(1))
	})
	_ = cryptoObj.Set("subtle", subtle)

	_ = vm.Set("crypto", cryptoObj)
}

// getRandomValues fills the integer typed array with random bytes
// and returns it, per the Web Crypto spec.
func (s *gojaSession) getRandomValues(v goja.Value) goja.Value {
	vm := s.vm
	o, ok := v.(*goja.Object)
	if !ok {
		panic(vm.NewTypeError("crypto.getRandomValues: argument is not a TypedArray"))
	}
	ctor, _ := o.Get("constructor").(*goja.Object)
	name := ""
	if ctor != nil {
		name = ctor.Get("name").String()
	}
	if !integerArrays[name] {
		panic(vm.NewTypeError("crypto.getRandomValues: argument is not an integer TypedArray"))
	}
	buf, offset, length, ok := viewBytes(v)
	if !ok {
		panic(vm.NewTypeError("crypto.getRandomValues: cannot read the array's buffer"))
	}
	if length > maxRandomBytes {
		errObj := vm.NewGoError(errors.New(
			"QuotaExceededError: getRandomValues called with a byte length exceeding 65536"))
		_ = errObj.Set("name", "QuotaExceededError")
		panic(errObj)
	}
	if _, err := rand.Read(buf[offset : offset+length]); err != nil {
		panic(vm.NewGoError(err))
	}
	return v
}

// randomUUID returns a version 4 UUID string.
func randomUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// subtleDigest computes the digest of data (a BufferSource) and
// returns a promise for an ArrayBuffer. The hash is computed
// synchronously — the data is already in memory — and the promise
// resolves immediately; reactions still run after the current
// script, as promises do. Unsupported algorithms and non-buffer
// data reject the promise, as the spec requires.
func (s *gojaSession) subtleDigest(algorithm, data goja.Value) goja.Value {
	vm := s.vm
	promise, resolve, reject := vm.NewPromise()

	name := ""
	if algorithm != nil && !goja.IsUndefined(algorithm) {
		if obj, ok := algorithm.(*goja.Object); ok {
			name = obj.Get("name").String()
		} else {
			name = algorithm.String()
		}
	}
	var h hash.Hash
	switch strings.ToUpper(name) {
	case "SHA-1":
		h = sha1.New()
	case "SHA-256":
		h = sha256.New()
	case "SHA-384":
		h = sha512.New384()
	case "SHA-512":
		h = sha512.New()
	default:
		_ = reject(s.namedError("NotSupportedError",
			"subtle.digest: unsupported algorithm "+name))
		return vm.ToValue(promise)
	}
	buf, offset, length, ok := viewBytes(data)
	if !ok {
		_ = reject(vm.NewTypeError("subtle.digest: data is not a BufferSource"))
		return vm.ToValue(promise)
	}
	h.Write(buf[offset : offset+length])
	_ = resolve(s.newArrayBuffer(h.Sum(nil)))
	return vm.ToValue(promise)
}

// namedError builds an Error value with a DOMException-style name.
func (s *gojaSession) namedError(name, msg string) goja.Value {
	errObj := s.vm.NewGoError(errors.New(name + ": " + msg))
	_ = errObj.Set("name", name)
	return errObj
}

// newArrayBuffer wraps bytes in a fresh JS ArrayBuffer. goja has no
// direct constructor, so a small JS helper does it.
func (s *gojaSession) newArrayBuffer(data []byte) goja.Value {
	if s.abHelper == nil {
		v, err := s.vm.RunString(
			`(function(bytes) { var u = new Uint8Array(bytes.length); u.set(bytes); return u.buffer; })`)
		if err != nil {
			return s.vm.ToValue(data)
		}
		if fn, ok := goja.AssertFunction(v); ok {
			s.abHelper = fn
		} else {
			return s.vm.ToValue(data)
		}
	}
	out, err := s.abHelper(goja.Undefined(), s.vm.ToValue(data))
	if err != nil {
		return s.vm.ToValue(data)
	}
	return out
}

// viewBytes returns the bytes of a BufferSource (an ArrayBuffer or
// any ArrayBufferView) as buffer, offset and length.
func viewBytes(v goja.Value) (buf []byte, offset, length int64, ok bool) {
	if v == nil {
		return nil, 0, 0, false
	}
	if ab, isAB := v.Export().(goja.ArrayBuffer); isAB {
		b := ab.Bytes()
		return b, 0, int64(len(b)), true
	}
	o, isObj := v.(*goja.Object)
	if !isObj {
		return nil, 0, 0, false
	}
	bufVal := o.Get("buffer")
	if bufVal == nil {
		return nil, 0, 0, false
	}
	ab, isAB := bufVal.Export().(goja.ArrayBuffer)
	if !isAB {
		return nil, 0, 0, false
	}
	b := ab.Bytes()
	offsetVal, lengthVal := o.Get("byteOffset"), o.Get("byteLength")
	if offsetVal == nil || lengthVal == nil {
		return nil, 0, 0, false
	}
	offset = offsetVal.ToInteger()
	length = lengthVal.ToInteger()
	if offset < 0 || length < 0 || offset > int64(len(b)) || length > int64(len(b))-offset {
		return nil, 0, 0, false
	}
	return b, offset, length, true
}
