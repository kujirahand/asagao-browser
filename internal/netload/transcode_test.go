package netload

import (
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding/japanese"
)

// Issue #381: a Shift_JIS script on a Shift_JIS page must be
// transcoded to UTF-8 at download time; its own charset wins over
// the document's, and valid UTF-8 passes through untouched.
func TestTranscodeScriptBody381(t *testing.T) {
	sjis, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte("var s = '生産情報';"))
	if err != nil {
		t.Fatal(err)
	}
	if got := transcodeScriptBody(sjis, "application/javascript", "shift-jis"); string(got) != "var s = '生産情報';" {
		t.Errorf("doc charset: got %q", got)
	}
	euc, err := japanese.EUCJP.NewEncoder().Bytes([]byte("var s = '生産情報';"))
	if err != nil {
		t.Fatal(err)
	}
	if got := transcodeScriptBody(euc, "application/javascript; charset=euc-jp", "shift-jis"); string(got) != "var s = '生産情報';" {
		t.Errorf("own charset wins: got %q", got)
	}
	utf8Body := []byte("var s = '生産情報';")
	if got := transcodeScriptBody(utf8Body, "application/javascript", "shift-jis"); string(got) != string(utf8Body) {
		t.Errorf("valid UTF-8 changed: got %q", got)
	}
	if got := transcodeScriptBody(sjis, "application/javascript", ""); string(got) != string(sjis) {
		t.Errorf("no charset known: body should pass through, got %q", got)
	}
	// A UTF-16LE BOM outranks the document charset.
	src := "var s = '生産情報';"
	u16 := utf16.Encode([]rune(src))
	u16bytes := make([]byte, 2, 2+2*len(u16))
	u16bytes[0], u16bytes[1] = 0xFF, 0xFE
	for _, u := range u16 {
		u16bytes = append(u16bytes, byte(u), byte(u>>8))
	}
	if got := transcodeScriptBody(u16bytes, "application/javascript", "shift-jis"); string(got) != src {
		t.Errorf("UTF-16LE BOM: got %q, want %q", got, src)
	}
}
