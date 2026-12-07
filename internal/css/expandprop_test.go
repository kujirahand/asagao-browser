package css

import (
	"reflect"
	"testing"
)

func TestExpandProp(t *testing.T) {
	cases := []struct {
		prop string
		want []string
	}{
		{"margin", []string{"margin-top", "margin-right", "margin-bottom", "margin-left"}},
		{"padding", []string{"padding-top", "padding-right", "padding-bottom", "padding-left"}},
		{"border-width", []string{"border-top-width", "border-right-width", "border-bottom-width", "border-left-width"}},
		{"border-color", []string{"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"}},
		{"border-top", []string{"border-top-width", "border-top-style", "border-top-color"}},
		{"border", []string{
			"border-top-width", "border-top-style", "border-top-color",
			"border-right-width", "border-right-style", "border-right-color",
			"border-bottom-width", "border-bottom-style", "border-bottom-color",
			"border-left-width", "border-left-style", "border-left-color",
		}},
		{"gap", []string{"row-gap", "column-gap"}},
		{"inset", []string{"top", "right", "bottom", "left"}},
		{"flex", []string{"flex-grow", "flex-shrink", "flex-basis"}},
		{"break-before", []string{"page-break-before"}},
		{"min-inline-size", []string{"min-width"}},
		{"color", []string{"color"}},
		{"no-such-property", []string{"no-such-property"}},
	}
	for _, tc := range cases {
		// Twice: the second call is served from the cache.
		for i := 0; i < 2; i++ {
			if got := expandProp(tc.prop); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("expandProp(%q) call %d = %v, want %v", tc.prop, i+1, got, tc.want)
			}
		}
	}
}
