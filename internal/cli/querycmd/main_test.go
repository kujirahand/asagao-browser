package querycmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPage = `<!DOCTYPE html>
<html>
<body>
<div id="main" class="wrap lead" data-role="content">
  <p class="item">First item</p>
  <p class="item special">Second <b>item</b></p>
</div>
<div id="side"><span class="item">Side</span></div>
</body>
</html>
`

func writePage(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(p, []byte(testPage), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runQuery(t *testing.T, args ...string) (report, int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	var rep report
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("output is not JSON: %v\n%s", err, out.String())
		}
	}
	return rep, code, errb.String()
}

func TestQueryByID(t *testing.T) {
	page := writePage(t)
	rep, code, _ := runQuery(t, "#main", page)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}
	if rep.Count != 1 || len(rep.Matches) != 1 {
		t.Fatalf("count = %d, matches = %d", rep.Count, len(rep.Matches))
	}
	m := rep.Matches[0]
	if m.Tag != "div" || m.ID != "main" || m.Class != "wrap lead" {
		t.Errorf("match = %+v", m)
	}
	if m.Attributes["data-role"] != "content" {
		t.Errorf("attributes = %v", m.Attributes)
	}
	if !strings.Contains(m.Text, "First item") || !strings.Contains(m.Text, "Second item") {
		t.Errorf("text = %q", m.Text)
	}
	if !strings.Contains(m.HTML, `id="main"`) || !strings.Contains(m.HTML, "Second") {
		t.Errorf("html = %q", m.HTML)
	}
	if m.Line != 4 {
		t.Errorf("line = %d, want 4", m.Line)
	}
	if m.Path != "/html/body/div[1]" {
		t.Errorf("path = %q", m.Path)
	}
	if m.Box == nil {
		t.Errorf("box is nil for a laid-out element")
	}
}

func TestQueryByClassAndCombinator(t *testing.T) {
	page := writePage(t)
	rep, code, _ := runQuery(t, ".item", "-i", page)
	if code != exitOK || rep.Count != 3 {
		t.Fatalf("exit = %d, count = %d, want 0/3", code, rep.Count)
	}
	if rep.Matches[0].Tag != "p" || rep.Matches[2].Tag != "span" {
		t.Errorf("document order broken: %+v", rep.Matches)
	}
	rep, code, _ = runQuery(t, "#main > .special", page)
	if code != exitOK || rep.Count != 1 || rep.Matches[0].Text != "Second item" {
		t.Fatalf("child combinator: exit = %d, rep = %+v", code, rep)
	}
	rep, code, _ = runQuery(t, "div, span", page)
	if code != exitOK || rep.Count != 3 {
		t.Fatalf("selector list: exit = %d, count = %d, want 0/3", code, rep.Count)
	}
}

func TestQueryBoxNesting(t *testing.T) {
	page := writePage(t)
	outer, _, _ := runQuery(t, "#main", page)
	inner, _, _ := runQuery(t, ".special", page)
	if outer.Count != 1 || inner.Count != 1 {
		t.Fatalf("counts = %d / %d", outer.Count, inner.Count)
	}
	ob, ib := outer.Matches[0].Box, inner.Matches[0].Box
	if ob == nil || ib == nil {
		t.Fatalf("boxes = %v / %v", ob, ib)
	}
	if ib.X < ob.X || ib.Y < ob.Y || ib.X+ib.Width > ob.X+ob.Width+0.01 || ib.Y+ib.Height > ob.Y+ob.Height+0.01 {
		t.Errorf("inner box %+v not inside outer box %+v", ib, ob)
	}
}

func TestQueryNoMatch(t *testing.T) {
	page := writePage(t)
	rep, code, _ := runQuery(t, "#missing", page)
	if code != exitNoMatch {
		t.Fatalf("exit = %d, want %d", code, exitNoMatch)
	}
	if rep.Count != 0 || len(rep.Matches) != 0 {
		t.Errorf("rep = %+v", rep)
	}
}

func TestQueryOutputFile(t *testing.T) {
	page := writePage(t)
	out := filepath.Join(t.TempDir(), "a.json")
	var errb bytes.Buffer
	code := Run([]string{"#side", "-i", page, "-o", out}, &bytes.Buffer{}, &errb)
	if code != exitOK {
		t.Fatalf("exit = %d (%s)", code, errb.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var rep report
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Count != 1 || rep.Matches[0].ID != "side" {
		t.Errorf("rep = %+v", rep)
	}
}

func TestQueryUsageErrors(t *testing.T) {
	page := writePage(t)
	for _, args := range [][]string{
		{},                          // nothing
		{"#main"},                   // no input
		{"#main", page, "extra"},    // too many positional arguments
		{"#main", "-i", page, page}, // -i and a positional input
		{"div >", page},             // invalid selector
		{"a:no-such-state", page},   // unsupported selector
		{"#main", "no-such.html"},   // missing input file
	} {
		var out, errb bytes.Buffer
		if code := Run(args, &out, &errb); code != exitUsage {
			t.Errorf("Run(%v) exit = %d, want %d (%s)", args, code, exitUsage, errb.String())
		}
	}
}

func TestParseArgsJSFlags(t *testing.T) {
	var errb bytes.Buffer
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"#a", "x.html"}, true},
		{[]string{"#a", "-nojs", "x.html"}, false},
		{[]string{"#a", "-js=false", "x.html"}, false},
		{[]string{"-i", "x.html", "#a"}, true},
	} {
		c, err := parseArgs(tc.args, &errb)
		if err != nil {
			t.Fatalf("parseArgs(%v): %v", tc.args, err)
		}
		if c.runJS != tc.want {
			t.Errorf("parseArgs(%v).runJS = %v, want %v", tc.args, c.runJS, tc.want)
		}
		if c.selector != "#a" || c.input != "x.html" {
			t.Errorf("parseArgs(%v) = %+v", tc.args, c)
		}
	}
}
