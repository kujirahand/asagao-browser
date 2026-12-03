package rendercmd

import (
	"bytes"
	"testing"
)

func TestParseArgsInputFlag(t *testing.T) {
	var errb bytes.Buffer
	c, err := parseArgs([]string{"-i", "page.html", "-o", "out.png"}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if c.input != "page.html" || c.output != "out.png" {
		t.Errorf("config = %+v", c)
	}
	// -i after other flags and with a URL.
	c, err = parseArgs([]string{"-format", "text", "-i", "https://example.com/a.html"}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if c.input != "https://example.com/a.html" || c.format != "text" {
		t.Errorf("config = %+v", c)
	}
	for _, bad := range [][]string{
		{"-i", "a.html", "b.html"},
		{"-i"},
	} {
		if _, err := parseArgs(bad, &errb); err == nil {
			t.Errorf("parseArgs(%v) succeeded", bad)
		}
	}
}

func TestParseArgsJSFlags(t *testing.T) {
	var errb bytes.Buffer
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"a.html"}, true},
		{[]string{"-js", "a.html"}, true},
		{[]string{"-js=false", "a.html"}, false},
		{[]string{"-nojs", "a.html"}, false},
		{[]string{"a.html", "-nojs"}, false},
		{[]string{"-js", "-nojs", "a.html"}, false},
	} {
		c, err := parseArgs(tc.args, &errb)
		if err != nil {
			t.Fatalf("parseArgs(%v): %v", tc.args, err)
		}
		if c.runJS != tc.want {
			t.Errorf("parseArgs(%v).runJS = %v, want %v", tc.args, c.runJS, tc.want)
		}
	}
}
