package text

import (
	"reflect"
	"testing"
)

func TestZeroWidthBreak(t *testing.T) {
	rs := []rune("abcd\u200befgh")
	adv := []float64{1, 1, 1, 1, 0, 1, 1, 1, 1}
	if got := BreakSpans(rs, adv, 6); !reflect.DeepEqual(got, [][2]int{{0, 5}, {5, 9}}) {
		t.Errorf("BreakSpans = %v", got)
	}
	if end, next, fit := BreakNext(rs, adv, 6); end != 5 || next != 5 || !fit {
		t.Errorf("BreakNext = %d, %d, %v", end, next, fit)
	}
}
