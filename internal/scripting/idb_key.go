package scripting

import (
	"bytes"
	"math"
	"strings"
	"time"
)

// idbKeyType orders IndexedDB key types per the IndexedDB 3.0 spec:
// number < Date < string < binary < array.
func idbKeyTypeRank(v any) int {
	switch v.(type) {
	case float64, int64, int:
		return 1
	case time.Time:
		return 2
	case string:
		return 3
	case []byte:
		return 4
	case []any:
		return 5
	default:
		return 0
	}
}

func idbToFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x)
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	default:
		return 0, false
	}
}

// idbValidKey reports whether v is a valid IndexedDB key.
func idbValidKey(v any) bool {
	switch x := v.(type) {
	case float64:
		return !math.IsNaN(x)
	case int64, int, string, []byte:
		return true
	case time.Time:
		return !x.IsZero()
	case []any:
		for _, elem := range x {
			if !idbValidKey(elem) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// idbCompareKeys compares two valid IndexedDB keys, returning -1, 0, or +1.
func idbCompareKeys(a, b any) int {
	ra, rb := idbKeyTypeRank(a), idbKeyTypeRank(b)
	if ra != rb {
		if ra < rb {
			return -1
		}
		return 1
	}
	switch ra {
	case 1: // number
		fa, _ := idbToFloat(a)
		fb, _ := idbToFloat(b)
		if fa < fb {
			return -1
		}
		if fa > fb {
			return 1
		}
		return 0
	case 2: // Date
		ta := a.(time.Time)
		tb := b.(time.Time)
		if ta.Before(tb) {
			return -1
		}
		if ta.After(tb) {
			return 1
		}
		return 0
	case 3: // string
		return strings.Compare(a.(string), b.(string))
	case 4: // binary
		return bytes.Compare(a.([]byte), b.([]byte))
	case 5: // array
		aa := a.([]any)
		ab := b.([]any)
		n := len(aa)
		if len(ab) < n {
			n = len(ab)
		}
		for i := 0; i < n; i++ {
			if c := idbCompareKeys(aa[i], ab[i]); c != 0 {
				return c
			}
		}
		if len(aa) < len(ab) {
			return -1
		}
		if len(aa) > len(ab) {
			return 1
		}
		return 0
	}
	return 0
}

// idbKeyRange represents an IndexedDB IDBKeyRange.
type idbKeyRange struct {
	lower     any
	upper     any
	hasLower  bool
	hasUpper  bool
	lowerOpen bool
	upperOpen bool
}

func (r *idbKeyRange) includes(key any) bool {
	if !idbValidKey(key) {
		return false
	}
	if r.hasLower {
		c := idbCompareKeys(key, r.lower)
		if c < 0 || (c == 0 && r.lowerOpen) {
			return false
		}
	}
	if r.hasUpper {
		c := idbCompareKeys(key, r.upper)
		if c > 0 || (c == 0 && r.upperOpen) {
			return false
		}
	}
	return true
}
