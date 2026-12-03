package querycmd

// Tests for the -format flag (Issue #231): the JSON report must not
// escape HTML or print empty fields, and csv / tsv / html must render
// the same matches as a flat table with proper quoting and escaping.

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runRaw runs Run on a page given as a string with extra arguments and
// returns stdout, stderr and the exit code without parsing the output.
func runRaw(t *testing.T, page, selector string, extra ...string) (string, string, int) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(p, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append([]string{selector, "-nojs"}, extra...)
	args = append(args, p)
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return out.String(), errb.String(), code
}

const formatPage = `<!DOCTYPE html>
<html><body>
<a href="http://example.com/">link, "quoted"</a>
<p id="intro" class="lead">hello</p>
<div style="display:none"><span id="hidden">secret</span></div>
</body></html>
`

func TestFormatJSONReadable(t *testing.T) {
	out, _, code := runRaw(t, formatPage, "a")
	if code != exitOK {
		t.Fatalf("exit = %d", code)
	}
	// The html field must read as tags, not as \u003c escapes (the
	// quotes inside the JSON string stay \"-escaped, as JSON requires).
	if !strings.Contains(out, `<a href=\"http://example.com/\">`) {
		t.Errorf("html field is not readable as a tag:\n%s", out)
	}
	if strings.Contains(out, `\u003c`) {
		t.Errorf("output still escapes HTML:\n%s", out)
	}
	// This match has no id or class: both must be omitted, not "".
	if strings.Contains(out, `"id": ""`) || strings.Contains(out, `"class": ""`) {
		t.Errorf("empty id/class were printed:\n%s", out)
	}
}

func TestFormatJSONKeepsPresentFieldsAndOmitsMissingBox(t *testing.T) {
	out, _, code := runRaw(t, formatPage, "#intro")
	if code != exitOK || !strings.Contains(out, `"id": "intro"`) || !strings.Contains(out, `"class": "lead"`) {
		t.Errorf("exit = %d, out =\n%s", code, out)
	}
	// The display:none span has no layout box: the field must be
	// omitted entirely instead of "box": null.
	out, _, code = runRaw(t, formatPage, "#hidden")
	if code != exitOK {
		t.Fatalf("hidden: exit = %d", code)
	}
	if strings.Contains(out, `"box"`) {
		t.Errorf("missing box was printed:\n%s", out)
	}
}

func parseDelimited(t *testing.T, s string, comma rune) [][]string {
	t.Helper()
	r := csv.NewReader(strings.NewReader(s))
	r.Comma = comma
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatalf("parse delimited output: %v\n%s", err, s)
	}
	return recs
}

func TestFormatCSV(t *testing.T) {
	out, _, code := runRaw(t, formatPage, "a", "-format", "csv")
	if code != exitOK {
		t.Fatalf("exit = %d", code)
	}
	recs := parseDelimited(t, out, ',')
	if len(recs) != 2 {
		t.Fatalf("records = %d, want header + 1 row\n%s", len(recs), out)
	}
	if strings.Join(recs[0], ",") != strings.Join(columns, ",") {
		t.Errorf("header = %v, want %v", recs[0], columns)
	}
	row := recs[1]
	// index, tag, attributes, and the text with its comma and quotes
	// must survive the round trip through the CSV reader.
	if row[0] != "0" || row[1] != "a" || row[4] != "href=http://example.com/" {
		t.Errorf("row head = %v", row[:5])
	}
	if row[5] != `link, "quoted"` {
		t.Errorf("text cell = %q, want the comma and quotes preserved", row[5])
	}
	if row[6] != `<a href="http://example.com/">link, "quoted"</a>` {
		t.Errorf("html cell = %q", row[6])
	}
	if row[9] == "" || row[13] == "" {
		t.Errorf("box cells are empty: %v", row[9:])
	}
	// A match without a box leaves the box cells empty.
	out, _, _ = runRaw(t, formatPage, "#hidden", "-format", "csv")
	recs = parseDelimited(t, out, ',')
	if len(recs) != 2 || recs[1][9] != "" || recs[1][13] != "" {
		t.Errorf("hidden row = %v, want empty box cells", recs)
	}
}

func TestFormatTSV(t *testing.T) {
	out, _, code := runRaw(t, formatPage, "p", "-format", "tsv")
	if code != exitOK {
		t.Fatalf("exit = %d", code)
	}
	recs := parseDelimited(t, out, '\t')
	if len(recs) != 2 {
		t.Fatalf("records = %d, want header + 1 row\n%s", len(recs), out)
	}
	if recs[1][2] != "intro" || recs[1][3] != "lead" || recs[1][5] != "hello" {
		t.Errorf("row = %v", recs[1])
	}
	if !strings.Contains(out, "\t") {
		t.Errorf("output has no tab delimiter:\n%q", out)
	}
}

func TestFormatHTML(t *testing.T) {
	out, _, code := runRaw(t, formatPage, "a", "-format", "html")
	if code != exitOK {
		t.Fatalf("exit = %d", code)
	}
	if !strings.HasPrefix(out, "<!DOCTYPE html>") || !strings.Contains(out, "<table>") {
		t.Errorf("not a standalone HTML table document:\n%s", out)
	}
	// The match's outer HTML must be escaped text in its cell, never
	// live markup: the raw anchor tag of the page must not appear.
	if strings.Contains(out, `<a href="http://example.com/">`) {
		t.Errorf("match HTML was embedded unescaped:\n%s", out)
	}
	if !strings.Contains(out, `&lt;a href=&#34;http://example.com/&#34;&gt;`) && !strings.Contains(out, "&lt;a href=") {
		t.Errorf("escaped match HTML not found:\n%s", out)
	}
	if !strings.Contains(out, "Count: 1") {
		t.Errorf("count not shown:\n%s", out)
	}
}

func TestFormatInvalid(t *testing.T) {
	_, errb, code := runRaw(t, formatPage, "a", "-format", "yaml")
	if code != exitUsage {
		t.Errorf("exit = %d, want %d (usage)", code, exitUsage)
	}
	if !strings.Contains(errb, "json, csv, tsv, html") {
		t.Errorf("error does not list the formats: %s", errb)
	}
}

func TestFormatNoMatch(t *testing.T) {
	out, _, code := runRaw(t, formatPage, ".missing", "-format", "csv")
	if code != exitNoMatch {
		t.Errorf("csv: exit = %d, want %d", code, exitNoMatch)
	}
	recs := parseDelimited(t, out, ',')
	if len(recs) != 1 {
		t.Errorf("csv no-match output = %d records, want header only", len(recs))
	}
	out, _, code = runRaw(t, formatPage, ".missing", "-format", "html")
	if code != exitNoMatch || !strings.Contains(out, "<table>") || !strings.Contains(out, "Count: 0") {
		t.Errorf("html: exit = %d, out =\n%s", code, out)
	}
	out, _, code = runRaw(t, formatPage, ".missing", "-format", "tsv")
	if code != exitNoMatch || parseDelimited(t, out, '\t')[0][0] != "index" {
		t.Errorf("tsv: exit = %d, out =\n%s", code, out)
	}
}

// The -format flag must also work after the positional arguments,
// like -o does.
func TestFormatFlagAfterPositionalArgs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(p, []byte(formatPage), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := Run([]string{"a", p, "-nojs", "-format", "csv"}, &out, &errb)
	if code != exitOK || !strings.HasPrefix(out.String(), "index,tag,") {
		t.Errorf("exit = %d, out =\n%s\n%s", code, out.String(), errb.String())
	}
}
