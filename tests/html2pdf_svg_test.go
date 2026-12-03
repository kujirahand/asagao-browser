package tests

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strings"
	"testing"

	html2pdf "github.com/kujirahand/asagao-browser"
)

func checkSVG(t *testing.T, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("SVG is not well-formed XML: %v\n%s", err, data)
		}
	}
}

func TestConvertSVG(t *testing.T) {
	skipWithoutFonts(t)
	pages, err := html2pdf.ConvertSVG([]byte("<p>hello</p>"), nil)
	if err != nil {
		t.Fatalf("ConvertSVG: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	checkSVG(t, pages[0])
	if !bytes.HasPrefix(pages[0], []byte("<svg ")) {
		t.Errorf("output does not start with <svg: %q", pages[0][:min(16, len(pages[0]))])
	}
	if !strings.Contains(string(pages[0]), ">hello</text>") {
		t.Errorf("text is not in a <text> element:\n%s", pages[0])
	}
}

func TestConvertSVGPageBreak(t *testing.T) {
	skipWithoutFonts(t)
	pages, err := html2pdf.ConvertSVG([]byte("<p>one</p><page-break><p>two</p>"), nil)
	if err != nil {
		t.Fatalf("ConvertSVG: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if !strings.Contains(string(pages[0]), ">one</text>") || !strings.Contains(string(pages[1]), ">two</text>") {
		t.Errorf("page contents are wrong:\n%s\n%s", pages[0], pages[1])
	}
}

func TestConvertSVGInvalidScale(t *testing.T) {
	if _, err := html2pdf.ConvertSVG([]byte("<p>x</p>"), &html2pdf.Options{Scale: math.NaN()}); err == nil {
		t.Error("NaN scale accepted")
	}
}
