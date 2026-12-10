package netload

import (
	"bytes"
	"mime"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/unicode"
)

// decodeCSS decodes a stylesheet body to UTF-8 following the CSS Syntax
// rules: BOM, then the Content-Type charset, then an @charset rule at
// the very start, then the referencing document's charset (docCharset,
// Issue #722), then UTF-8. The HTML sniffing used for documents does
// not know @charset and falls back to windows-1252, which garbled
// non-ASCII content strings (e.g. "・" became "ãƒ»" on Yahoo! JAPAN).
// A body that is not valid UTF-8 and names no charset keeps the old
// sniffed decoding.
func decodeCSS(raw []byte, ct string, docCharset string) []byte {
	// A BOM takes precedence over HTTP and @charset, including UTF-16.
	if bytes.HasPrefix(raw, []byte("\xEF\xBB\xBF")) {
		return raw[3:]
	}
	if bytes.HasPrefix(raw, []byte("\xFF\xFE")) {
		out, _ := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(raw)
		return out
	}
	if bytes.HasPrefix(raw, []byte("\xFE\xFF")) {
		out, _ := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Bytes(raw)
		return out
	}
	label := ""
	if _, params, err := mime.ParseMediaType(ct); err == nil {
		label = params["charset"]
	}
	enc, name := charset.Lookup(label)
	if enc == nil {
		enc, name = charset.Lookup(atCharset(raw))
		// Only an ASCII @charset declaration mapping to UTF-16 is
		// interpreted as UTF-8; an HTTP charset can specify UTF-16.
		if strings.HasPrefix(name, "utf-16") {
			return raw
		}
	}
	if enc == nil && docCharset != "" {
		// The referencing document's encoding is the last hint before
		// guessing (Issue #722). Two of its values say nothing a validity
		// check does not: "utf-8", and "windows-1252", which is the
		// name DetermineEncoding guesses for a document with no declared
		// encoding at all. Applying that guess here would garble a
		// UTF-8 stylesheet, so both fall through to the check below.
		if e, n := charset.Lookup(docCharset); e != nil && n != "utf-8" && n != "windows-1252" {
			enc, name = e, n
		}
	}
	if enc == nil {
		if utf8.Valid(raw) {
			return raw
		}
		enc, _, _ = charset.DetermineEncoding(raw, ct)
	}
	if name == "utf-8" {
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
