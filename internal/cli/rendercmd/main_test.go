package rendercmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func skipWithoutFonts(t *testing.T) {
	t.Helper()
	if _, err := text.LoadFontSet(nil, "", "", "", ""); err != nil {
		t.Skipf("no system font available: %v", err)
	}
}

func writeHTML(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func samplePages() []*layout.Page {
	fill := css.Color{R: 1}
	stroke := css.Color{}
	return []*layout.Page{{
		Width: 200, Height: 100, Scale: 1,
		Items: []layout.Item{
			layout.TextItem{Text: "こんにちは Hello", X: 10, Y: 20, Size: 16, Bold: true},
			layout.RectItem{X: 1, Y: 2, W: 30, H: 20, Fill: &fill, Stroke: &stroke, LineWidth: 1},
			layout.LineItem{X1: 0, Y1: 5, X2: 50, Y2: 5, LineWidth: 1, Style: "dashed"},
			layout.ClipItem{X: 0, Y: 0, W: 10, H: 10},
			layout.ImageItem{Src: "a.png", X: 3, Y: 4, W: 5, H: 6},
			layout.ClipItem{End: true},
			layout.BackgroundImageItem{Src: "data:image/png;base64,AAAA", X: 0, Y: 0, W: 8, H: 8, TileW: 4, TileH: 4},
		},
	}}
}

func TestDumpText(t *testing.T) {
	got := dumpText(samplePages(), false)
	for _, want := range []string{
		`[item 0] text x=10 y=20 size=16 color=#000000 bold "こんにちは Hello"`,
		`[item 1] rect x=1 y=2 w=30 h=20 fill=#ff0000 stroke=#000000 lw=1`,
		`[item 2] line x1=0 y1=5 x2=50 y2=5 width=1 color=#000000 style=dashed`,
		`[item 3] clip x=0 y=0 w=10 h=10`,
		`[item 4] image x=3 y=4 w=5 h=6 src="a.png"`,
		`[item 5] clip-end`,
		`[item 6] background x=0 y=0 w=8 h=8 src="data:image/png;base64,..."`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("dump lacks %q\n%s", want, got)
		}
	}
	if strings.Contains(got, "# page") {
		t.Error("single page dump has a page header")
	}
	if n := strings.Count(got, "\n"); n != 7 {
		t.Errorf("dump has %d lines, want 7:\n%s", n, got)
	}
}

func TestDumpTextMultiPageAndControl(t *testing.T) {
	input := &dom.Node{Tag: "input", Attr: map[string]string{"id": "q"}}
	pages := []*layout.Page{
		{Width: 10, Height: 20, Items: []layout.Item{layout.TextItem{Text: "a", Control: input}}},
		{Width: 10, Height: 20, Items: []layout.Item{layout.TextItem{Text: "b"}}},
	}
	plain := dumpText(pages, false)
	if !strings.Contains(plain, "# page 1 10x20") || !strings.Contains(plain, "# page 2 10x20") {
		t.Errorf("page headers missing:\n%s", plain)
	}
	if strings.Contains(plain, "control=") {
		t.Errorf("control shown without -debug:\n%s", plain)
	}
	if dbg := dumpText(pages, true); !strings.Contains(dbg, "control=input#q") {
		t.Errorf("control missing with -debug:\n%s", dbg)
	}
}

func TestDumpJSON(t *testing.T) {
	data, err := dumpJSON(samplePages(), false)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Pages []struct {
			Index  int     `json:"index"`
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
			Items  []struct {
				Index int      `json:"index"`
				Type  string   `json:"type"`
				X     *float64 `json:"x"`
				Text  string   `json:"text"`
				Src   string   `json:"src"`
			} `json:"items"`
		} `json:"pages"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, data)
	}
	if len(got.Pages) != 1 || got.Pages[0].Width != 200 || len(got.Pages[0].Items) != 7 {
		t.Fatalf("unexpected structure:\n%s", data)
	}
	types := []string{"text", "rect", "line", "clip", "image", "clip", "background"}
	for i, it := range got.Pages[0].Items {
		if it.Index != i || it.Type != types[i] {
			t.Errorf("item %d = %d/%s, want %d/%s", i, it.Index, it.Type, i, types[i])
		}
	}
	first := got.Pages[0].Items[0]
	if first.Text != "こんにちは Hello" || first.X == nil || *first.X != 10 {
		t.Errorf("text item = %+v", first)
	}
	if got.Pages[0].Items[4].Src != "a.png" {
		t.Errorf("image src = %q", got.Pages[0].Items[4].Src)
	}
}

func TestDumpJSONDebugControl(t *testing.T) {
	input := &dom.Node{Tag: "input", Attr: map[string]string{"id": "q", "name": "query", "type": "text"}}
	pages := []*layout.Page{{Width: 10, Height: 10, Items: []layout.Item{layout.TextItem{Text: "a", Control: input}}}}
	plain, err := dumpJSON(pages, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), `"control"`) {
		t.Errorf("control in JSON without -debug:\n%s", plain)
	}
	dbg, err := dumpJSON(pages, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dbg), `"tag": "input"`) || !strings.Contains(string(dbg), `"name": "query"`) {
		t.Errorf("control missing in debug JSON:\n%s", dbg)
	}
}

func TestResolveFormat(t *testing.T) {
	cases := []struct {
		format, output, want string
		wantErr              bool
	}{
		{"", "", "png", false},
		{"", "a.png", "png", false},
		{"", "a.svg", "svg", false},
		{"", "a.SVG", "svg", false},
		{"", "a.txt", "text", false},
		{"", "a.html", "dom", false},
		{"", "a.json", "json", false},
		{"", "-", "png", false},
		{"svg", "a.png", "svg", false},
		{"text", "", "text", false},
		{"dom", "", "dom", false},
		{"json", "", "json", false},
		{"structured", "", "structured", false},
		{"structured", "a.json", "structured", false},
		{"pdf", "", "", true},
	}
	for _, c := range cases {
		got, err := resolveFormat(c.format, c.output)
		if c.wantErr {
			if err == nil {
				t.Errorf("resolveFormat(%q, %q) = %q, want error", c.format, c.output, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("resolveFormat(%q, %q) = %q, %v; want %q", c.format, c.output, got, err, c.want)
		}
	}
}

func TestDefaultOutput(t *testing.T) {
	cases := []struct{ input, format, want string }{
		{"page.html", "png", "page.png"},
		{"dir/page.html", "svg", "dir/page.svg"},
		{"dir/page", "text", "dir/page.txt"},
		{"page.html", "dom", "page.dom.html"},
		{"page.html", "json", "page.json"},
		{"page.html", "structured", "page.structured.json"},
		{"https://example.com/", "png", "index.png"},
		{"https://example.com/a/b.html?x=1", "svg", "b.svg"},
	}
	for _, c := range cases {
		if got := defaultOutput(c.input, c.format); got != c.want {
			t.Errorf("defaultOutput(%q, %q) = %q, want %q", c.input, c.format, got, c.want)
		}
	}
}

func TestParseArgsFlagsAfterInput(t *testing.T) {
	var errb bytes.Buffer
	c, err := parseArgs([]string{"page.html", "-o", "out.svg", "-svg-text", "outline", "-debug", "-settle", "10ms"}, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if c.input != "page.html" || c.output != "out.svg" || c.format != "svg" || c.svgText != "outline" || !c.debug || c.settle != 10*time.Millisecond {
		t.Errorf("config = %+v", c)
	}
	for _, bad := range [][]string{
		{},
		{"a.html", "b.html"},
		{"a.html", "-format", "pdf"},
		{"a.html", "-svg-text", "bogus"},
		{"a.html", "-timeout", "0s"},
	} {
		if _, err := parseArgs(bad, &errb); err == nil {
			t.Errorf("parseArgs(%v) succeeded", bad)
		}
	}
}

func TestPagePaths(t *testing.T) {
	if got := pagePaths("out.png", ".png", 1); len(got) != 1 || got[0] != "out.png" {
		t.Errorf("single = %v", got)
	}
	got := pagePaths("out.png", ".png", 2)
	if len(got) != 2 || got[0] != "out-1.png" || got[1] != "out-2.png" {
		t.Errorf("multi = %v", got)
	}
}

func TestWriteFilesStdoutRules(t *testing.T) {
	var out bytes.Buffer
	if err := writeFiles("-", ".png", true, [][]byte{[]byte("a"), []byte("b")}, &out); err == nil {
		t.Error("two pages to stdout accepted")
	}
	if err := writeFiles("-", ".svg", true, [][]byte{[]byte("<svg/>")}, &out); err != nil || out.String() != "<svg/>" {
		t.Errorf("single page to stdout: %v %q", err, out.String())
	}
	if err := writeFiles("-", ".png", true, nil, &out); err == nil {
		t.Error("empty output accepted")
	}
	dir := t.TempDir()
	if err := writeFiles(filepath.Join(dir, "p.svg"), ".svg", true, [][]byte{[]byte("1"), []byte("2")}, &out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"p-1.svg", "p-2.svg"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s not written: %v", name, err)
		}
	}
	if err := writeFiles(filepath.Join(dir, "d.txt"), ".txt", false, [][]byte{[]byte("dump")}, &out); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "d.txt")); err != nil || string(b) != "dump" {
		t.Errorf("d.txt = %q, %v", b, err)
	}
}

func TestWaitSettle(t *testing.T) {
	// A counter that never moves settles after the settle time.
	var warned bool
	start := time.Now()
	waitSettle(func() int64 { return 0 }, 5*time.Second, 120*time.Millisecond, func(string) { warned = true })
	if warned {
		t.Error("warned although the page settled")
	}
	if d := time.Since(start); d < 100*time.Millisecond || d > 3*time.Second {
		t.Errorf("settled after %v", d)
	}

	// A counter that keeps moving hits the timeout and warns.
	var n atomic.Int64
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				n.Add(1)
			case <-stop:
				return
			}
		}
	}()
	var msg string
	waitSettle(n.Load, 300*time.Millisecond, 200*time.Millisecond, func(s string) { msg = s })
	if msg == "" {
		t.Error("no warning on timeout")
	}
}

func TestRunDOMFormat(t *testing.T) {
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<html><body><h1 class="t">Title</h1><p>Plain text</p><img src="x.png" alt="x"></body></html>`)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "dom", "-o", "-", "-settle", "20ms", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	got := out.String()
	for _, want := range []string{"<!DOCTYPE html>", "<html>", `<h1 class="t">Title</h1>`, "<p>Plain text</p>", `<img alt="x" src="x.png">`} {
		if !strings.Contains(got, want) {
			t.Errorf("DOM output lacks %q\n%s", want, got)
		}
	}
	if !strings.Contains(errb.String(), "JS: enabled") && !strings.Contains(errb.String(), "JS: disabled") {
		t.Errorf("no JS status on stderr: %q", errb.String())
	}
}

func TestRunDOMFormatToFile(t *testing.T) {
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<p>file output</p>`)
	if err := run([]string{"-format", "dom", "-settle", "20ms", in}, new(bytes.Buffer), new(bytes.Buffer)); err != nil {
		t.Fatal(err)
	}
	// The default name must not be the input itself.
	b, err := os.ReadFile(filepath.Join(dir, "page.dom.html"))
	if err != nil || !strings.Contains(string(b), "<p>file output</p>") {
		t.Errorf("output = %q, %v", b, err)
	}
	if src, err := os.ReadFile(in); err != nil || string(src) != "<p>file output</p>" {
		t.Errorf("input was modified: %q, %v", src, err)
	}
}

func TestRunTextFormat(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<html><body><p>Hello render</p></body></html>`)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", "-settle", "20ms", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if !strings.Contains(out.String(), `"Hello render"`) && !strings.Contains(out.String(), `"Hello"`) {
		t.Errorf("text dump lacks the paragraph:\n%s", out.String())
	}
	if !strings.HasPrefix(out.String(), "[item 0] ") {
		t.Errorf("dump does not start with an item line:\n%s", out.String())
	}
}

func TestRunSVGAndPNGFiles(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<html><body><p>Picture</p></body></html>`)
	svgPath := filepath.Join(dir, "o.svg")
	if err := run([]string{"-o", svgPath, "-settle", "20ms", in}, new(bytes.Buffer), new(bytes.Buffer)); err != nil {
		t.Fatalf("svg: %v", err)
	}
	b, err := os.ReadFile(svgPath)
	if err != nil || !bytes.HasPrefix(b, []byte("<svg ")) || !strings.Contains(string(b), ">Picture</text>") {
		t.Errorf("svg = %q, %v", b, err)
	}
	pngPath := filepath.Join(dir, "o.png")
	if err := run([]string{"-o", pngPath, "-scale", "1", "-settle", "20ms", in}, new(bytes.Buffer), new(bytes.Buffer)); err != nil {
		t.Fatalf("png: %v", err)
	}
	b, err = os.ReadFile(pngPath)
	if err != nil || !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("png = %q, %v", b[:min(8, len(b))], err)
	}
}

func TestRunMissingInput(t *testing.T) {
	err := run([]string{"-format", "dom", "-o", "-", filepath.Join(t.TempDir(), "missing.html")}, new(bytes.Buffer), new(bytes.Buffer))
	if err == nil {
		t.Error("missing input accepted")
	}
}
