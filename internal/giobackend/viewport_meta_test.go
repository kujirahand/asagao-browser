package giobackend

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestMetaViewportWidth(t *testing.T) {
	cases := []struct {
		name string
		head string
		want float64
	}{
		{"fixed width", `<meta name="viewport" content="width=1010">`, 1010},
		{"device-width", `<meta name="viewport" content="width=device-width, initial-scale=1">`, 0},
		{"no width", `<meta name="viewport" content="initial-scale=1">`, 0},
		{"no meta", ``, 0},
		{"upper-case name", `<meta name="VIEWPORT" content="width=800">`, 800},
		{"unit suffix", `<meta name="viewport" content="width=800px">`, 0},
		{"invalid then valid", `<meta name="viewport" content="width=device-width, width=800">`, 800},
		{"last width wins", `<meta name="viewport" content="width=800, width=900">`, 900},
		{"infinite width", `<meta name="viewport" content="width=Inf">`, 0},
		{"second meta wins", `<meta name="viewport" content="width=800"><meta name="viewport" content="width=1024">`, 1024},
	}
	for _, c := range cases {
		doc, err := dom.Parse(strings.NewReader(`<html><head>` + c.head + `</head><body>x</body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		if got := metaViewportWidth(doc); got != c.want {
			t.Errorf("%s: metaViewportWidth = %v, want %v", c.name, got, c.want)
		}
	}
}
