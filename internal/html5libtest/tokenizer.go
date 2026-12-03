//go:build html5lib

package html5libtest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// tokCase is one test of a tokenizer/*.test file.
type tokCase struct {
	File          string
	Index         int
	Description   string
	Input         string
	Output        []any
	InitialStates []string
	LastStartTag  string
	DoubleEscaped bool
}

func (c tokCase) key() string { return c.File + "#" + itoa(c.Index) }

func loadTokCases() ([]tokCase, error) {
	paths, err := filepath.Glob(filepath.Join(dataRoot, "tokenizer", "*.test"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no .test files found under %s; place the html5lib-tests corpus in testdata/html5lib/tokenizer (check that .gitignore's *.test is not excluding it)", filepath.Join(dataRoot, "tokenizer"))
	}
	sort.Strings(paths)
	var all []tokCase
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var f struct {
			Tests []struct {
				Description   string   `json:"description"`
				Input         string   `json:"input"`
				Output        []any    `json:"output"`
				InitialStates []string `json:"initialStates"`
				LastStartTag  string   `json:"lastStartTag"`
				DoubleEscaped bool     `json:"doubleEscaped"`
			} `json:"tests"`
		}
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, err
		}
		for i, t := range f.Tests {
			all = append(all, tokCase{
				File: filepath.Base(p), Index: i, Description: t.Description,
				Input: t.Input, Output: t.Output, InitialStates: t.InitialStates,
				LastStartTag: t.LastStartTag, DoubleEscaped: t.DoubleEscaped,
			})
		}
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no test cases found in %d .test files under %s; check the corpus in testdata/html5lib/tokenizer", len(paths), filepath.Join(dataRoot, "tokenizer"))
	}
	return all, nil
}

// unescapeDouble interprets s once more as the body of a JSON string, as the
// doubleEscaped convention requires (applied to the input and to every string
// of the expected output): \uXXXX, \\, \", \/, \n, \r, \t, \b and \f are
// resolved; a backslash followed by anything else is kept as is. Lone
// surrogates become U+FFFD, since Go strings cannot hold them.
func unescapeDouble(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	hex4 := func(i int) (rune, bool) {
		if i+6 > len(s) || s[i] != '\\' || s[i+1] != 'u' {
			return 0, false
		}
		v, err := strconv.ParseUint(s[i+2:i+6], 16, 32)
		return rune(v), err == nil
	}
	simple := map[byte]byte{
		'\\': '\\', '"': '"', '/': '/',
		'n': '\n', 'r': '\r', 't': '\t', 'b': '\b', 'f': '\f',
	}
	var sb strings.Builder
	for i := 0; i < len(s); {
		r, ok := hex4(i)
		if !ok {
			if s[i] == '\\' && i+1 < len(s) {
				if c, ok := simple[s[i+1]]; ok {
					sb.WriteByte(c)
					i += 2
					continue
				}
			}
			_, n := utf8.DecodeRuneInString(s[i:])
			sb.WriteString(s[i : i+n])
			i += n
			continue
		}
		i += 6
		if r >= 0xD800 && r < 0xDC00 {
			if lo, ok := hex4(i); ok && lo >= 0xDC00 && lo < 0xE000 {
				r = 0x10000 + (r-0xD800)<<10 + (lo - 0xDC00)
				i += 6
			}
		}
		if r >= 0xD800 && r < 0xE000 {
			r = utf8.RuneError
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

func unescapeValue(v any) any {
	switch x := v.(type) {
	case string:
		return unescapeDouble(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = unescapeValue(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[unescapeDouble(k)] = unescapeValue(e)
		}
		return out
	}
	return v
}

// addChar appends a Character token, merging with a preceding one.
func addChar(toks []any, s string) []any {
	if s == "" {
		return toks
	}
	if n := len(toks); n > 0 {
		if prev, ok := toks[n-1].([]any); ok && prev[0] == "Character" {
			prev[1] = prev[1].(string) + s
			return toks
		}
	}
	return append(toks, []any{"Character", s})
}

// mergeChars merges adjacent Character tokens of an expected output.
func mergeChars(out []any) []any {
	toks := []any{}
	for _, t := range out {
		if a, ok := t.([]any); ok && len(a) == 2 && a[0] == "Character" {
			if s, ok := a[1].(string); ok {
				toks = addChar(toks, s)
				continue
			}
		}
		toks = append(toks, t)
	}
	return toks
}

// stateTags maps an html5lib initial state to the start tags that put the
// x/net tokenizer into the equivalent state. x/net has no API to set the
// state directly, so the adapter prepends "<tag>" to the input and drops that
// first token. States without such a tag (CDATA section etc.) are unsupported
// and their cases are recorded as "unsupported-state" known failures.
var stateTags = map[string][]string{
	"PLAINTEXT state":   {"plaintext"},
	"RCDATA state":      {"textarea", "title"},
	"RAWTEXT state":     {"style", "xmp", "iframe", "noembed", "noframes", "noscript"},
	"Script data state": {"script"},
}

// runTokenizer tokenizes input from the given initial state. ok is false
// when the state cannot be reproduced with x/net's Tokenizer.
func runTokenizer(input, state, lastStartTag string) (toks []any, ok bool) {
	prefix := ""
	if state != "Data state" {
		tags, known := stateTags[state]
		if !known {
			return nil, false
		}
		if state == "PLAINTEXT state" {
			prefix = "plaintext"
		} else {
			for _, t := range tags {
				if t == lastStartTag {
					prefix = t
				}
			}
		}
		if prefix == "" {
			return nil, false
		}
		input = "<" + prefix + ">" + input
	}
	z := html.NewTokenizer(strings.NewReader(input))
	first := prefix != ""
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if first {
			first = false
			continue
		}
		tok := z.Token()
		switch tt {
		case html.TextToken:
			toks = addChar(toks, tok.Data)
		case html.StartTagToken, html.SelfClosingTagToken:
			attrs := map[string]any{}
			for _, a := range tok.Attr {
				if _, dup := attrs[a.Key]; !dup {
					attrs[a.Key] = a.Val
				}
			}
			e := []any{"StartTag", tok.Data, attrs}
			if tt == html.SelfClosingTagToken {
				e = append(e, true)
			}
			toks = append(toks, e)
		case html.EndTagToken:
			toks = append(toks, []any{"EndTag", tok.Data})
		case html.CommentToken:
			toks = append(toks, []any{"Comment", tok.Data})
		case html.DoctypeToken:
			// Only the name is recovered; public/system identifiers and the
			// correctness flag are not exposed by Token(), so cases that
			// depend on them land in the baseline.
			name := strings.ToLower(strings.TrimSpace(tok.Data))
			if i := strings.IndexAny(name, " \t\r\n\f"); i >= 0 {
				name = name[:i]
			}
			var n any = name
			if name == "" {
				n = nil
			}
			toks = append(toks, []any{"DOCTYPE", n, nil, nil, name != ""})
		}
	}
	return toks, true
}

// checkTok runs c over all its supported initial states. unsupported is true
// when no state is supported (ok is then false, so the case is a known
// failure rather than a skip); ok is true when every supported state matched
// the expected output. The "errors" field is not compared: x/net's Tokenizer
// does not report raw parse errors.
func checkTok(c tokCase) (unsupported, ok bool) {
	states := c.InitialStates
	if len(states) == 0 {
		states = []string{"Data state"}
	}
	input := c.Input
	expected := c.Output
	if c.DoubleEscaped {
		input = unescapeDouble(input)
		expected = unescapeValue(expected).([]any)
	}
	want, _ := json.Marshal(mergeChars(expected))
	ran := false
	ok = true
	for _, st := range states {
		toks, supported := runTokenizer(input, st, c.LastStartTag)
		if !supported {
			continue
		}
		ran = true
		if toks == nil {
			toks = []any{}
		}
		got, _ := json.Marshal(toks)
		if string(got) != string(want) {
			ok = false
		}
	}
	if !ran {
		return true, false
	}
	return false, ok
}
