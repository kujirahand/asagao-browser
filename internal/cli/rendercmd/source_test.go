package rendercmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/layout"
)

func TestDumpSource(t *testing.T) {
	pages := []*layout.Page{{Width: 10, Height: 10, Items: []layout.Item{
		layout.TextItem{Text: "a", Source: layout.ItemSource{Line: 3, Tag: "p", ID: "x", Path: "/html/body/p[1]"}},
		layout.RectItem{Source: layout.ItemSource{Tag: "div", Path: "/html/body/div[1]"}},
		layout.LineItem{},
	}}}
	data, err := dumpJSON(pages, false) // source is written without -debug
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Pages []struct {
			Items []struct {
				Source *struct {
					Line *int   `json:"line"`
					Tag  string `json:"tag"`
					ID   string `json:"id"`
					Path string `json:"path"`
				} `json:"source"`
			} `json:"items"`
		} `json:"pages"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, data)
	}
	items := got.Pages[0].Items
	if s := items[0].Source; s == nil || s.Line == nil || *s.Line != 3 || s.Tag != "p" || s.ID != "x" || s.Path != "/html/body/p[1]" {
		t.Errorf("text source = %+v\n%s", s, data)
	}
	if s := items[1].Source; s == nil || s.Line != nil || s.ID != "" || s.Path != "/html/body/div[1]" {
		t.Errorf("rect source = %+v (line and id should be omitted)\n%s", s, data)
	}
	if items[2].Source != nil {
		t.Errorf("line item has a source: %+v", items[2].Source)
	}

	if plain := dumpText(pages, false); strings.Contains(plain, "@L") {
		t.Errorf("text dump shows the source without -debug:\n%s", plain)
	}
	dbg := dumpText(pages, true)
	if !strings.Contains(dbg, `"a" @L3 /html/body/p[1]`) || !strings.Contains(dbg, "@L- /html/body/div[1]") {
		t.Errorf("debug text dump lacks the source:\n%s", dbg)
	}
}

func TestRunJSONSource(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", "<html>\n<body>\n<p id=\"hello\">Hello render</p>\n</body>\n</html>\n")
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "json", "-o", "-", "-settle", "20ms", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	got := out.String()
	for _, want := range []string{`"source"`, `"path": "/html/body/p[1]"`, `"line": 3`, `"id": "hello"`} {
		if !strings.Contains(got, want) {
			t.Errorf("JSON lacks %s:\n%s", want, got)
		}
	}
}
