//go:build asagao_js

package scripting

import (
	"bytes"
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/kujirahand/jswani-go/jswani"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/unicode"
)

type blobData struct {
	data []byte
	typ  string
	name string // non-empty for File
	mod  int64  // lastModified ms for File
}

// installEncodingAndBlob installs atob, btoa, structuredClone, TextEncoder,
// TextDecoder, Blob, File, and FileReader on the global object.
func (s *jswaniSession) installEncodingAndBlob() {
	vm := s.vm
	if s.blobs == nil {
		s.blobs = map[*jswani.Object]*blobData{}
	}

	// btoa
	_ = vm.Set("btoa", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("btoa: 1 argument required"))
		}
		str := call.Argument(0).String()
		runes := []rune(str)
		buf := make([]byte, len(runes))
		for i, r := range runes {
			if r > 0xFF {
				panic(s.namedError("InvalidCharacterError", "btoa: string contains characters outside the Latin1 range"))
			}
			buf[i] = byte(r)
		}
		return vm.ToValue(base64.StdEncoding.EncodeToString(buf))
	})

	// atob
	_ = vm.Set("atob", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("atob: 1 argument required"))
		}
		raw := call.Argument(0).String()
		var cleaned strings.Builder
		cleaned.Grow(len(raw))
		for i := 0; i < len(raw); i++ {
			switch raw[i] {
			case ' ', '\t', '\n', '\f', '\r':
				continue
			default:
				cleaned.WriteByte(raw[i])
			}
		}
		str := cleaned.String()
		// Strip trailing '=' if valid, then re-pad per HTML spec.
		if rem := len(str) % 4; rem == 1 {
			panic(s.namedError("InvalidCharacterError", "atob: the string to be decoded is not correctly encoded"))
		} else if rem == 2 {
			str += "=="
		} else if rem == 3 {
			str += "="
		}
		decoded, err := base64.StdEncoding.DecodeString(str)
		if err != nil {
			panic(s.namedError("InvalidCharacterError", "atob: the string to be decoded is not correctly encoded"))
		}
		runes := make([]rune, len(decoded))
		for i, b := range decoded {
			runes[i] = rune(b)
		}
		return vm.ToValue(string(runes))
	})

	// structuredClone
	_ = vm.Set("structuredClone", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("structuredClone: 1 argument required"))
		}
		if jswani.IsUndefined(call.Argument(0)) {
			return jswani.Undefined()
		}
		cv, ok := jsToIDBValue(vm, call.Argument(0))
		if !ok {
			panic(s.namedError("DataCloneError", "The value could not be cloned"))
		}
		return idbValueToJS(vm, cloneIDBValue(cv))
	})

	// TextEncoder
	teProto := vm.NewObject()
	teProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("TextEncoder"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = teProto.Set("encoding", "utf-8")
	_ = teProto.Set("encode", func(call jswani.FunctionCall) jswani.Value {
		var str string
		if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) {
			str = call.Argument(0).String()
		}
		return s.newUint8Array([]byte(str))
	})
	_ = teProto.Set("encodeInto", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("TextEncoder.encodeInto: 2 arguments required"))
		}
		src := call.Argument(0).String()
		buf, off, length, ok := viewBytes(call.Argument(1))
		if !ok {
			panic(vm.NewTypeError("TextEncoder.encodeInto: destination must be a Uint8Array"))
		}
		dest := buf[off : off+length]
		readUnits := 0
		written := 0
		for _, r := range src {
			rLen := utf8.RuneLen(r)
			if rLen < 0 {
				r = utf8.RuneError
				rLen = utf8.RuneLen(r)
			}
			if written+rLen > len(dest) {
				break
			}
			utf8.EncodeRune(dest[written:], r)
			written += rLen
			readUnits += utf16.RuneLen(r)
		}
		res := vm.NewObject()
		_ = res.Set("read", readUnits)
		_ = res.Set("written", written)
		return res.Val()
	})
	teCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		_ = call.This.SetPrototype(teProto)
		return nil
	}).ToObject(vm)
	_ = teCtor.Set("prototype", teProto)
	_ = teProto.Set("constructor", teCtor)
	_ = vm.Set("TextEncoder", teCtor)

	// TextDecoder
	tdProto := vm.NewObject()
	tdProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("TextDecoder"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	tdCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		label := "utf-8"
		if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) {
			label = strings.ToLower(strings.TrimSpace(call.Argument(0).String()))
		}
		encName, dec := resolveTextEncoding(label)
		if encName == "" {
			panic(s.newRangeError("The encoding label provided ('" + label + "') is invalid."))
		}
		if label == "utf-16" {
			// The "utf-16" decoder sniffs the BOM for endianness.
			dec = unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
		}
		fatal := false
		ignoreBOM := false
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
			if opts, ok := call.Argument(1).AsObject(); ok {
				if v := opts.Get("fatal"); !v.IsZero() && !jswani.IsUndefined(v) {
					fatal = v.ToBoolean()
				}
				if v := opts.Get("ignoreBOM"); !v.IsZero() && !jswani.IsUndefined(v) {
					ignoreBOM = v.ToBoolean()
				}
			}
		}
		o := call.This
		_ = o.SetPrototype(tdProto)
		_ = o.Set("encoding", encName)
		_ = o.Set("fatal", fatal)
		_ = o.Set("ignoreBOM", ignoreBOM)
		// Streaming state: bytes of an incomplete sequence held back
		// between decode(..., {stream: true}) calls, and whether any
		// input has been seen (the BOM is only special at the start).
		var pending []byte
		started := false
		_ = o.Set("decode", func(dcall jswani.FunctionCall) jswani.Value {
			if len(dcall.Arguments) == 0 || jswani.IsUndefined(dcall.Argument(0)) {
				return vm.ToValue("")
			}
			buf, off, length, ok := viewBytes(dcall.Argument(0))
			if !ok {
				panic(vm.NewTypeError("TextDecoder.decode: argument is not a BufferSource"))
			}
			stream := false
			if len(dcall.Arguments) > 1 && !jswani.IsUndefined(dcall.Argument(1)) && !jswani.IsNull(dcall.Argument(1)) {
				if opts, ok := dcall.Argument(1).AsObject(); ok {
					if sv := opts.Get("stream"); !sv.IsZero() && !jswani.IsUndefined(sv) {
						stream = sv.ToBoolean()
					}
				}
			}
			raw := append(append([]byte(nil), pending...), buf[off:off+length]...)
			pending = nil
			first := !started
			started = true
			if encName == "utf-8" {
				if stream {
					if tail := utf8IncompleteTail(raw); tail > 0 {
						pending = append([]byte(nil), raw[len(raw)-tail:]...)
						raw = raw[:len(raw)-tail]
					}
				}
				if first && !ignoreBOM && len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
					raw = raw[3:]
				}
				if fatal && !utf8.Valid(raw) {
					panic(vm.NewTypeError("The encoded data was not valid for encoding utf-8"))
				}
				return vm.ToValue(string(bytes.ToValidUTF8(raw, []byte("\uFFFD"))))
			}
			if stream && (encName == "utf-16le" || encName == "utf-16be") && len(raw)%2 == 1 {
				// Hold back the odd byte of a split UTF-16 unit.
				pending = append([]byte(nil), raw[len(raw)-1])
				raw = raw[:len(raw)-1]
			}
			out, err := dec.NewDecoder().Bytes(raw)
			if err != nil {
				if fatal {
					panic(vm.NewTypeError("The encoded data was not valid for encoding " + encName))
				}
				return vm.ToValue(string(out))
			}
			res := string(out)
			if first && !ignoreBOM && strings.HasPrefix(res, "\uFEFF") {
				res = strings.TrimPrefix(res, "\uFEFF")
			}
			return vm.ToValue(res)
		})
		return nil
	}).ToObject(vm)
	_ = tdCtor.Set("prototype", tdProto)
	_ = tdProto.Set("constructor", tdCtor)
	_ = vm.Set("TextDecoder", tdCtor)

	// Blob & File
	blobProto := vm.NewObject()
	blobProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("Blob"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	fileProto := vm.NewObject()
	_ = fileProto.SetPrototype(blobProto)
	fileProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("File"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.blobProto = blobProto
	s.fileProto = fileProto

	concatBlobParts := func(partsVal jswani.Value) []byte {
		if partsVal.IsZero() || jswani.IsUndefined(partsVal) || jswani.IsNull(partsVal) {
			return nil
		}
		o, ok := partsVal.AsObject()
		if !ok {
			panic(vm.NewTypeError("Blob: first argument must be an iterable"))
		}
		n := int(o.Get("length").ToInteger())
		var out bytes.Buffer
		for i := 0; i < n; i++ {
			item := o.Get(itoa(i))
			if item.IsZero() || jswani.IsUndefined(item) {
				continue
			}
			if io, ok := item.AsObject(); ok {
				if bd, exists := s.blobs[io]; exists {
					out.Write(bd.data)
					continue
				}
			}
			if buf, off, length, ok := viewBytes(item); ok {
				out.Write(buf[off : off+length])
				continue
			}
			out.WriteString(item.String())
		}
		return out.Bytes()
	}

	blobCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		var data []byte
		if len(call.Arguments) > 0 {
			data = concatBlobParts(call.Argument(0))
		}
		typ := ""
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
			if opts, ok := call.Argument(1).AsObject(); ok {
				if tv := opts.Get("type"); !tv.IsZero() && !jswani.IsUndefined(tv) {
					typ = strings.ToLower(tv.String())
				}
			}
		}
		return s.initBlobObject(call.This, &blobData{data: data, typ: typ}, false)
	}).ToObject(vm)
	_ = blobCtor.Set("prototype", blobProto)
	_ = blobProto.Set("constructor", blobCtor)
	_ = vm.Set("Blob", blobCtor)

	fileCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("File: 2 arguments required"))
		}
		data := concatBlobParts(call.Argument(0))
		name := call.Argument(1).String()
		typ := ""
		mod := s.clk.Now().UnixMilli()
		if len(call.Arguments) > 2 && !jswani.IsUndefined(call.Argument(2)) && !jswani.IsNull(call.Argument(2)) {
			if opts, ok := call.Argument(2).AsObject(); ok {
				if tv := opts.Get("type"); !tv.IsZero() && !jswani.IsUndefined(tv) {
					typ = strings.ToLower(tv.String())
				}
				if mv := opts.Get("lastModified"); !mv.IsZero() && !jswani.IsUndefined(mv) {
					mod = mv.ToInteger()
				}
			}
		}
		return s.initBlobObject(call.This, &blobData{data: data, typ: typ, name: name, mod: mod}, true)
	}).ToObject(vm)
	_ = fileCtor.Set("prototype", fileProto)
	_ = fileProto.Set("constructor", fileCtor)
	_ = vm.Set("File", fileCtor)

	// FileReader
	frProto := vm.NewObject()
	frProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("FileReader"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	for k, v := range map[string]int{"EMPTY": 0, "LOADING": 1, "DONE": 2} {
		_ = frProto.Set(k, v)
	}
	frCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		o := call.This
		_ = o.SetPrototype(frProto)
		readyState := 0
		var result jswani.Value = jswani.Null()
		var errVal jswani.Value = jswani.Null()
		aborted := false

		type frListener struct {
			typ string
			val jswani.Value
			fn  jswani.Callable
		}
		var ls []*frListener
		_ = o.Set("addEventListener", func(c jswani.FunctionCall) jswani.Value {
			typ := c.Argument(0).String()
			fn, ok := jswani.AssertFunction(c.Argument(1))
			if !ok {
				return jswani.Undefined()
			}
			ls = append(ls, &frListener{typ: typ, val: c.Argument(1), fn: fn})
			return jswani.Undefined()
		})
		_ = o.Set("removeEventListener", func(c jswani.FunctionCall) jswani.Value {
			typ := c.Argument(0).String()
			for i, l := range ls {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					ls = append(ls[:i:i], ls[i+1:]...)
					break
				}
			}
			return jswani.Undefined()
		})
		fire := func(typ string) {
			ev := vm.NewObject()
			_ = ev.Set("type", typ)
			_ = ev.Set("target", o)
			_ = ev.Set("currentTarget", o)
			if on := o.Get("on" + typ); !on.IsZero() && !jswani.IsUndefined(on) && !jswani.IsNull(on) {
				if fn, ok := jswani.AssertFunction(on); ok {
					s.call("FileReader on"+typ, fn, o.Val(), ev.Val())
				}
			}
			for _, l := range append([]*frListener(nil), ls...) {
				if l.typ == typ {
					s.call("FileReader "+typ, l.fn, o.Val(), ev.Val())
				}
			}
		}

		_ = o.DefineAccessorProperty("readyState", vm.ToValue(func() int { return readyState }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("result", vm.ToValue(func() jswani.Value { return result }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("error", vm.ToValue(func() jswani.Value { return errVal }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		for _, ev := range []string{"onloadstart", "onprogress", "onload", "onabort", "onerror", "onloadend"} {
			_ = o.Set(ev, jswani.Null())
		}

		startRead := func(blobVal jswani.Value, convert func(*blobData) jswani.Value) jswani.Value {
			bo, ok := blobVal.AsObject()
			bd, exists := s.blobs[bo]
			if !ok || !exists {
				panic(vm.NewTypeError("FileReader: argument is not a Blob"))
			}
			if readyState == 1 {
				panic(s.namedError("InvalidStateError", "FileReader is already loading"))
			}
			cp := &blobData{data: append([]byte(nil), bd.data...), typ: bd.typ}
			readyState = 1
			result = jswani.Null()
			errVal = jswani.Null()
			aborted = false
			s.scheduleInternalTask("FileReader", func() {
				if aborted {
					return
				}
				fire("loadstart")
				if aborted {
					return
				}
				result = convert(cp)
				readyState = 2
				fire("load")
				fire("loadend")
			})
			return jswani.Undefined()
		}

		_ = o.Set("readAsText", func(c jswani.FunctionCall) jswani.Value {
			label := "utf-8"
			if len(c.Arguments) > 1 && !jswani.IsUndefined(c.Argument(1)) && !jswani.IsNull(c.Argument(1)) {
				label = strings.ToLower(strings.TrimSpace(c.Argument(1).String()))
			}
			return startRead(c.Argument(0), func(bd *blobData) jswani.Value {
				return vm.ToValue(decodeBytesAsText(label, bd.data))
			})
		})
		_ = o.Set("readAsArrayBuffer", func(c jswani.FunctionCall) jswani.Value {
			return startRead(c.Argument(0), func(bd *blobData) jswani.Value {
				return s.newArrayBuffer(bd.data)
			})
		})
		_ = o.Set("readAsDataURL", func(c jswani.FunctionCall) jswani.Value {
			return startRead(c.Argument(0), func(bd *blobData) jswani.Value {
				mime := bd.typ
				if mime == "" {
					mime = "application/octet-stream"
				}
				return vm.ToValue("data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(bd.data))
			})
		})
		_ = o.Set("abort", func(jswani.FunctionCall) jswani.Value {
			if readyState == 1 {
				aborted = true
				readyState = 2
				result = jswani.Null()
				fire("abort")
				fire("loadend")
			}
			return jswani.Undefined()
		})
		return nil
	}).ToObject(vm)
	for k, v := range map[string]int{"EMPTY": 0, "LOADING": 1, "DONE": 2} {
		_ = frCtor.Set(k, v)
	}
	_ = frCtor.Set("prototype", frProto)
	_ = frProto.Set("constructor", frCtor)
	_ = vm.Set("FileReader", frCtor)
}

func (s *jswaniSession) newBlobObject(data []byte, typ string) *jswani.Object {
	o := s.vm.NewObject()
	return s.initBlobObject(o, &blobData{data: append([]byte(nil), data...), typ: strings.ToLower(typ)}, false)
}

func (s *jswaniSession) initBlobObject(o *jswani.Object, bd *blobData, isFile bool) *jswani.Object {
	vm := s.vm
	if isFile {
		_ = o.SetPrototype(s.fileProto)
	} else {
		_ = o.SetPrototype(s.blobProto)
	}
	_ = o.DefineAccessorProperty("size", vm.ToValue(func() int { return len(bd.data) }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.DefineAccessorProperty("type", vm.ToValue(func() string { return bd.typ }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	if isFile {
		_ = o.DefineAccessorProperty("name", vm.ToValue(func() string { return bd.name }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("lastModified", vm.ToValue(func() int64 { return bd.mod }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	_ = o.Set("text", func() jswani.Value {
		p, resolve, _ := vm.NewPromise()
		_ = resolve(vm.ToValue(string(bd.data)))
		return vm.ToValue(p)
	})
	_ = o.Set("arrayBuffer", func() jswani.Value {
		p, resolve, _ := vm.NewPromise()
		_ = resolve(s.newArrayBuffer(bd.data))
		return vm.ToValue(p)
	})
	_ = o.Set("bytes", func() jswani.Value {
		p, resolve, _ := vm.NewPromise()
		_ = resolve(s.newUint8Array(bd.data))
		return vm.ToValue(p)
	})
	_ = o.Set("slice", func(call jswani.FunctionCall) jswani.Value {
		n := len(bd.data)
		start := 0
		end := n
		if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) {
			start = int(call.Argument(0).ToInteger())
			if start < 0 {
				start = n + start
			}
			if start < 0 {
				start = 0
			}
			if start > n {
				start = n
			}
		}
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) {
			end = int(call.Argument(1).ToInteger())
			if end < 0 {
				end = n + end
			}
			if end < 0 {
				end = 0
			}
			if end > n {
				end = n
			}
		}
		if end < start {
			end = start
		}
		ct := ""
		if len(call.Arguments) > 2 && !jswani.IsUndefined(call.Argument(2)) {
			ct = strings.ToLower(call.Argument(2).String())
		}
		return s.newBlobObject(bd.data[start:end], ct).Val()
	})
	_ = o.Set("stream", func() jswani.Value {
		return s.newBytesReadableStream(bd.data).Val()
	})
	s.blobs[o] = bd
	return o
}

func (s *jswaniSession) newUint8Array(b []byte) jswani.Value {
	ab := s.newArrayBuffer(b)
	ctor, ok := jswani.AssertConstructor(s.vm.Get("Uint8Array"))
	if !ok {
		return ab
	}
	u8, err := ctor(nil, ab)
	if err != nil {
		return ab
	}
	return u8.Val()
}

func (s *jswaniSession) newRangeError(msg string) jswani.Value {
	if ctor, ok := jswani.AssertConstructor(s.vm.Get("RangeError")); ok {
		if errObj, err := ctor(nil, s.vm.ToValue(msg)); err == nil {
			return errObj.Val()
		}
	}
	return s.namedError("RangeError", msg)
}

// utf8IncompleteTail returns the number of trailing bytes of b that
// form a proper prefix of a multi-byte UTF-8 sequence — bytes a
// streaming decoder should hold back for the next chunk — or 0.
func utf8IncompleteTail(b []byte) int {
	n := len(b)
	cont := 0
	for cont < 3 && cont < n && b[n-1-cont] >= 0x80 && b[n-1-cont] <= 0xBF {
		cont++
	}
	if cont == 0 || cont == n {
		return 0
	}
	lead := b[n-1-cont]
	var need int
	switch {
	case lead >= 0xC2 && lead <= 0xDF:
		need = 2
	case lead >= 0xE0 && lead <= 0xEF:
		need = 3
	case lead >= 0xF0 && lead <= 0xF4:
		need = 4
	default:
		return 0
	}
	if cont+1 < need {
		return cont + 1
	}
	return 0
}

// decodeBytesAsText decodes raw with the encoding named by label
// (UTF-8 when the label is empty or unknown), stripping a BOM.
func decodeBytesAsText(label string, raw []byte) string {
	encName, dec := resolveTextEncoding(label)
	if encName == "" {
		encName, dec = "utf-8", unicode.UTF8
	}
	if label == "utf-16" {
		dec = unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
	}
	if encName == "utf-8" {
		if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
			raw = raw[3:]
		}
		return string(bytes.ToValidUTF8(raw, []byte("�")))
	}
	out, err := dec.NewDecoder().Bytes(raw)
	if err != nil {
		return string(out)
	}
	return strings.TrimPrefix(string(out), "\uFEFF")
}

func resolveTextEncoding(label string) (string, encoding.Encoding) {
	switch label {
	case "", "utf-8", "utf8", "unicode-1-1-utf-8":
		return "utf-8", unicode.UTF8
	case "iso-8859-1", "latin1", "windows-1252", "us-ascii", "ascii":
		return "windows-1252", charmap.Windows1252
	case "utf-16", "utf-16le":
		return "utf-16le", unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	case "utf-16be":
		return "utf-16be", unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	case "shift_jis", "shift-jis", "sjis", "windows-31j", "cp932":
		return "shift_jis", japanese.ShiftJIS
	case "euc-jp":
		return "euc-jp", japanese.EUCJP
	case "iso-2022-jp":
		return "iso-2022-jp", japanese.ISO2022JP
	default:
		return "", nil
	}
}

var _ = time.Second
