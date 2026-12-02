//go:build asagao_js

package scripting

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// In-memory IndexedDB implementation (Issue #113).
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

func jsToIDBValue(vm *goja.Runtime, v goja.Value) any {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	if o, ok := v.(*goja.Object); ok {
		// Check for Date
		if o.ClassName() == "Date" {
			if getTime, ok := goja.AssertFunction(o.Get("getTime")); ok {
				if msVal, err := getTime(o); err == nil {
					ms := msVal.ToFloat()
					if !math.IsNaN(ms) {
						return time.UnixMilli(int64(ms)).UTC()
					}
				}
			}
		}
		// Check for ArrayBuffer / TypedArray
		if buf, off, length, ok := viewBytes(v); ok {
			cp := make([]byte, length)
			copy(cp, buf[off:off+length])
			return cp
		}
		// Check for Array
		if o.ClassName() == "Array" {
			n := int(o.Get("length").ToInteger())
			arr := make([]any, n)
			for i := 0; i < n; i++ {
				arr[i] = jsToIDBValue(vm, o.Get(itoa(i)))
			}
			return arr
		}
		// Plain object
		m := map[string]any{}
		for _, k := range o.Keys() {
			fv := o.Get(k)
			if fv == nil || goja.IsUndefined(fv) {
				continue
			}
			m[k] = jsToIDBValue(vm, fv)
		}
		return m
	}
	exp := v.Export()
	switch x := exp.(type) {
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case float64, bool, string:
		return x
	default:
		return exp
	}
}

func idbValueToJS(vm *goja.Runtime, v any) goja.Value {
	switch x := v.(type) {
	case nil:
		return goja.Null()
	case bool, float64, int64, int, string:
		return vm.ToValue(x)
	case time.Time:
		if dateCtor, ok := goja.AssertConstructor(vm.Get("Date")); ok {
			if d, err := dateCtor(nil, vm.ToValue(float64(x.UnixMilli()))); err == nil {
				return d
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
		return vm.NewArray(vals...)
	case map[string]any:
		o := vm.NewObject()
		for k, e := range x {
			_ = o.Set(k, idbValueToJS(vm, e))
		}
		return o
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

func parseKeyPathArg(v goja.Value) (paths []string, isCompound bool, has bool) {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil, false, false
	}
	if o, ok := v.(*goja.Object); ok && o.ClassName() == "Array" {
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
func (s *gojaSession) installIndexedDB() {
	vm := s.vm

	makeInterface := func(name string) (*goja.Object, *goja.Object) {
		proto := vm.NewObject()
		proto.DefineDataPropertySymbol(goja.SymToStringTag, vm.ToValue(name),
			goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
		ctor := vm.ToValue(func(goja.ConstructorCall) *goja.Object {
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
	keyRanges := map[*goja.Object]*idbKeyRange{}
	wrapKeyRange := func(r *idbKeyRange) *goja.Object {
		o := vm.NewObject()
		_ = o.SetPrototype(krProto)
		if r.hasLower {
			_ = o.Set("lower", idbValueToJS(vm, r.lower))
		} else {
			_ = o.Set("lower", goja.Undefined())
		}
		if r.hasUpper {
			_ = o.Set("upper", idbValueToJS(vm, r.upper))
		} else {
			_ = o.Set("upper", goja.Undefined())
		}
		_ = o.Set("lowerOpen", r.lowerOpen)
		_ = o.Set("upperOpen", r.upperOpen)
		_ = o.Set("includes", func(call goja.FunctionCall) goja.Value {
			k := jsToIDBValue(vm, call.Argument(0))
			if !idbValidKey(k) {
				panic(s.namedError("DataError", "IDBKeyRange.includes: invalid key"))
			}
			return vm.ToValue(r.includes(k))
		})
		keyRanges[o] = r
		return o
	}

	_ = krCtor.Set("only", func(call goja.FunctionCall) goja.Value {
		k := jsToIDBValue(vm, call.Argument(0))
		if !idbValidKey(k) {
			panic(s.namedError("DataError", "IDBKeyRange.only: invalid key"))
		}
		return wrapKeyRange(&idbKeyRange{lower: k, upper: k, hasLower: true, hasUpper: true})
	})
	_ = krCtor.Set("lowerBound", func(call goja.FunctionCall) goja.Value {
		k := jsToIDBValue(vm, call.Argument(0))
		if !idbValidKey(k) {
			panic(s.namedError("DataError", "IDBKeyRange.lowerBound: invalid key"))
		}
		open := len(call.Arguments) > 1 && call.Argument(1).ToBoolean()
		return wrapKeyRange(&idbKeyRange{lower: k, hasLower: true, lowerOpen: open})
	})
	_ = krCtor.Set("upperBound", func(call goja.FunctionCall) goja.Value {
		k := jsToIDBValue(vm, call.Argument(0))
		if !idbValidKey(k) {
			panic(s.namedError("DataError", "IDBKeyRange.upperBound: invalid key"))
		}
		open := len(call.Arguments) > 1 && call.Argument(1).ToBoolean()
		return wrapKeyRange(&idbKeyRange{upper: k, hasUpper: true, upperOpen: open})
	})
	_ = krCtor.Set("bound", func(call goja.FunctionCall) goja.Value {
		lo := jsToIDBValue(vm, call.Argument(0))
		hi := jsToIDBValue(vm, call.Argument(1))
		if !idbValidKey(lo) || !idbValidKey(hi) {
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
		})
	})

	queryToRange := func(v goja.Value) (*idbKeyRange, bool) {
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			return nil, true // match all
		}
		if o, ok := v.(*goja.Object); ok {
			if r, exists := keyRanges[o]; exists {
				return r, true
			}
		}
		k := jsToIDBValue(vm, v)
		if !idbValidKey(k) {
			return nil, false
		}
		return &idbKeyRange{lower: k, upper: k, hasLower: true, hasUpper: true}, true
	}

	// Lightweight EventTarget helper for IDB objects.
	type idbListener struct {
		typ string
		val goja.Value
		fn  goja.Callable
	}
	attachEvents := func(o *goja.Object) func(typ string, extra map[string]goja.Value) {
		var ls []*idbListener
		_ = o.Set("addEventListener", func(call goja.FunctionCall) goja.Value {
			typ := call.Argument(0).String()
			fn, ok := goja.AssertFunction(call.Argument(1))
			if !ok {
				return goja.Undefined()
			}
			for _, l := range ls {
				if l.typ == typ && l.val.StrictEquals(call.Argument(1)) {
					return goja.Undefined()
				}
			}
			ls = append(ls, &idbListener{typ: typ, val: call.Argument(1), fn: fn})
			return goja.Undefined()
		})
		_ = o.Set("removeEventListener", func(call goja.FunctionCall) goja.Value {
			typ := call.Argument(0).String()
			for i, l := range ls {
				if l.typ == typ && l.val.StrictEquals(call.Argument(1)) {
					ls = append(ls[:i:i], ls[i+1:]...)
					break
				}
			}
			return goja.Undefined()
		})
		return func(typ string, extra map[string]goja.Value) {
			ev := vm.NewObject()
			_ = ev.Set("type", typ)
			_ = ev.Set("target", o)
			_ = ev.Set("currentTarget", o)
			for k, v := range extra {
				_ = ev.Set(k, v)
			}
			if on := o.Get("on" + typ); on != nil && !goja.IsUndefined(on) && !goja.IsNull(on) {
				if fn, ok := goja.AssertFunction(on); ok {
					s.call("IDB on"+typ, fn, o, ev)
				}
			}
			snap := append([]*idbListener(nil), ls...)
			for _, l := range snap {
				if l.typ == typ {
					s.call("IDB "+typ, l.fn, o, ev)
				}
			}
		}
	}

	makeStringList := func(names func() []string) *goja.Object {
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
		_ = o.Set("item", func(idx int) goja.Value {
			cur := names()
			if idx < 0 || idx >= len(cur) {
				return goja.Null()
			}
			return vm.ToValue(cur[idx])
		})
		return o
	}

	type idbReqState struct {
		obj      *goja.Object
		fire     func(typ string, extra map[string]goja.Value)
		result   goja.Value
		errVal   goja.Value
		done     bool
		setState func(res, errVal goja.Value, done bool)
	}

	newRequest := func(proto *goja.Object, source, tx goja.Value) *idbReqState {
		o := vm.NewObject()
		_ = o.SetPrototype(proto)
		fire := attachEvents(o)
		st := &idbReqState{obj: o, fire: fire, result: goja.Undefined(), errVal: goja.Null()}
		st.setState = func(res, errVal goja.Value, done bool) {
			st.result = res
			st.errVal = errVal
			st.done = done
		}
		_ = o.DefineAccessorProperty("result",
			vm.ToValue(func() goja.Value { return st.result }), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = o.DefineAccessorProperty("error",
			vm.ToValue(func() goja.Value { return st.errVal }), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = o.DefineAccessorProperty("readyState",
			vm.ToValue(func() string {
				if st.done {
					return "done"
				}
				return "pending"
			}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = o.Set("source", source)
		_ = o.Set("transaction", tx)
		_ = o.Set("onsuccess", goja.Null())
		_ = o.Set("onerror", goja.Null())
		if proto == openReqProto {
			_ = o.Set("onupgradeneeded", goja.Null())
			_ = o.Set("onblocked", goja.Null())
		}
		return st
	}

	type idbTxState struct {
		db         *idbDatabaseData
		dbObj      *goja.Object
		mode       string
		scope      map[string]bool
		scopeList  []string
		snapshots  map[string]idbStoreSnapshot
		obj        *goja.Object
		fire       func(typ string, extra map[string]goja.Value)
		pending    int
		aborted    bool
		finished   bool
		errVal     goja.Value
		storeCache map[string]*goja.Object
	}

	var wrapStore func(tx *idbTxState, st *idbStoreData) *goja.Object

	finishTxIfIdle := func(tx *idbTxState) {
		if tx.finished || tx.aborted || tx.pending > 0 {
			return
		}
		tx.finished = true
		tx.fire("complete", nil)
	}

	scheduleTxRequest := func(tx *idbTxState, source goja.Value, work func() (goja.Value, goja.Value)) *goja.Object {
		if tx.aborted || tx.finished {
			panic(s.namedError("TransactionInactiveError", "The transaction has finished"))
		}
		req := newRequest(reqProto, source, tx.obj)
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
				req.setState(goja.Undefined(), errObj, true)
				req.fire("error", nil)
				return
			}
			res, errVal := work()
			if errVal != nil {
				req.setState(goja.Undefined(), errVal, true)
				req.fire("error", nil)
				tx.fire("error", nil)
				return
			}
			req.setState(res, goja.Null(), true)
			req.fire("success", nil)
		})
		return req.obj
	}

	type cursorEntry struct {
		key        any
		primaryKey any
		val        any
	}

	openCursorHelper := func(tx *idbTxState, st *idbStoreData, source goja.Value, buildEntries func() []cursorEntry, queryVal, dirVal goja.Value, keysOnly bool) *goja.Object {
		rng, ok := queryToRange(queryVal)
		if !ok {
			panic(s.namedError("DataError", "openCursor: invalid key or range"))
		}
		dir := "next"
		if dirVal != nil && !goja.IsUndefined(dirVal) && !goja.IsNull(dirVal) {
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

		req := newRequest(reqProto, source, tx.obj)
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
					req.setState(goja.Undefined(), s.namedError("AbortError", "The transaction was aborted"), true)
					req.fire("error", nil)
					return
				}
				if pos >= len(filtered) {
					req.setState(goja.Null(), goja.Null(), true)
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
				_ = co.Set("continue", func(call goja.FunctionCall) goja.Value {
					if moved {
						panic(s.namedError("InvalidStateError", "Cursor has already been continued"))
					}
					moved = true
					if len(call.Arguments) > 0 && !goja.IsUndefined(call.Argument(0)) && !goja.IsNull(call.Argument(0)) {
						target := jsToIDBValue(vm, call.Argument(0))
						if !idbValidKey(target) {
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
					return goja.Undefined()
				})
				_ = co.Set("advance", func(call goja.FunctionCall) goja.Value {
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
					return goja.Undefined()
				})
				_ = co.Set("update", func(call goja.FunctionCall) goja.Value {
					if tx.mode == "readonly" {
						panic(s.namedError("ReadOnlyError", "Cannot update in a readonly transaction"))
					}
					newVal := jsToIDBValue(vm, call.Argument(0))
					pk := cur.primaryKey
					return scheduleTxRequest(tx, co, func() (goja.Value, goja.Value) {
						var k any
						var errName string
						var err error
						if st.hasKeyPath {
							k, errName, err = st.putRecord(newVal, nil, false)
						} else {
							k, errName, err = st.putRecord(newVal, pk, false)
						}
						if err != nil {
							return nil, s.namedError(errName, err.Error())
						}
						return idbValueToJS(vm, k), nil
					})
				})
				_ = co.Set("delete", func(goja.FunctionCall) goja.Value {
					if tx.mode == "readonly" {
						panic(s.namedError("ReadOnlyError", "Cannot delete in a readonly transaction"))
					}
					pk := cur.primaryKey
					return scheduleTxRequest(tx, co, func() (goja.Value, goja.Value) {
						if idx, ok := st.findIndex(pk); ok {
							st.records = append(st.records[:idx], st.records[idx+1:]...)
						}
						return goja.Undefined(), nil
					})
				})

				req.setState(co, goja.Null(), true)
				req.fire("success", nil)
			})
		}
		advanceCursor()
		return req.obj
	}

	wrapIndex := func(tx *idbTxState, st *idbStoreData, idx *idbIndexData, storeObj *goja.Object) *goja.Object {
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

		_ = io.Set("get", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.get: invalid key"))
			}
			return scheduleTxRequest(tx, io, func() (goja.Value, goja.Value) {
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						return idbValueToJS(vm, e.val), nil
					}
				}
				return goja.Undefined(), nil
			})
		})
		_ = io.Set("getKey", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.getKey: invalid key"))
			}
			return scheduleTxRequest(tx, io, func() (goja.Value, goja.Value) {
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						return idbValueToJS(vm, e.primaryKey), nil
					}
				}
				return goja.Undefined(), nil
			})
		})
		_ = io.Set("getAll", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.getAll: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, io, func() (goja.Value, goja.Value) {
				var out []any
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						out = append(out, idbValueToJS(vm, e.val))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...), nil
			})
		})
		_ = io.Set("getAllKeys", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.getAllKeys: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, io, func() (goja.Value, goja.Value) {
				var out []any
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						out = append(out, idbValueToJS(vm, e.primaryKey))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...), nil
			})
		})
		_ = io.Set("count", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBIndex.count: invalid key"))
			}
			return scheduleTxRequest(tx, io, func() (goja.Value, goja.Value) {
				n := 0
				for _, e := range buildIdxEntries() {
					if rng == nil || rng.includes(e.key) {
						n++
					}
				}
				return vm.ToValue(n), nil
			})
		})
		_ = io.Set("openCursor", func(call goja.FunctionCall) goja.Value {
			return openCursorHelper(tx, st, io, buildIdxEntries, call.Argument(0), call.Argument(1), false)
		})
		_ = io.Set("openKeyCursor", func(call goja.FunctionCall) goja.Value {
			return openCursorHelper(tx, st, io, buildIdxEntries, call.Argument(0), call.Argument(1), true)
		})
		return io
	}

	wrapStore = func(tx *idbTxState, st *idbStoreData) *goja.Object {
		if cached, ok := tx.storeCache[st.name]; ok {
			return cached
		}
		so := vm.NewObject()
		_ = so.SetPrototype(storeProto)
		_ = so.Set("name", st.name)
		if !st.hasKeyPath {
			_ = so.Set("keyPath", goja.Null())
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
			vm.ToValue(func() goja.Value {
				return makeStringList(func() []string { return st.indexOrder })
			}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

		writeOp := func(call goja.FunctionCall, noOverwrite bool) goja.Value {
			if tx.mode == "readonly" {
				panic(s.namedError("ReadOnlyError", "The transaction is read-only"))
			}
			val := jsToIDBValue(vm, call.Argument(0))
			var expKey any
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) {
				expKey = jsToIDBValue(vm, call.Argument(1))
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				k, errName, err := st.putRecord(val, expKey, noOverwrite)
				if err != nil {
					return nil, s.namedError(errName, err.Error())
				}
				return idbValueToJS(vm, k), nil
			})
		}
		_ = so.Set("put", func(call goja.FunctionCall) goja.Value { return writeOp(call, false) })
		_ = so.Set("add", func(call goja.FunctionCall) goja.Value { return writeOp(call, true) })

		_ = so.Set("get", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.get: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						return idbValueToJS(vm, cloneIDBValue(rec.val)), nil
					}
				}
				return goja.Undefined(), nil
			})
		})
		_ = so.Set("getKey", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.getKey: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						return idbValueToJS(vm, cloneIDBValue(rec.key)), nil
					}
				}
				return goja.Undefined(), nil
			})
		})
		_ = so.Set("getAll", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.getAll: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				var out []any
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						out = append(out, idbValueToJS(vm, cloneIDBValue(rec.val)))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...), nil
			})
		})
		_ = so.Set("getAllKeys", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.getAllKeys: invalid key"))
			}
			limit := -1
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
				limit = int(call.Argument(1).ToInteger())
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				var out []any
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						out = append(out, idbValueToJS(vm, cloneIDBValue(rec.key)))
						if limit >= 0 && len(out) >= limit {
							break
						}
					}
				}
				return vm.NewArray(out...), nil
			})
		})
		_ = so.Set("delete", func(call goja.FunctionCall) goja.Value {
			if tx.mode == "readonly" {
				panic(s.namedError("ReadOnlyError", "The transaction is read-only"))
			}
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.delete: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				kept := st.records[:0]
				for _, rec := range st.records {
					if rng != nil && rng.includes(rec.key) {
						continue
					}
					kept = append(kept, rec)
				}
				st.records = kept
				return goja.Undefined(), nil
			})
		})
		_ = so.Set("clear", func(goja.FunctionCall) goja.Value {
			if tx.mode == "readonly" {
				panic(s.namedError("ReadOnlyError", "The transaction is read-only"))
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				st.records = nil
				return goja.Undefined(), nil
			})
		})
		_ = so.Set("count", func(call goja.FunctionCall) goja.Value {
			rng, ok := queryToRange(call.Argument(0))
			if !ok {
				panic(s.namedError("DataError", "IDBObjectStore.count: invalid key"))
			}
			return scheduleTxRequest(tx, so, func() (goja.Value, goja.Value) {
				n := 0
				for _, rec := range st.records {
					if rng == nil || rng.includes(rec.key) {
						n++
					}
				}
				return vm.ToValue(n), nil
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
		_ = so.Set("openCursor", func(call goja.FunctionCall) goja.Value {
			return openCursorHelper(tx, st, so, buildStoreEntries, call.Argument(0), call.Argument(1), false)
		})
		_ = so.Set("openKeyCursor", func(call goja.FunctionCall) goja.Value {
			return openCursorHelper(tx, st, so, buildStoreEntries, call.Argument(0), call.Argument(1), true)
		})

		_ = so.Set("createIndex", func(call goja.FunctionCall) goja.Value {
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
			if len(call.Arguments) > 2 && !goja.IsUndefined(call.Argument(2)) && !goja.IsNull(call.Argument(2)) {
				if opts, ok := call.Argument(2).(*goja.Object); ok {
					if u := opts.Get("unique"); u != nil && !goja.IsUndefined(u) {
						idx.unique = u.ToBoolean()
					}
					if m := opts.Get("multiEntry"); m != nil && !goja.IsUndefined(m) {
						idx.multiEntry = m.ToBoolean()
					}
				}
			}
			st.indexes[name] = idx
			st.indexOrder = append(st.indexOrder, name)
			sort.Strings(st.indexOrder)
			return wrapIndex(tx, st, idx, so)
		})
		_ = so.Set("deleteIndex", func(call goja.FunctionCall) goja.Value {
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
			return goja.Undefined()
		})
		_ = so.Set("index", func(call goja.FunctionCall) goja.Value {
			name := call.Argument(0).String()
			idx, exists := st.indexes[name]
			if !exists {
				panic(s.namedError("NotFoundError", "Index not found: "+name))
			}
			return wrapIndex(tx, st, idx, so)
		})

		tx.storeCache[st.name] = so
		return so
	}

	newTransaction := func(db *idbDatabaseData, dbObj *goja.Object, names []string, mode string, autoComplete bool) *idbTxState {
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
		fire := attachEvents(to)
		tx := &idbTxState{
			db:         db,
			dbObj:      dbObj,
			mode:       mode,
			scope:      scope,
			scopeList:  append([]string(nil), names...),
			snapshots:  snaps,
			obj:        to,
			fire:       fire,
			errVal:     goja.Null(),
			storeCache: map[string]*goja.Object{},
		}
		_ = to.Set("db", dbObj)
		_ = to.Set("mode", mode)
		_ = to.DefineAccessorProperty("error",
			vm.ToValue(func() goja.Value { return tx.errVal }), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = to.DefineAccessorProperty("objectStoreNames",
			vm.ToValue(func() goja.Value {
				return makeStringList(func() []string {
					if mode == "versionchange" {
						return db.storeOrder
					}
					return tx.scopeList
				})
			}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = to.Set("oncomplete", goja.Null())
		_ = to.Set("onerror", goja.Null())
		_ = to.Set("onabort", goja.Null())

		_ = to.Set("objectStore", func(call goja.FunctionCall) goja.Value {
			name := call.Argument(0).String()
			if mode != "versionchange" && !tx.scope[name] {
				panic(s.namedError("NotFoundError", "Object store not in transaction scope: "+name))
			}
			st, exists := db.stores[name]
			if !exists {
				panic(s.namedError("NotFoundError", "Object store not found: "+name))
			}
			return wrapStore(tx, st)
		})
		_ = to.Set("abort", func(goja.FunctionCall) goja.Value {
			if tx.aborted || tx.finished {
				return goja.Undefined()
			}
			tx.aborted = true
			tx.finished = true
			for name, snap := range tx.snapshots {
				if st, ok := db.stores[name]; ok {
					st.restore(snap)
				}
			}
			s.scheduleInternalTask("IDBTransaction.abort", func() {
				tx.fire("abort", nil)
			})
			return goja.Undefined()
		})
		_ = to.Set("commit", func(goja.FunctionCall) goja.Value {
			return goja.Undefined()
		})

		if autoComplete {
			s.scheduleInternalTask("IDBTransaction.autoComplete", func() {
				finishTxIfIdle(tx)
			})
		}
		return tx
	}

	wrapDatabase := func(db *idbDatabaseData, activeUpgradeTx **idbTxState) *goja.Object {
		do := vm.NewObject()
		_ = do.SetPrototype(dbProto)
		attachEvents(do)
		_ = do.Set("name", db.name)
		_ = do.DefineAccessorProperty("version",
			vm.ToValue(func() int64 { return db.version }), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = do.DefineAccessorProperty("objectStoreNames",
			vm.ToValue(func() goja.Value {
				return makeStringList(func() []string { return db.storeOrder })
			}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = do.Set("onabort", goja.Null())
		_ = do.Set("onclose", goja.Null())
		_ = do.Set("onerror", goja.Null())
		_ = do.Set("onversionchange", goja.Null())

		closed := false
		_ = do.Set("close", func(goja.FunctionCall) goja.Value {
			closed = true
			return goja.Undefined()
		})
		_ = do.Set("createObjectStore", func(call goja.FunctionCall) goja.Value {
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
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
				if opts, ok := call.Argument(1).(*goja.Object); ok {
					if kpVal := opts.Get("keyPath"); kpVal != nil && !goja.IsUndefined(kpVal) && !goja.IsNull(kpVal) {
						kp, isComp, has := parseKeyPathArg(kpVal)
						st.keyPath = kp
						st.isCompound = isComp
						st.hasKeyPath = has
					}
					if aiVal := opts.Get("autoIncrement"); aiVal != nil && !goja.IsUndefined(aiVal) {
						st.autoIncrement = aiVal.ToBoolean()
					}
				}
			}
			db.stores[name] = st
			db.storeOrder = append(db.storeOrder, name)
			sort.Strings(db.storeOrder)
			return wrapStore(*activeUpgradeTx, st)
		})
		_ = do.Set("deleteObjectStore", func(call goja.FunctionCall) goja.Value {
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
			return goja.Undefined()
		})
		_ = do.Set("transaction", func(call goja.FunctionCall) goja.Value {
			if closed {
				panic(s.namedError("InvalidStateError", "The database connection is closing"))
			}
			var names []string
			arg := call.Argument(0)
			if str, ok := arg.Export().(string); ok {
				names = []string{str}
			} else if o, ok := arg.(*goja.Object); ok {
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
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
				mode = call.Argument(1).String()
			}
			if mode != "readonly" && mode != "readwrite" {
				panic(vm.NewTypeError("transaction: invalid mode " + mode))
			}
			tx := newTransaction(db, do, names, mode, true)
			return tx.obj
		})
		return do
	}

	// Session database map
	dbs := map[string]*idbDatabaseData{}

	factory := vm.NewObject()
	_ = factory.SetPrototype(factoryProto)

	_ = factory.Set("open", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("indexedDB.open: database name is required"))
		}
		name := call.Argument(0).String()
		var reqVersion int64
		hasVersion := false
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) {
			vf := call.Argument(1).ToFloat()
			if math.IsNaN(vf) || vf < 1 {
				panic(vm.NewTypeError("indexedDB.open: version must be a positive integer"))
			}
			reqVersion = int64(vf)
			hasVersion = true
		}

		req := newRequest(openReqProto, goja.Null(), goja.Null())
		s.scheduleInternalTask("indexedDB.open", func() {
			db, exists := dbs[name]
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
				req.setState(goja.Undefined(), errObj, true)
				req.fire("error", nil)
				return
			}
			if !exists {
				db = &idbDatabaseData{
					name:   name,
					stores: map[string]*idbStoreData{},
				}
				dbs[name] = db
			}

			var upgradeTx *idbTxState
			dbObj := wrapDatabase(db, &upgradeTx)

			if targetVersion > oldVersion {
				db.version = targetVersion
				upgradeTx = newTransaction(db, dbObj, db.storeOrder, "versionchange", false)
				_ = req.obj.Set("transaction", upgradeTx.obj)
				req.setState(dbObj, goja.Null(), true)
				req.fire("upgradeneeded", map[string]goja.Value{
					"oldVersion": vm.ToValue(oldVersion),
					"newVersion": vm.ToValue(targetVersion),
				})
				upgradeTx = nil
				_ = req.obj.Set("transaction", goja.Null())
			}

			req.setState(dbObj, goja.Null(), true)
			req.fire("success", nil)
		})
		return req.obj
	})

	_ = factory.Set("deleteDatabase", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("indexedDB.deleteDatabase: database name is required"))
		}
		name := call.Argument(0).String()
		req := newRequest(openReqProto, goja.Null(), goja.Null())
		s.scheduleInternalTask("indexedDB.deleteDatabase", func() {
			oldVersion := int64(0)
			if db, exists := dbs[name]; exists {
				oldVersion = db.version
				delete(dbs, name)
			}
			req.setState(goja.Undefined(), goja.Null(), true)
			req.fire("success", map[string]goja.Value{
				"oldVersion": vm.ToValue(oldVersion),
				"newVersion": goja.Null(),
			})
		})
		return req.obj
	})

	_ = factory.Set("databases", func(goja.FunctionCall) goja.Value {
		p, resolve, _ := vm.NewPromise()
		names := make([]string, 0, len(dbs))
		for k := range dbs {
			names = append(names, k)
		}
		sort.Strings(names)
		out := make([]any, len(names))
		for i, k := range names {
			info := vm.NewObject()
			_ = info.Set("name", dbs[k].name)
			_ = info.Set("version", dbs[k].version)
			out[i] = info
		}
		_ = resolve(vm.NewArray(out...))
		return vm.ToValue(p)
	})

	_ = factory.Set("cmp", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("indexedDB.cmp: 2 arguments required"))
		}
		a := jsToIDBValue(vm, call.Argument(0))
		b := jsToIDBValue(vm, call.Argument(1))
		if !idbValidKey(a) || !idbValidKey(b) {
			panic(s.namedError("DataError", "indexedDB.cmp: invalid key"))
		}
		return vm.ToValue(idbCompareKeys(a, b))
	})

	_ = vm.Set("indexedDB", factory)
}
