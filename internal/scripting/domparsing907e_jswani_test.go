//go:build asagao_js

package scripting

import "testing"

// Issue #907 (WPT DOMParser-parseFromString-encoding): the main
// document reports the encoding its <meta charset> declares, while
// DOMParser documents always report UTF-8.
func TestMainDocumentMetaCharset(t *testing.T) {
	_, got := runHTML(t,
		`<html><head><meta charset="windows-1252"><title>t</title></head><body></body></html>`,
		`console.log("main:", document.characterSet, document.charset, document.inputEncoding);
		 var doc = (new DOMParser()).parseFromString("", "text/html");
		 console.log("parsed:", doc.characterSet, doc.charset, doc.inputEncoding);`)
	want := "log: main: windows-1252 windows-1252 windows-1252|log: parsed: UTF-8 UTF-8 UTF-8"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
