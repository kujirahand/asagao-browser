//go:build asagao_js

package scripting

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

// IndexedDB implementation (Issue #113).
// Provides indexedDB (IDBFactory), IDBDatabase, IDBTransaction,
// IDBObjectStore, IDBIndex, IDBRequest, IDBOpenDBRequest, IDBKeyRange,
// IDBCursor, and IDBCursorWithValue.

type idbRecord struct {
	key any
	val any
}

type idbIndexData struct {
	name       string
	keyPath    []string // single path segments or compound paths
	isCompound bool
	unique     bool
	multiEntry bool
}

type idbStoreData struct {
	name          string
	keyPath       []string
	isCompound    bool
	hasKeyPath    bool
	autoIncrement bool
	keyGen        int64
	records       []idbRecord // kept sorted by key ascending
	indexes       map[string]*idbIndexData
	indexOrder    []string
}

type idbDatabaseData struct {
	name       string
	version    int64
	stores     map[string]*idbStoreData
	storeOrder []string
	revision   [32]byte
}

type idbStoreSnapshot struct {
	keyGen  int64
	records []idbRecord
}

func cloneIDBValue(v any) any {
	switch x := v.(type) {
	case nil, bool, float64, int64, int, string, time.Time:
		return x
	case []byte:
		return append([]byte(nil), x...)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneIDBValue(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = cloneIDBValue(e)
		}
		return out
	default:
		return x
	}
}

// jsToIDBValue converts a JS value into the stored representation.
// ok is false for values the structured clone algorithm cannot handle
// (functions, symbols, cyclic objects, excessive nesting); callers turn
// that into a DataCloneError (or DataError for key positions). The seen
// set is what stops a cyclic value from recursing until the stack is
// exhausted.
func jsToIDBValue(vm *jswani.Runtime, v jswani.Value) (any, bool) {
	return jsToIDBValueInner(vm, v, map[*jswani.Object]bool{}, 0)
}

func jsToIDBValueInner(vm *jswani.Runtime, v jswani.Value, seen map[*jswani.Object]bool, depth int) (any, bool) {
	if depth > 100 {
		return nil, false
	}
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil, true
	}
	if _, isFn := jswani.AssertFunction(v); isFn {
		return nil, false
	}
	if o, ok := v.AsObject(); ok {
		if seen[o] {
			return nil, false
		}
		// Check for Date
		if o.ClassName() == "Date" {
			if getTime, ok := jswani.AssertFunction(o.Get("getTime")); ok {
				if msVal, err := getTime(o.Val()); err == nil {
					ms := msVal.ToFloat()
					if !math.IsNaN(ms) {
						return time.UnixMilli(int64(ms)).UTC(), true
					}
				}
			}
		}
		// Check for ArrayBuffer / TypedArray
		if buf, off, length, ok := viewBytes(v); ok {
			cp := make([]byte, length)
			copy(cp, buf[off:off+length])
			return cp, true
		}
		seen[o] = true
		defer delete(seen, o)
		// Check for Array
		if o.ClassName() == "Array" {
			n := int(o.Get("length").ToInteger())
			arr := make([]any, n)
			for i := 0; i < n; i++ {
				ev, ok := jsToIDBValueInner(vm, o.Get(itoa(i)), seen, depth+1)
				if !ok {
					return nil, false
				}
				arr[i] = ev
			}
			return arr, true
		}
		// Plain object
		m := map[string]any{}
		for _, k := range o.Keys() {
			fv := o.Get(k)
			if fv.IsZero() || jswani.IsUndefined(fv) {
				continue
			}
			mv, ok := jsToIDBValueInner(vm, fv, seen, depth+1)
			if !ok {
				return nil, false
			}
			m[k] = mv
		}
		return m, true
	}
	exp := v.Export()
	switch x := exp.(type) {
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case float64, bool, string:
		return x, true
	default:
		return nil, false
	}
}

func idbValueToJS(vm *jswani.Runtime, v any) jswani.Value {
	switch x := v.(type) {
	case nil:
		return jswani.Null()
	case bool, float64, int64, int, string:
		return vm.ToValue(x)
	case time.Time:
		if dateCtor, ok := jswani.AssertConstructor(vm.Get("Date")); ok {
			if d, err := dateCtor(nil, vm.ToValue(float64(x.UnixMilli()))); err == nil {
				return d.Val()
			}
		}
		return vm.ToValue(x.UnixMilli())
	case []byte:
		return vm.ToValue(vm.NewArrayBuffer(append([]byte(nil), x...)))
	case []any:
		vals := make([]any, len(x))
		for i, e := range x {
			vals[i] = idbValueToJS(vm, e)
		}
		return vm.NewArray(vals...).Val()
	case map[string]any:
		o := vm.NewObject()
		for k, e := range x {
			_ = o.Set(k, idbValueToJS(vm, e))
		}
		return o.Val()
	default:
		return vm.ToValue(x)
	}
}

func extractKeyByDotPath(val any, dotPath string) (any, bool) {
	parts := strings.Split(dotPath, ".")
	cur := val
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := m[p]
		if !exists {
			return nil, false
		}
		cur = next
	}
	if !idbValidKey(cur) {
		return nil, false
	}
	return cur, true
}

func extractKeyByPath(val any, keyPath []string, isCompound bool) (any, bool) {
	if !isCompound {
		if len(keyPath) == 0 {
			return nil, false
		}
		return extractKeyByDotPath(val, keyPath[0])
	}
	arr := make([]any, len(keyPath))
	for i, kp := range keyPath {
		k, ok := extractKeyByDotPath(val, kp)
		if !ok {
			return nil, false
		}
		arr[i] = k
	}
	return arr, true
}

func injectKeyByDotPath(val any, dotPath string, key any) bool {
	m, ok := val.(map[string]any)
	if !ok {
		return false
	}
	parts := strings.Split(dotPath, ".")
	for i := 0; i < len(parts)-1; i++ {
		next, exists := m[parts[i]]
		if !exists {
			nm := map[string]any{}
			m[parts[i]] = nm
			m = nm
			continue
		}
		nm, ok := next.(map[string]any)
		if !ok {
			return false
		}
		m = nm
	}
	m[parts[len(parts)-1]] = key
	return true
}

func parseKeyPathArg(v jswani.Value) (paths []string, isCompound bool, has bool) {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil, false, false
	}
	if o, ok := v.AsObject(); ok && o.ClassName() == "Array" {
		n := int(o.Get("length").ToInteger())
		out := make([]string, n)
		for i := 0; i < n; i++ {
			out[i] = o.Get(itoa(i)).String()
		}
		return out, true, true
	}
	s := v.String()
	if s == "" {
		return nil, false, false
	}
	return []string{s}, false, true
}

func (st *idbStoreData) snapshot() idbStoreSnapshot {
	recs := make([]idbRecord, len(st.records))
	for i, r := range st.records {
		recs[i] = idbRecord{key: cloneIDBValue(r.key), val: cloneIDBValue(r.val)}
	}
	return idbStoreSnapshot{keyGen: st.keyGen, records: recs}
}

func (st *idbStoreData) restore(snap idbStoreSnapshot) {
	st.keyGen = snap.keyGen
	st.records = snap.records
}

// mergeIDBStoreDelta applies the records work changed relative to base on
// top of cur, the store committed by a transaction that finished after
// work's transaction started. Overlapping readwrite transactions in one
// connection are serialized by the IndexedDB specification, so a later
// transaction must not lose its writes just because an earlier one
// committed first. Only a unique-index collision between the two still
// fails the merge, as it would have failed the later transaction's own
// request under serialization.
func mergeIDBStoreDelta(base idbStoreSnapshot, work, cur *idbStoreData) (*idbStoreData, error) {
	find := func(recs []idbRecord, key any) (int, bool) {
		i := sort.Search(len(recs), func(i int) bool {
			return idbCompareKeys(recs[i].key, key) >= 0
		})
		if i < len(recs) && idbCompareKeys(recs[i].key, key) == 0 {
			return i, true
		}
		return i, false
	}
	merged := *cur
	merged.restore(cur.snapshot())
	for _, b := range base.records {
		if _, ok := find(work.records, b.key); ok {
			continue
		}
		if pos, ok := find(merged.records, b.key); ok {
			merged.records = append(merged.records[:pos], merged.records[pos+1:]...)
		}
	}
	for _, w := range work.records {
		if pos, ok := find(base.records, w.key); ok && reflect.DeepEqual(base.records[pos].val, w.val) {
			continue
		}
		rec := idbRecord{key: cloneIDBValue(w.key), val: cloneIDBValue(w.val)}
		if pos, ok := find(merged.records, w.key); ok {
			merged.records[pos] = rec
		} else {
			merged.records = append(merged.records, idbRecord{})
			copy(merged.records[pos+1:], merged.records[pos:])
			merged.records[pos] = rec
		}
	}
	if work.keyGen > merged.keyGen {
		merged.keyGen = work.keyGen
	}
	for _, rec := range merged.records {
		if err := merged.checkUniqueIndexes(rec.key, rec.val); err != nil {
			return nil, err
		}
	}
	return &merged, nil
}

func (st *idbStoreData) findIndex(key any) (int, bool) {
	i := sort.Search(len(st.records), func(i int) bool {
		return idbCompareKeys(st.records[i].key, key) >= 0
	})
	if i < len(st.records) && idbCompareKeys(st.records[i].key, key) == 0 {
		return i, true
	}
	return i, false
}

func (st *idbStoreData) indexKeysForRecord(idx *idbIndexData, val any) []any {
	if idx.multiEntry && !idx.isCompound && len(idx.keyPath) == 1 {
		// Traverse dot path without requiring the leaf to be a single scalar key.
		parts := strings.Split(idx.keyPath[0], ".")
		cur := val
		for _, p := range parts {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil
			}
			next, exists := m[p]
			if !exists {
				return nil
			}
			cur = next
		}
		if arr, ok := cur.([]any); ok {
			var keys []any
			for _, elem := range arr {
				if !idbValidKey(elem) {
					continue
				}
				dup := false
				for _, existing := range keys {
					if idbCompareKeys(existing, elem) == 0 {
						dup = true
						break
					}
				}
				if !dup {
					keys = append(keys, elem)
				}
			}
			return keys
		}
		if idbValidKey(cur) {
			return []any{cur}
		}
		return nil
	}
	k, ok := extractKeyByPath(val, idx.keyPath, idx.isCompound)
	if !ok {
		return nil
	}
	return []any{k}
}

func (st *idbStoreData) checkUniqueIndexes(newKey, newVal any) error {
	for _, idx := range st.indexes {
		if !idx.unique {
			continue
		}
		newIdxKeys := st.indexKeysForRecord(idx, newVal)
		if len(newIdxKeys) == 0 {
			continue
		}
		for _, rec := range st.records {
			if idbCompareKeys(rec.key, newKey) == 0 {
				continue // replacing the same record
			}
			existingKeys := st.indexKeysForRecord(idx, rec.val)
			for _, nk := range newIdxKeys {
				for _, ek := range existingKeys {
					if idbCompareKeys(nk, ek) == 0 {
						return fmt.Errorf("Key already exists in unique index %q", idx.name)
					}
				}
			}
		}
	}
	return nil
}

func (st *idbStoreData) putRecord(val any, explicitKey any, noOverwrite bool) (any, string, error) {
	var key any
	if st.hasKeyPath {
		if explicitKey != nil {
			return nil, "DataError", fmt.Errorf("The object store uses in-line keys and the key parameter was provided")
		}
		k, ok := extractKeyByPath(val, st.keyPath, st.isCompound)
		if ok {
			key = k
		} else if st.autoIncrement && !st.isCompound && len(st.keyPath) == 1 {
			st.keyGen++
			key = float64(st.keyGen)
			if !injectKeyByDotPath(val, st.keyPath[0], key) {
				return nil, "DataError", fmt.Errorf("Cannot assign generated key to value")
			}
		} else {
			return nil, "DataError", fmt.Errorf("Evaluating the object store's key path did not yield a value")
		}
	} else {
		if explicitKey != nil {
			if !idbValidKey(explicitKey) {
				return nil, "DataError", fmt.Errorf("The parameter is not a valid key")
			}
			key = explicitKey
		} else if st.autoIncrement {
			st.keyGen++
			key = float64(st.keyGen)
		} else {
			return nil, "DataError", fmt.Errorf("The object store uses out-of-line keys and has no key generator")
		}
	}

	if st.autoIncrement {
		if f, ok := idbToFloat(key); ok && f >= 1 {
			n := int64(math.Floor(f))
			if n > st.keyGen {
				st.keyGen = n
			}
		}
	}

	pos, exists := st.findIndex(key)
	if exists && noOverwrite {
		return nil, "ConstraintError", fmt.Errorf("Key already exists in the object store")
	}
	if err := st.checkUniqueIndexes(key, val); err != nil {
		return nil, "ConstraintError", err
	}
	rec := idbRecord{key: cloneIDBValue(key), val: cloneIDBValue(val)}
	if exists {
		st.records[pos] = rec
	} else {
		st.records = append(st.records, idbRecord{})
		copy(st.records[pos+1:], st.records[pos:])
		st.records[pos] = rec
	}
	return cloneIDBValue(key), "", nil
}

// installIndexedDB installs window.indexedDB and its supporting IDB* interfaces.
func (s *jswaniSession) installIndexedDB() {
	diskDir := s.idbDirectory()
	vm := s.vm

	makeInterface := func(name string) (*jswani.Object, *jswani.Object) {
		proto := vm.NewObject()
		proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue(name),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		ctor := vm.ToValue(func(jswani.ConstructorCall) *jswani.Object {
			panic(vm.NewTypeError("Illegal constructor"))
		}).ToObject(vm)
		_ = ctor.Set("prototype", proto)
		_ = proto.Set("constructor", ctor)
		_ = vm.Set(name, ctor)
		return ctor, proto
	}

	_, factoryProto := makeInterface("IDBFactory")
	_, dbProto := makeInterface("IDBDatabase")
	_, txProto := makeInterface("IDBTransaction")
	_, storeProto := makeInterface("IDBObjectStore")
	_, indexProto := makeInterface("IDBIndex")
	_, reqProto := makeInterface("IDBRequest")
	_, openReqProto := makeInterface("IDBOpenDBRequest")
	_ = openReqProto.SetPrototype(reqProto)
	_, cursorProto := makeInterface("IDBCursor")
	_, cursorValProto := makeInterface("IDBCursorWithValue")
	_ = cursorValProto.SetPrototype(cursorProto)
	krCtor, krProto := makeInterface("IDBKeyRange")

	// IDBKeyRange wrapping & static factories
	keyRanges := map[*jswani.Object]*idbKeyRange{}
	wrapKeyRange := func(r *idbKeyRange) *jswani.Object {
		o := vm.NewObject()
		_ = o.SetPrototype(krProto)
		if r.hasLower {
			_ = o.Set("lower", idbValueToJS(vm, r.lower))
		} else {
			_ = o.Set("lower", jswani.Undefined())
		}
		if r.hasUpper {
			_ = o.Set("upper", idbValueToJS(vm, r.upper))
		} else {
			_ = o.Set("upper", jswani.Undefined())
		}
		_ = o.Set("lowerOpen", r.lowerOpen)
		_ = o.Set("upperOpen", r.upperOpen)
		_ = o.Set("includes", func(call jswani.FunctionCall) jswani.Value {
			k, kok := jsToIDBValue(vm, call.Argument(0))
			if !kok || !idbValidKey(k) {
				panic(s.namedError("DataError", "IDBKeyRange.includes: invalid key"))
			}
			return vm.ToValue(r.includes(k))
		})
		keyRanges[o] = r
		return o
	}

	_ = krCtor.Set("only", func(call jswani.FunctionCall) jswani.Value {
		k, kok := jsToIDBValue(vm, call.Argument(0))
		if !kok || !idbValidKey(k) {
			panic(s.namedError("DataError", "IDBKeyRange.only: invalid key"))
		}
		return wrapKeyRange(&idbKeyRange{lower: k, upper: k, hasLower: true, hasUpper: true}).Val()
	})
	_ = krCtor.Set("lowerBound", func(call jswani.FunctionCall) jswani.Value {
		k, kok := jsToIDBValue(vm, call.Argument(0))
		if !kok || !idbValidKey(k) {
			panic(s.namedError("DataError", "IDBKeyRange.lowerBound: invalid key"))
		}
		open := len(call.Arguments) > 1 && call.Argument(1).ToBoolean()
		return wrapKeyRange(&idbKeyRange{lower: k, hasLower: true, lowerOpen: open}).Val()
	})
	_ = krCtor.Set("upperBound", func(call jswani.FunctionCall) jswani.Value {
		k, kok := jsToIDBValue(vm, call.Argument(0))
		if !kok || !idbValidKey(k) {
			panic(s.namedError("DataError", "IDBKeyRange.upperBound: invalid key"))
		}
		open := len(call.Arguments) > 1 && call.Argument(1).ToBoolean()
		return wrapKeyRange(&idbKeyRange{upper: k, hasUpper: true, upperOpen: open}).Val()
	})
	_ = krCtor.Set("bound", func(call jswani.FunctionCall) jswani.Value {
		lo, lok := jsToIDBValue(vm, call.Argument(0))
		hi, hik := jsToIDBValue(vm, call.Argument(1))
		if !lok || !hik || !idbValidKey(lo) || !idbValidKey(hi) {
			panic(s.namedError("DataError", "IDBKeyRange.bound: invalid key"))
		}
		loOpen := len(call.Arguments) > 2 && call.Argument(2).ToBoolean()
		hiOpen := len(call.Arguments) > 3 && call.Argument(3).ToBoolean()
		cmp := idbCompareKeys(lo, hi)
		if cmp > 0 || (cmp == 0 && (loOpen || hiOpen)) {
			panic(s.namedError("DataError", "IDBKeyRange.bound: lower is greater than upper"))
		}
		return wrapKeyRange(&idbKeyRange{
			lower: lo, upper: hi, hasLower: true, hasUpper: true,
			lowerOpen: loOpen, upperOpen: hiOpen,
		}).Val()
	})

	queryToRange := func(v jswani.Value) (*idbKeyRange, bool) {
		if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
			return nil, true // match all
		}
		if o, ok := v.AsObject(); ok {
			if r, exists := keyRanges[o]; exists {
				return r, true
			}
		}
		k, kok := jsToIDBValue(vm, v)
		if !kok || !idbValidKey(k) {
			return nil, false
		}
		return &idbKeyRange{lower: k, upper: k, hasLower: true, hasUpper: true}, true
	}

	// Lightweight EventTarget helper for IDB objects.
	type idbListener struct {
		typ string
		val jswani.Value
		fn  jswani.Callable
	}
	// attachEvents wires addEventListener/removeEventListener and the
	// on<event> properties of an IDB object. The returned fire function
	// dispatches an event (with preventDefault support); the second
	// return reports whether the most recently fired event was canceled
	// — a canceled request error keeps its transaction alive.
	attachEvents := func(o *jswani.Object) (func(typ string, extra map[string]jswani.Value), func() bool) {
		var ls []*idbListener
		_ = o.Set("addEventListener", func(call jswani.FunctionCall) jswani.Value {
			typ := call.Argument(0).String()
			fn, ok := jswani.AssertFunction(call.Argument(1))
			if !ok {
				return jswani.Undefined()
			}
			for _, l := range ls {
				if l.typ == typ && l.val.StrictEquals(call.Argument(1)) {
					return jswani.Undefined()
				}
			}
			ls = append(ls, &idbListener{typ: typ, val: call.Argument(1), fn: fn})
			return jswani.Undefined()
		})
		_ = o.Set("removeEventListener", func(call jswani.FunctionCall) jswani.Value {
			typ := call.Argument(0).String()
			for i, l := range ls {
				if l.typ == typ && l.val.StrictEquals(call.Argument(1)) {
					ls = append(ls[:i:i], ls[i+1:]...)
					break
				}
			}
			return jswani.Undefined()
		})
		prevented := false
		fire := func(typ string, extra map[string]jswani.Value) {
			prevented = false
			ev := vm.NewObject()
			_ = ev.Set("type", typ)
			_ = ev.Set("target", o)
			_ = ev.Set("currentTarget", o)
			_ = ev.Set("preventDefault", func() { prevented = true })
			_ = ev.DefineAccessorProperty("defaultPrevented",
				vm.ToValue(func() bool { return prevented }),
				jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			for k, v := range extra {
				_ = ev.Set(k, v)
			}
			if on := o.Get("on" + typ); !on.IsZero() && !jswani.IsUndefined(on) && !jswani.IsNull(on) {
				if fn, ok := jswani.AssertFunction(on); ok {
					s.call("IDB on"+typ, fn, o.Val(), ev.Val())
				}
			}
			snap := append([]*idbListener(nil), ls...)
			for _, l := range snap {
				if l.typ == typ {
					s.call("IDB "+typ, l.fn, o.Val(), ev.Val())
				}
			}
		}
		return fire, func() bool { return prevented }
	}

	makeStringList := func(names func() []string) *jswani.Object {
		// Build an array-like DOMStringList snapshot.
		list := names()
		arr := make([]any, len(list))
		for i, n := range list {
			arr[i] = n
		}
		o := vm.NewArray(arr...)
		_ = o.Set("contains", func(name string) bool {
			for _, n := range names() {
				if n == name {
					return true
				}
			}
			return false
		})
		_ = o.Set("item", func(idx int) jswani.Value {
			cur := names()
			if idx < 0 || idx >= len(cur) {
				return jswani.Null()
			}
			return vm.ToValue(cur[idx])
		})
		return o
	}

	type idbReqState struct {
		obj       *jswani.Object
		fire      func(typ string, extra map[string]jswani.Value)
		prevented func() bool
		result    jswani.Value
		errVal    jswani.Value
		done      bool
		setState  func(res, errVal jswani.Value, done bool)
	}

	newRequest := func(proto *jswani.Object, source, tx jswani.Value) *idbReqState {
		o := vm.NewObject()
		_ = o.SetPrototype(proto)
		fire, prevented := attachEvents(o)
		st := &idbReqState{obj: o, fire: fire, prevented: prevented, result: jswani.Undefined(), errVal: jswani.Null()}
		st.setState = func(res, errVal jswani.Value, done bool) {
			st.result = res
			st.errVal = errVal
			st.done = done
		}
		_ = o.DefineAccessorProperty("result",
			vm.ToValue(func() jswani.Value { return st.result }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("error",
			vm.ToValue(func() jswani.Value { return st.errVal }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("readyState",
			vm.ToValue(func() string {
				if st.done {
					return "done"
				}
				return "pending"
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.Set("source", source)
		_ = o.Set("transaction", tx)
		_ = o.Set("onsuccess", jswani.Null())
		_ = o.Set("onerror", jswani.Null())
		if proto == openReqProto {
			_ = o.Set("onupgradeneeded", jswani.Null())
			_ = o.Set("onblocked", jswani.Null())
		}
		return st
	}

	type idbTxState struct {
		db         *idbDatabaseData
		committed  *idbDatabaseData
		baseStores map[string]*idbStoreData
		onFinish   func(jswani.Value)
		dbObj      *jswani.Object
		mode       string
		scope      map[string]bool
		scopeList  []string
		snapshots  map[string]idbStoreSnapshot
		obj        *jswani.Object
		fire       func(typ string, extra map[string]jswani.Value)
		pending    int
		aborted    bool
		finished   bool
		errVal     jswani.Value
		storeCache map[string]*jswani.Object
	}

	var wrapStore func(tx *idbTxState, st *idbStoreData) *jswani.Object

	// abortTx rolls a transaction back to its snapshots and fires the
	// abort event. A failed request aborts its transaction (the spec's
	// default; this engine's IDB events do not track preventDefault on
	// error events, so the abort is unconditional).
	abortTx := func(tx *idbTxState, errVal jswani.Value) {
		if tx.aborted || tx.finished {
			return
		}
		tx.aborted = true
		tx.finished = true
		if !errVal.IsZero() {
			tx.errVal = errVal
		} else if tx.onFinish != nil {
			tx.errVal = s.namedError("AbortError", "The database upgrade was aborted")
		}
		for name, snap := range tx.snapshots {
			if st, ok := tx.db.stores[name]; ok {
				st.restore(snap)
			}
		}
		s.scheduleInternalTask("IDBTransaction.abort", func() {
			tx.fire("abort", nil)
			if tx.onFinish != nil {
				tx.onFinish(tx.errVal)
			}
		})
	}

	finishTxIfIdle := func(tx *idbTxState) {
		if tx.finished || tx.aborted || tx.pending > 0 {
			return
		}
		if diskDir != "" && tx.mode != "readonly" {
			if current := tx.committed; current != nil && current.revision != tx.db.revision {
				for name, before := range tx.baseStores {
					cur := current.stores[name]
					if cur == before {
						continue
					}
					work := tx.db.stores[name]
					if cur == nil || work == nil {
						abortTx(tx, s.namedError("AbortError", "The object store changed in another transaction"))
						return
					}
					merged, err := mergeIDBStoreDelta(tx.snapshots[name], work, cur)
					if err != nil {
						abortTx(tx, s.namedError("ConstraintError", err.Error()))
						return
					}
					tx.db.stores[name] = merged
				}
				for name, store := range current.stores {
					if !tx.scope[name] {
						tx.db.stores[name] = store
					}
				}
				tx.db.revision = current.revision
			}
			if err := commitIDBWithMerge(diskDir, tx.db, tx.snapshots, tx.scope, tx.mode); err != nil {
				s.log("error", "IndexedDB commit: "+err.Error())
				abortTx(tx, s.namedError("UnknownError", "The database could not be saved"))
				return
			}
			if tx.committed != nil {
				*tx.committed = *tx.db
			}
		}
		tx.finished = true
		tx.fire("complete", nil)
		if tx.onFinish != nil {
			tx.onFinish(jswani.Null())
		}
	}

	scheduleTxRequest := func(tx *idbTxState, source *jswani.Object, work func() (jswani.Value, jswani.Value)) jswani.Value {
		if tx.aborted || tx.finished {
			panic(s.namedError("TransactionInactiveError", "The transaction has finished"))
		}
		req := newRequest(reqProto, source.Val(), tx.obj.Val())
		tx.pending++
		s.scheduleInternalTask("IDBRequest", func() {
			defer func() {
				tx.pending--
				if tx.pending == 0 {
					s.scheduleInternalTask("IDBTransaction.complete", func() {
						finishTxIfIdle(tx)
					})
				}
			}()
			if tx.aborted {
				errObj := s.namedError("AbortError", "The transaction was aborted")
				req.setState(jswani.Undefined(), errObj, true)
				req.fire("error", nil)
				return
			}
			res, errVal := work()
			if !errVal.IsZero() {
				req.setState(jswani.Undefined(), errVal, true)
				req.fire("error", nil)
				tx.fire("error", nil)
				// The transaction aborts unless a handler canceled
				// the request's error event.
				if !req.prevented() {
					abortTx(tx, errVal)
				}
				return
			}
			req.setState(res, jswani.Null(), true)
			req.fire("success", nil)
		})
		return req.obj.Val()
	}

	type cursorEntry struct {
		key        any
		primaryKey any
		val        any
	}

	openCursorHelper := func(tx *idbTxState, st *idbStoreData, source *jswani.Object, buildEntries func() []cursorEntry, queryVal, dirVal jswani.Value, keysOnly bool) jswani.Value {
		rng, ok := queryToRange(queryVal)
		if !ok {
			panic(s.namedError("DataError", "openCursor: invalid key or range"))
		}
		dir := "next"
		if !dirVal.IsZero() && !jswani.IsUndefined(dirVal) && !jswani.IsNull(dirVal) {
			dir = dirVal.String()
		}
		switch dir {
		case "next", "nextunique", "prev", "prevunique":
		default:
			panic(vm.NewTypeError("openCursor: invalid direction " + dir))
		}
		if tx.aborted || tx.finished {
			panic(s.namedError("TransactionInactiveError", "The transaction has finished"))
		}

		req := newRequest(reqProto, source.Val(), tx.obj.Val())
		all := buildEntries()
		var filtered []cursorEntry
		for _, e := range all {
			if rng == nil || rng.includes(e.key) {
				filtered = append(filtered, e)
			}
		}
		if dir == "prev" || dir == "prevunique" {
			for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
				filtered[i], filtered[j] = filtered[j], filtered[i]
			}
		}
		if dir == "nextunique" || dir == "prevunique" {
			var uniq []cursorEntry
			for _, e := range filtered {
				if len(uniq) == 0 || idbCompareKeys(uniq[len(uniq)-1].key, e.key) != 0 {
					uniq = append(uniq, e)
				}
			}
			filtered = uniq
		}

		pos := 0
		var advanceCursor func()
		advanceCursor = func() {
			tx.pending++
			s.scheduleInternalTask("IDBCursor", func() {
				defer func() {
					tx.pending--
					if tx.pending == 0 {
						s.scheduleInternalTask("IDBTransaction.complete", func() {
							finishTxIfIdle(tx)
						})
					}
				}()
				if tx.aborted {
					req.setState(jswani.Undefined(), s.namedError("AbortError", "The transaction was aborted"), true)
					req.fire("error", nil)
					return
				}
				if pos >= len(filtered) {
					req.setState(jswani.Null(), jswani.Null(), true)
					req.fire("success", nil)
					return
				}
				cur := filtered[pos]
				co := vm.NewObject()
				if keysOnly {
					_ = co.SetPrototype(cursorProto)
				} else {
					_ = co.SetPrototype(cursorValProto)
					_ = co.Set("value", idbValueToJS(vm, cur.val))
				}
				_ = co.Set("source", source)
				_ = co.Set("direction", dir)
				_ = co.Set("key", idbValueToJS(vm, cur.key))
				_ = co.Set("primaryKey", idbValueToJS(vm, cur.primaryKey))
				_ = co.Set("request", req.obj)

				moved := false
				_ = co.Set("continue", func(call jswani.FunctionCall) jswani.Value {
					if moved {
						panic(s.namedError("InvalidStateError", "Cursor has already been continued"))
					}
					moved = true
					if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) && !jswani.IsNull(call.Argument(0)) {
						target, tok := jsToIDBValue(vm, call.Argument(0))
						if !tok || !idbValidKey(target) {
							panic(s.namedError("DataError", "IDBCursor.continue: invalid key"))
						}
						pos++
						for pos < len(filtered) {
							c := idbCompareKeys(filtered[pos].key, target)
							if (dir == "next" || dir == "nextunique") && c >= 0 {
								break
							}
							if (dir == "prev" || dir == "prevunique") && c <= 0 {
								break
							}
							pos++
						}
					} else {
						pos++
					}
					req.done = false
					advanceCursor()
					return jswani.Undefined()
				})
				_ = co.Set("advance", func(call jswani.FunctionCall) jswani.Value {
					if moved {
						panic(s.namedError("InvalidStateError", "Cursor has already been continued"))
					}
					n := int(call.Argument(0).ToInteger())
					if n <= 0 {
						panic(vm.NewTypeError("IDBCursor.advance: count must be positive"))
					}
					moved = true
					pos += n
					req.done = false
					advanceCursor()
					return jswani.Undefined()
				})
				_ = co.Set("update", func(call jswani.FunctionCall) jswani.Value {
					if tx.mode == "readonly" {
						panic(s.namedError("ReadOnlyError", "Cannot update in a readonly transaction"))
					}
					newVal, vok := jsToIDBValue(vm, call.Argument(0))
					if !vok {
						panic(s.namedError("DataCloneError", "The value could not be cloned"))
					}
					pk := cur.primaryKey
					if st.hasKeyPath {
						// The updated value must carry the cursor's
						// primary key; anything else is a DataError,
						// never a silent insert under a new key.
						nk, ok := extractKeyByPath(newVal, st.keyPath, st.isCompound)
						if !ok || idbCompareKeys(nk, pk) != 0 {
							panic(s.namedError("DataError", "IDBCursor.update: the value's key does not match the cursor's primary key"))
						}
					}
					return scheduleTxRequest(tx, co, func() (jswani.Value, jswani.Value) {
						var k any
						var errName string
						var err error
						if st.hasKeyPath {
							k, errName, err = st.putRecord(newVal, nil, false)
						} else {
							k, errName, err = st.putRecord(newVal, pk, false)
						}
						if err != nil {
							return jswani.Value{}, s.namedError(errName, err.Error())
						}
						return idbValueToJS(vm, k), jswani.Value{}
					})
				})
				_ = co.Set("delete", func(jswani.FunctionCall) jswani.Value {
					if tx.mode == "readonly" {
						panic(s.namedError("ReadOnlyError", "Cannot delete in a readonly transaction"))
					}
					pk := cur.primaryKey
					return scheduleTxRequest(tx, co, func() (jswani.Value, jswani.Value) {
						if idx, ok := st.findIndex(pk); ok {
							st.records = append(st.records[:idx], st.records[idx+1:]...)
						}
						return jswani.Undefined(), jswani.Value{}
					})
				})

				req.setState(co.Val(), jswani.Null(), true)
				req.fire("success", nil)
			})
		}
		advanceCursor()
		return req.obj.Val()
	}

	wrapIndex := func(tx *idbTxState, st *idbStoreData, idx *idbIndexData, storeObj *jswani.Object) *jswani.Object {
		io := vm.NewObject()
		_ = io.SetPrototype(indexProto)
		_ = io.Set("name", idx.name)
		_ = io.Set("objectStore", storeObj)
		if idx.isCompound {
			arr := make([]any, len(idx.keyPath))
			for i, p := range idx.keyPath {
				arr[i] = p
			}
			_ = io.Set("keyPath", vm.NewArray(arr...))
		} else if len(idx.keyPath) == 1 {
			_ = io.Set("keyPath", idx.keyPath[0])
		}
		_ = io.Set("unique", idx.unique)
		_ = io.Set("multiEntry", idx.multiEntry)

		buildIdxEntries := func() []cursorEntry {
			var out []cursorEntry
			for _, rec := range st.records {
				for _, ik := range st.indexKeysForRecord(idx, rec.val) {
					out = append(out, cursorEntry{
						key:        cloneIDBValue(ik),
						primaryKey: cloneIDBValue(rec.key),
						val:        cloneIDBValue(rec.val),
					})
				}
			}
			sort.SliceStable(out, func(i, j int) bool {
				c := idbCompareKeys(out[i].key, out[j].key)
				if c != 0 {
					return c < 0
				}
				return idbCompareKeys(out[i].primaryKey, out[j].primaryKey) < 0
			})
			return out
		}

		_ = io.Set("get", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 1 || jswani.IsUndefined(call.Argument(0)) || jswani.IsNull(call.Argument(0)) {
				panic(s.namedError("DataError", "IDBIndex.get: a key or range is required"))
			}
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.get: invalid key"))
			}
			return scheduleTxRequest(tx, io, func() (jswani.Value, jswani.Value) {
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						return idbValueToJS(vm, e.val), jswani.Value{}
					}
				}
				return jswani.Undefined(), jswani.Value{}
			})
		})
		_ = io.Set("getKey", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 1 || jswani.IsUndefined(call.Argument(0)) || jswani.IsNull(call.Argument(0)) {
				panic(s.namedError("DataError", "IDBIndex.getKey: a key or range is required"))
			}
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.getKey: invalid key"))
			}
			return scheduleTxRequest(tx, io, func() (jswani.Value, jswani.Value) {
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						return idbValueToJS(vm, e.primaryKey), jswani.Value{}
					}
				}
				return jswani.Undefined(), jswani.Value{}
			})
		})
		_ = io.Set("getAll", func(call jswani.FunctionCall) jswani.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.getAll: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, io, func() (jswani.Value, jswani.Value) {
				var out []any
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						out = append(out, idbValueToJS(vm, e.val))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...).Val(), jswani.Value{}
			})
		})
		_ = io.Set("getAllKeys", func(call jswani.FunctionCall) jswani.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.getAllKeys: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, io, func() (jswani.Value, jswani.Value) {
				var out []any
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						out = append(out, idbValueToJS(vm, e.primaryKey))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...).Val(), jswani.Value{}
			})
		})
		_ = io.Set("count", func(call jswani.FunctionCall) jswani.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.count: invalid key"))
			}
			return scheduleTxRequest(tx, io, func() (jswani.Value, jswani.Value) {
				n := 0
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						n++
					}
				}
				return vm.ToValue(n), jswani.Value{}
			})
		})
		_ = io.Set("openCursor", func(call jswani.FunctionCall) jswani.Value {
			return openCursorHelper(tx, st, io, buildIdxEntries, call.Argument(0), call.Argument(1), false)
		})
		_ = io.Set("openKeyCursor", func(call jswani.FunctionCall) jswani.Value {
			return openCursorHelper(tx, st, io, buildIdxEntries, call.Argument(0), call.Argument(1), true)
		})
		return io
	}

	wrapStore = func(tx *idbTxState, st *idbStoreData) *jswani.Object {
		if cached, ok := tx.storeCache[st.name]; ok {
			return cached
		}
		so := vm.NewObject()
		_ = so.SetPrototype(storeProto)
		_ = so.Set("name", st.name)
		if !st.hasKeyPath {
			_ = so.Set("keyPath", jswani.Null())
		} else if st.isCompound {
			arr := make([]any, len(st.keyPath))
			for i, p := range st.keyPath {
				arr[i] = p
			}
			_ = so.Set("keyPath", vm.NewArray(arr...))
		} else {
			_ = so.Set("keyPath", st.keyPath[0])
		}
		_ = so.Set("autoIncrement", st.autoIncrement)
		_ = so.Set("transaction", tx.obj)
		_ = so.DefineAccessorProperty("indexNames",
			vm.ToValue(func() jswani.Value {
				return makeStringList(func() []string { return st.indexOrder }).Val()
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

		writeOp := func(call jswani.FunctionCall, noOverwrite bool) jswani.Value {
			if tx.mode == "readonly" {
				panic(s.namedError("ReadOnlyError", "The transaction is read-only"))
			}
			val, vok := jsToIDBValue(vm, call.Argument(0))
			if !vok {
				panic(s.namedError("DataCloneError", "The value could not be cloned"))
			}
			var expKey any
			if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) {
				ek, eok := jsToIDBValue(vm, call.Argument(1))
				if !eok {
					panic(s.namedError("DataCloneError", "The key could not be cloned"))
				}
				expKey = ek
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				k, errName, err := st.putRecord(val, expKey, noOverwrite)
				if err != nil {
					return jswani.Value{}, s.namedError(errName, err.Error())
				}
				return idbValueToJS(vm, k), jswani.Value{}
			})
		}
		_ = so.Set("put", func(call jswani.FunctionCall) jswani.Value { return writeOp(call, false) })
		_ = so.Set("add", func(call jswani.FunctionCall) jswani.Value { return writeOp(call, true) })

		_ = so.Set("get", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 1 || jswani.IsUndefined(call.Argument(0)) || jswani.IsNull(call.Argument(0)) {
				panic(s.namedError("DataError", "IDBObjectStore.get: a key or range is required"))
			}
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.get: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						return idbValueToJS(vm, cloneIDBValue(rec.val)), jswani.Value{}
					}
				}
				return jswani.Undefined(), jswani.Value{}
			})
		})
		_ = so.Set("getKey", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 1 || jswani.IsUndefined(call.Argument(0)) || jswani.IsNull(call.Argument(0)) {
				panic(s.namedError("DataError", "IDBObjectStore.getKey: a key or range is required"))
			}
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.getKey: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						return idbValueToJS(vm, cloneIDBValue(rec.key)), jswani.Value{}
					}
				}
				return jswani.Undefined(), jswani.Value{}
			})
		})
		_ = so.Set("getAll", func(call jswani.FunctionCall) jswani.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.getAll: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				var out []any
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						out = append(out, idbValueToJS(vm, cloneIDBValue(rec.val)))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...).Val(), jswani.Value{}
			})
		})
		_ = so.Set("getAllKeys", func(call jswani.FunctionCall) jswani.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.getAllKeys: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				var out []any
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						out = append(out, idbValueToJS(vm, cloneIDBValue(rec.key)))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...).Val(), jswani.Value{}
			})
		})
		_ = so.Set("delete", func(call jswani.FunctionCall) jswani.Value {
			if tx.mode == "readonly" {
				panic(s.namedError("ReadOnlyError", "The transaction is read-only"))
			}
			if len(call.Arguments) < 1 || jswani.IsUndefined(call.Argument(0)) || jswani.IsNull(call.Argument(0)) {
				panic(s.namedError("DataError", "IDBObjectStore.delete: a key or range is required"))
			}
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.delete: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				kept := st.records[:0]
				for _, rec := range st.records {
					if rng != nil && rng.includes(rec.key) {
						continue
					}
					kept = append(kept, rec)
				}
				st.records = kept
				return jswani.Undefined(), jswani.Value{}
			})
		})
		_ = so.Set("clear", func(jswani.FunctionCall) jswani.Value {
			if tx.mode == "readonly" {
				panic(s.namedError("ReadOnlyError", "The transaction is read-only"))
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				st.records = nil
				return jswani.Undefined(), jswani.Value{}
			})
		})
		_ = so.Set("count", func(call jswani.FunctionCall) jswani.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.count: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (jswani.Value, jswani.Value) {
				n := 0
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						n++
					}
				}
				return vm.ToValue(n), jswani.Value{}
			})
		})

		buildStoreEntries := func() []cursorEntry {
			out := make([]cursorEntry, len(st.records))
			for i, rec := range st.records {
				out[i] = cursorEntry{
					key:        cloneIDBValue(rec.key),
					primaryKey: cloneIDBValue(rec.key),
					val:        cloneIDBValue(rec.val),
				}
			}
			return out
		}
		_ = so.Set("openCursor", func(call jswani.FunctionCall) jswani.Value {
			return openCursorHelper(tx, st, so, buildStoreEntries, call.Argument(0), call.Argument(1), false)
		})
		_ = so.Set("openKeyCursor", func(call jswani.FunctionCall) jswani.Value {
			return openCursorHelper(tx, st, so, buildStoreEntries, call.Argument(0), call.Argument(1), true)
		})

		_ = so.Set("createIndex", func(call jswani.FunctionCall) jswani.Value {
			if tx.mode != "versionchange" {
				panic(s.namedError("InvalidStateError", "createIndex can only be called during a versionchange transaction"))
			}
			name := call.Argument(0).String()
			if _, exists := st.indexes[name]; exists {
				panic(s.namedError("ConstraintError", "Index already exists: "+name))
			}
			kp, isComp, has := parseKeyPathArg(call.Argument(1))
			if !has {
				panic(s.namedError("SyntaxError", "Invalid keyPath"))
			}
			idx := &idbIndexData{name: name, keyPath: kp, isCompound: isComp}
			if len(call.Arguments) > 2 && !jswani.IsUndefined(call.Argument(2)) && !jswani.IsNull(call.Argument(2)) {
				if opts, ok := call.Argument(2).AsObject(); ok {
					if u := opts.Get("unique"); !u.IsZero() && !jswani.IsUndefined(u) {
						idx.unique = u.ToBoolean()
					}
					if m := opts.Get("multiEntry"); !m.IsZero() && !jswani.IsUndefined(m) {
						idx.multiEntry = m.ToBoolean()
					}
				}
			}
			if idx.unique {
				// Creating a unique index over existing records fails
				// when two records share an index key.
				var seen []any
				for _, rec := range st.records {
					for _, k := range st.indexKeysForRecord(idx, rec.val) {
						dup := false
						for _, prev := range seen {
							if idbCompareKeys(prev, k) == 0 {
								dup = true
								break
							}
						}
						if dup {
							panic(s.namedError("ConstraintError", "createIndex: duplicate key for unique index "+name))
						}
						seen = append(seen, k)
					}
				}
			}
			st.indexes[name] = idx
			st.indexOrder = append(st.indexOrder, name)
			sort.Strings(st.indexOrder)
			return wrapIndex(tx, st, idx, so).Val()
		})
		_ = so.Set("deleteIndex", func(call jswani.FunctionCall) jswani.Value {
			if tx.mode != "versionchange" {
				panic(s.namedError("InvalidStateError", "deleteIndex can only be called during a versionchange transaction"))
			}
			name := call.Argument(0).String()
			if _, exists := st.indexes[name]; !exists {
				panic(s.namedError("NotFoundError", "Index not found: "+name))
			}
			delete(st.indexes, name)
			kept := st.indexOrder[:0]
			for _, n := range st.indexOrder {
				if n != name {
					kept = append(kept, n)
				}
			}
			st.indexOrder = kept
			return jswani.Undefined()
		})
		_ = so.Set("index", func(call jswani.FunctionCall) jswani.Value {
			name := call.Argument(0).String()
			idx, exists := st.indexes[name]
			if !exists {
				panic(s.namedError("NotFoundError", "Index not found: "+name))
			}
			return wrapIndex(tx, st, idx, so).Val()
		})

		tx.storeCache[st.name] = so
		return so
	}

	newTransaction := func(db *idbDatabaseData, dbObj *jswani.Object, names []string, mode string, autoComplete bool) *idbTxState {
		var committed *idbDatabaseData
		var baseStores map[string]*idbStoreData
		if diskDir != "" && mode == "readwrite" {
			// Keep in-flight writes private until their snapshot is committed.
			committed = db
			baseStores = make(map[string]*idbStoreData, len(names))
			working := *db
			working.stores = make(map[string]*idbStoreData, len(db.stores))
			for name, store := range db.stores {
				working.stores[name] = store
			}
			for _, name := range names {
				if store := db.stores[name]; store != nil {
					baseStores[name] = store
					copy := *store
					copy.restore(store.snapshot())
					working.stores[name] = &copy
				}
			}
			db = &working
		}
		scope := map[string]bool{}
		snaps := map[string]idbStoreSnapshot{}
		for _, n := range names {
			scope[n] = true
			if st, ok := db.stores[n]; ok && mode != "readonly" {
				snaps[n] = st.snapshot()
			}
		}
		to := vm.NewObject()
		_ = to.SetPrototype(txProto)
		fire, _ := attachEvents(to)
		tx := &idbTxState{
			db:         db,
			committed:  committed,
			baseStores: baseStores,
			dbObj:      dbObj,
			mode:       mode,
			scope:      scope,
			scopeList:  append([]string(nil), names...),
			snapshots:  snaps,
			obj:        to,
			fire:       fire,
			errVal:     jswani.Null(),
			storeCache: map[string]*jswani.Object{},
		}
		_ = to.Set("db", dbObj)
		_ = to.Set("mode", mode)
		_ = to.DefineAccessorProperty("error",
			vm.ToValue(func() jswani.Value { return tx.errVal }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = to.DefineAccessorProperty("objectStoreNames",
			vm.ToValue(func() jswani.Value {
				return makeStringList(func() []string {
					if mode == "versionchange" {
						return db.storeOrder
					}
					return tx.scopeList
				}).Val()
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = to.Set("oncomplete", jswani.Null())
		_ = to.Set("onerror", jswani.Null())
		_ = to.Set("onabort", jswani.Null())

		_ = to.Set("objectStore", func(call jswani.FunctionCall) jswani.Value {
			name := call.Argument(0).String()
			if mode != "versionchange" && !tx.scope[name] {
				panic(s.namedError("NotFoundError", "Object store not in transaction scope: "+name))
			}
			st, exists := db.stores[name]
			if !exists {
				panic(s.namedError("NotFoundError", "Object store not found: "+name))
			}
			return wrapStore(tx, st).Val()
		})
		_ = to.Set("abort", func(jswani.FunctionCall) jswani.Value {
			abortTx(tx, jswani.Value{})
			return jswani.Undefined()
		})
		_ = to.Set("commit", func(jswani.FunctionCall) jswani.Value {
			return jswani.Undefined()
		})

		if autoComplete {
			s.scheduleInternalTask("IDBTransaction.autoComplete", func() {
				finishTxIfIdle(tx)
			})
		}
		return tx
	}

	wrapDatabase := func(db *idbDatabaseData, activeUpgradeTx **idbTxState) *jswani.Object {
		do := vm.NewObject()
		_ = do.SetPrototype(dbProto)
		attachEvents(do)
		_ = do.Set("name", db.name)
		_ = do.DefineAccessorProperty("version",
			vm.ToValue(func() int64 { return db.version }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = do.DefineAccessorProperty("objectStoreNames",
			vm.ToValue(func() jswani.Value {
				return makeStringList(func() []string { return db.storeOrder }).Val()
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = do.Set("onabort", jswani.Null())
		_ = do.Set("onclose", jswani.Null())
		_ = do.Set("onerror", jswani.Null())
		_ = do.Set("onversionchange", jswani.Null())

		closed := false
		_ = do.Set("close", func(jswani.FunctionCall) jswani.Value {
			closed = true
			return jswani.Undefined()
		})
		_ = do.Set("createObjectStore", func(call jswani.FunctionCall) jswani.Value {
			if activeUpgradeTx == nil || *activeUpgradeTx == nil {
				panic(s.namedError("InvalidStateError", "createObjectStore can only be called during a versionchange transaction"))
			}
			name := call.Argument(0).String()
			if _, exists := db.stores[name]; exists {
				panic(s.namedError("ConstraintError", "Object store already exists: "+name))
			}
			st := &idbStoreData{
				name:    name,
				indexes: map[string]*idbIndexData{},
			}
			if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
				if opts, ok := call.Argument(1).AsObject(); ok {
					if kpVal := opts.Get("keyPath"); !kpVal.IsZero() && !jswani.IsUndefined(kpVal) && !jswani.IsNull(kpVal) {
						kp, isComp, has := parseKeyPathArg(kpVal)
						st.keyPath = kp
						st.isCompound = isComp
						st.hasKeyPath = has
					}
					if aiVal := opts.Get("autoIncrement"); !aiVal.IsZero() && !jswani.IsUndefined(aiVal) {
						st.autoIncrement = aiVal.ToBoolean()
					}
				}
			}
			if st.autoIncrement && st.isCompound {
				panic(s.namedError("InvalidAccessError", "createObjectStore: an array keyPath cannot be combined with autoIncrement"))
			}
			db.stores[name] = st
			db.storeOrder = append(db.storeOrder, name)
			sort.Strings(db.storeOrder)
			return wrapStore(*activeUpgradeTx, st).Val()
		})
		_ = do.Set("deleteObjectStore", func(call jswani.FunctionCall) jswani.Value {
			if activeUpgradeTx == nil || *activeUpgradeTx == nil {
				panic(s.namedError("InvalidStateError", "deleteObjectStore can only be called during a versionchange transaction"))
			}
			name := call.Argument(0).String()
			if _, exists := db.stores[name]; !exists {
				panic(s.namedError("NotFoundError", "Object store not found: "+name))
			}
			delete(db.stores, name)
			kept := db.storeOrder[:0]
			for _, n := range db.storeOrder {
				if n != name {
					kept = append(kept, n)
				}
			}
			db.storeOrder = kept
			return jswani.Undefined()
		})
		_ = do.Set("transaction", func(call jswani.FunctionCall) jswani.Value {
			if closed {
				panic(s.namedError("InvalidStateError", "The database connection is closing"))
			}
			var names []string
			arg := call.Argument(0)
			if str, ok := arg.Export().(string); ok {
				names = []string{str}
			} else if o, ok := arg.AsObject(); ok {
				n := int(o.Get("length").ToInteger())
				for i := 0; i < n; i++ {
					names = append(names, o.Get(itoa(i)).String())
				}
			}
			if len(names) == 0 {
				panic(s.namedError("InvalidAccessError", "transaction: storeNames cannot be empty"))
			}
			for _, n := range names {
				if _, exists := db.stores[n]; !exists {
					panic(s.namedError("NotFoundError", "Object store not found: "+n))
				}
			}
			mode := "readonly"
			if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
				mode = call.Argument(1).String()
			}
			if mode != "readonly" && mode != "readwrite" {
				panic(vm.NewTypeError("transaction: invalid mode " + mode))
			}
			tx := newTransaction(db, do, names, mode, true)
			return tx.obj.Val()
		})
		return do
	}

	// Session database map
	dbs := map[string]*idbDatabaseData{}

	factory := vm.NewObject()
	_ = factory.SetPrototype(factoryProto)

	_ = factory.Set("open", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("indexedDB.open: database name is required"))
		}
		name := call.Argument(0).String()
		var reqVersion int64
		hasVersion := false
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) {
			vf := call.Argument(1).ToFloat()
			if math.IsNaN(vf) || vf < 1 || vf != math.Trunc(vf) {
				panic(vm.NewTypeError("indexedDB.open: version must be a positive integer"))
			}
			reqVersion = int64(vf)
			hasVersion = true
		}

		req := newRequest(openReqProto, jswani.Null(), jswani.Null())
		s.scheduleInternalTask("indexedDB.open", func() {
			db, exists := dbs[name]
			if diskDir != "" {
				stored, err := loadIDB(idbFile(diskDir, name))
				if err != nil {
					s.log("error", "IndexedDB open: "+err.Error())
					req.setState(jswani.Undefined(), s.namedError("UnknownError", "The database could not be opened"), true)
					req.fire("error", nil)
					return
				}
				if stored == nil || !exists || stored.revision != db.revision {
					db, exists = stored, stored != nil
				}
			}
			oldVersion := int64(0)
			if exists {
				oldVersion = db.version
			}
			targetVersion := reqVersion
			if !hasVersion {
				if exists {
					targetVersion = db.version
				} else {
					targetVersion = 1
				}
			}
			if exists && targetVersion < db.version {
				errObj := s.namedError("VersionError", "The requested version is less than the existing version")
				req.setState(jswani.Undefined(), errObj, true)
				req.fire("error", nil)
				return
			}
			if !exists {
				db = &idbDatabaseData{
					name:   name,
					stores: map[string]*idbStoreData{},
				}
			}
			if exists && targetVersion > oldVersion && diskDir != "" {
				// The upgrade can change the schema. Keep those changes
				// private until the versionchange transaction commits.
				working := *db
				working.storeOrder = append([]string(nil), db.storeOrder...)
				working.stores = make(map[string]*idbStoreData, len(db.stores))
				for name, store := range db.stores {
					copy := *store
					copy.restore(store.snapshot())
					copy.indexOrder = append([]string(nil), store.indexOrder...)
					copy.indexes = make(map[string]*idbIndexData, len(store.indexes))
					for name, index := range store.indexes {
						copy.indexes[name] = index
					}
					working.stores[name] = &copy
				}
				db = &working
			}

			var upgradeTx *idbTxState
			dbObj := wrapDatabase(db, &upgradeTx)

			if targetVersion > oldVersion {
				db.version = targetVersion
				upgradeTx = newTransaction(db, dbObj, db.storeOrder, "versionchange", false)
				tx := upgradeTx
				tx.onFinish = func(errVal jswani.Value) {
					upgradeTx = nil
					_ = req.obj.Set("transaction", jswani.Null())
					if !jswani.IsNull(errVal) {
						req.setState(jswani.Undefined(), errVal, true)
						req.fire("error", nil)
						return
					}
					dbs[name] = db
					req.setState(dbObj.Val(), jswani.Null(), true)
					req.fire("success", nil)
				}
				_ = req.obj.Set("transaction", upgradeTx.obj)
				req.setState(dbObj.Val(), jswani.Null(), true)
				req.fire("upgradeneeded", map[string]jswani.Value{
					"oldVersion": vm.ToValue(oldVersion),
					"newVersion": vm.ToValue(targetVersion),
				})
				s.scheduleInternalTask("IDBTransaction.complete", func() { finishTxIfIdle(tx) })
				return
			}

			dbs[name] = db
			req.setState(dbObj.Val(), jswani.Null(), true)
			req.fire("success", nil)
		})
		return req.obj.Val()
	})

	_ = factory.Set("deleteDatabase", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("indexedDB.deleteDatabase: database name is required"))
		}
		name := call.Argument(0).String()
		req := newRequest(openReqProto, jswani.Null(), jswani.Null())
		s.scheduleInternalTask("indexedDB.deleteDatabase", func() {
			oldVersion := int64(0)
			db := dbs[name]
			if diskDir != "" {
				var err error
				db, err = loadIDB(idbFile(diskDir, name))
				if err == nil && db != nil {
					err = commitIDB(diskDir, db, true)
				}
				if err != nil {
					s.log("error", "IndexedDB delete: "+err.Error())
					req.setState(jswani.Undefined(), s.namedError("UnknownError", "The database could not be deleted"), true)
					req.fire("error", nil)
					return
				}
			}
			if db != nil {
				oldVersion = db.version
			}
			delete(dbs, name)
			req.setState(jswani.Undefined(), jswani.Null(), true)
			req.fire("success", map[string]jswani.Value{
				"oldVersion": vm.ToValue(oldVersion),
				"newVersion": jswani.Null(),
			})
		})
		return req.obj.Val()
	})

	_ = factory.Set("databases", func(jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		catalog := make(map[string]int64, len(dbs))
		for name, db := range dbs {
			catalog[name] = db.version
		}
		if diskDir != "" {
			clear(catalog)
			files, err := os.ReadDir(diskDir)
			if err != nil && !os.IsNotExist(err) {
				s.log("error", "IndexedDB catalog: "+err.Error())
				_ = reject(s.namedError("UnknownError", "The database catalog could not be read"))
				return vm.ToValue(p)
			}
			for _, file := range files {
				if file.IsDir() || !strings.HasSuffix(file.Name(), ".idb") {
					continue
				}
				db, err := loadIDB(filepath.Join(diskDir, file.Name()))
				if err != nil {
					s.log("error", "IndexedDB catalog: "+err.Error())
					_ = reject(s.namedError("UnknownError", "The database catalog could not be read"))
					return vm.ToValue(p)
				}
				if db != nil {
					catalog[db.name] = db.version
				}
			}
		}
		names := make([]string, 0, len(catalog))
		for k := range catalog {
			names = append(names, k)
		}
		sort.Strings(names)
		out := make([]any, len(names))
		for i, k := range names {
			info := vm.NewObject()
			_ = info.Set("name", k)
			_ = info.Set("version", catalog[k])
			out[i] = info
		}
		_ = resolve(vm.NewArray(out...))
		return vm.ToValue(p)
	})

	_ = factory.Set("cmp", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("indexedDB.cmp: 2 arguments required"))
		}
		a, aok := jsToIDBValue(vm, call.Argument(0))
		b, bok := jsToIDBValue(vm, call.Argument(1))
		if !aok || !bok || !idbValidKey(a) || !idbValidKey(b) {
			panic(s.namedError("DataError", "indexedDB.cmp: invalid key"))
		}
		return vm.ToValue(idbCompareKeys(a, b))
	})

	_ = vm.Set("indexedDB", factory)
}
