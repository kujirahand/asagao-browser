package tests

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	html2pdf "github.com/kujirahand/asagao-browser"
)

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }
func TestConversionWarnings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.png"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	src := []byte(`<style>@media print { p { ignored: yes } } p { transform: rotate(1deg); display: flex } .none { transform: scale(2) }</style><link rel="stylesheet" href="https://example.test/a.css"><table><tr><td align="right"><img src="https://example.test/a.png"><img src="bad.png">&#x10ffff;</td></tr></table>`)
	var got []html2pdf.Warning
	opts := &html2pdf.Options{BaseDir: dir, OnWarning: func(w html2pdf.Warning) { got = append(got, w) }}
	var with, without bytes.Buffer
	if err := html2pdf.Convert(src, &with, opts); err != nil {
		t.Fatal(err)
	}
	if err := html2pdf.Convert(src, &without, &html2pdf.Options{BaseDir: dir}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(with.Bytes(), without.Bytes()) {
		t.Fatal("warnings changed PDF")
	}
	// display:flex, @media and position are supported now, so they no longer warn.
	// transform is a supported property too; its non-translate values warn
	// per value instead (Issue #832).
	want := map[string]int{"css-value:transform: rotate(1deg)": 1, "css-value:transform: scale(2)": 1, "html-attribute:td[align]": 1, "remote-resource:https://example.test/a.css": 1, "remote-resource:https://example.test/a.png": 1, "image-decode:bad.png": 1, "missing-glyph:U+10FFFF": 1}
	for _, w := range got {
		delete(want, w.Kind+":"+w.Key)
	}
	if len(want) > 0 {
		t.Fatalf("missing %v; got %+v", want, got)
	}
	got = nil
	if err := html2pdf.Convert(src, failWriter{}, opts); err == nil || len(got) == 0 {
		t.Fatalf("error or warnings missing: %v %+v", err, got)
	}
	got = nil
	if _, err := html2pdf.ConvertPNG(src, opts, 0.2); err != nil || len(got) == 0 {
		t.Fatalf("PNG: %v %+v", err, got)
	}
	got = nil
	opts.MarkdownCSS = "p { transform: rotate(1deg) }"
	if err := html2pdf.ConvertMarkdown([]byte("hello"), &bytes.Buffer{}, opts); err != nil || len(got) != 1 || got[0].Key != "transform: rotate(1deg)" {
		t.Fatalf("Markdown: %v %+v", err, got)
	}
	got = nil
	if err := html2pdf.Convert([]byte("<p>hello</p>"), &bytes.Buffer{}, opts); err != nil || len(got) != 0 {
		t.Fatalf("clean: %v %+v", err, got)
	}
	if s := (html2pdf.Warning{Message: "example", Count: 3}).String(); !strings.Contains(s, "(3 times)") {
		t.Fatal(s)
	}
}
