package dom

import (
	"strings"
	"testing"
)

func TestParseRejectsBinary(t *testing.T) {
	inputs := map[string]string{
		"png": "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
		"elf": "\x7fELF\x02\x01\x01\x00" + strings.Repeat("<div>", 1000),
		"pdf": "%PDF-1.7\n",
	}
	for name, in := range inputs {
		_, err := Parse(strings.NewReader(in))
		if err == nil {
			t.Errorf("%s: want error", name)
			continue
		}
		if !strings.Contains(err.Error(), "not an HTML") {
			t.Errorf("%s: error %q lacks \"not an HTML\"", name, err)
		}
		if strings.Contains(err.Error(), "open stack") {
			t.Errorf("%s: error %q leaks parser internals", name, err)
		}
	}
}

func TestParseDeepNestingErrorHasContext(t *testing.T) {
	_, err := Parse(strings.NewReader(strings.Repeat("<div>", 600)))
	if err == nil {
		t.Fatal("want error for deeply nested input")
	}
	if !strings.Contains(err.Error(), "cannot parse") {
		t.Errorf("error %q lacks context", err)
	}
}

// A UTF-16 BOM must not exempt binary content from the check:
// the decoded content is what gets sniffed (Codex SOL review,
// Issue #503).
func TestParseRejectsBOMPrefixedBinary(t *testing.T) {
	// UTF-16LE BOM + UTF-16LE-encoded PNG magic and NUL padding:
	// decodes to binary bytes, so it must be rejected.
	in := "\xff\xfe" + "\x89\x00P\x00N\x00G\x00\x0d\x00\x0a\x00\x1a\x00\x0a\x00" + strings.Repeat("\x00\x00", 32)
	_, err := Parse(strings.NewReader(in))
	if err == nil || !strings.Contains(err.Error(), "not an HTML") {
		t.Errorf("want not-an-HTML error, got %v", err)
	}
}

func TestParseAcceptsTextualInput(t *testing.T) {
	inputs := map[string]string{
		"html":      "<html><body><p>hi</p></body></html>",
		"utf8 bom":  "\xef\xbb\xbf<html><body>hi</body></html>",
		"utf16 bom": "\xff\xfe<\x00p\x00>\x00",
		"plain":     "just some text",
		"empty":     "",
		// Legacy encodings and long preambles must not be
		// misdetected as binary (verified against
		// http.DetectContentType; Codex SOL review, Issue #503).
		"xhtml":         "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<html xmlns=\"http://www.w3.org/1999/xhtml\"><body>hi</body></html>",
		"sjis preamble": "<!-- " + strings.Repeat("\x82\xa0\x82\xa2\x82\xa4\x82\xa6\x82\xa8", 200) + " --><html><body>hi</body></html>",
		"long comment":  "<!-- " + strings.Repeat("a", 600) + " --><html><body>hi</body></html>",
	}
	for name, in := range inputs {
		if _, err := Parse(strings.NewReader(in)); err != nil {
			t.Errorf("%s: unexpected error %v", name, err)
		}
	}
}
