package netload

import (
	"bytes"
	"mime"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
)

// isCSSContentType reports whether ct names a stylesheet.
func isCSSContentType(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	return err == nil && mt == "text/css"
}

// decodeCSS decodes a stylesheet body to UTF-8 following the CSS Syntax
// rules: BOM, then the Content-Type charset, then an @charset rule at
// the very start, then UTF-8. The HTML sniffing used for documents does
// not know @charset and falls back to windows-1252, which garbled
// non-ASCII content strings (e.g. "・" became "ãƒ»" on Yahoo! JAPAN).
// A body that is not valid UTF-8 and names no charset keeps the old
// sniffed decoding.
func decodeCSS(raw []byte, ct string) []byte {
	if bytes.HasPrefix(raw, []byte("\xEF\xBB\xBF")) {
		return raw[3:]
	}
	label := ""
	if _, params, err := mime.ParseMediaType(ct); err == nil {
		label = params["charset"]
	}
	if label == "" {
		label = atCharset(raw)
	}
	if label == "" {
		if utf8.Valid(raw) {
			return raw
		}
		enc, _, _ := charset.DetermineEncoding(raw, ct)
		if out, err := enc.NewDecoder().Bytes(raw); err == nil {
			return out
		}
		return raw
	}
	enc, name := charset.Lookup(label)
	// Per CSS Syntax, @charset "utf-16*" means UTF-8 (the rule was
	// readable as ASCII, so the file cannot really be UTF-16).
	if enc == nil || strings.HasPrefix(name, "utf-16") || name == "utf-8" {
		return raw
	}
	out, err := enc.NewDecoder().Bytes(raw)
	if err != nil {
		return raw
	}
	return out
}

// atCharset returns the label of a leading `@charset "...";` rule, or "".
func atCharset(raw []byte) string {
	const prefix = `@charset "`
	if !bytes.HasPrefix(raw, []byte(prefix)) {
		return ""
	}
	rest := raw[len(prefix):]
	end := bytes.IndexByte(rest, '"')
	if end <= 0 || end > 64 || len(rest) <= end+1 || rest[end+1] != ';' {
		return ""
	}
	return string(rest[:end])
}
