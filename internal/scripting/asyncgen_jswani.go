//go:build asagao_js

package scripting

// Async generator fallback (Issue #396).
//
// Jswani cannot compile async generator functions ("Async generators
// are not supported yet"): its parser builds the AST, but the
// compiler rejects Async && Generator function literals and there is
// no async generator runtime type. A single async generator anywhere
// in a bundle therefore kills the whole script at compile time —
// Mercari's chunks (the idb, axios and jose libraries) are a real
// example.
//
// rewriteAsyncGenerators rewrites async generator definitions
//
//	async function* name(params) { body }
//	async function* (params) { body }        (expression form)
//
// into a plain function that returns an empty async iterator:
//
//	function name(params) { return <empty async iterator>; }
//
// It is only applied after a compile/link failure with that exact
// error (see runPageScript and the module loader), so ordinary
// scripts are never touched. The generator body is dropped: code
// that actually consumes the iterator sees an immediately-finished
// iteration instead of the real values. This is a degradation, not
// an implementation — it exists so the rest of the script runs.
//
// Only the forms observed in the wild are handled: function
// declarations and function expressions spelled "async function*"
// (an "export" prefix is left in place and keeps working).
// Object/class shorthand methods ("async *name() {}") are NOT
// handled and still fail to compile.
//
// The scanner is a small hand-written lexer: it skips line/block
// comments, string literals, template literals (including ${}
// interpolation nesting) and — heuristically — regular expression
// literals, so look-alike text inside those is never rewritten and
// braces inside them do not disturb body matching.

import "strings"

// asyncGenEmptyIter is the stub body expression: a fresh object whose
// next()/return() resolve to {done:true} and whose
// Symbol.asyncIterator returns itself, so both `for await...of` and
// manual .next() consumption terminate immediately. Written in
// ES5-ish syntax (plus Symbol) so Jswani parses it anywhere.
const asyncGenEmptyIter = `(function(){var it={next:function(){return Promise.resolve({value:void 0,done:!0})},` +
	`"return":function(){return Promise.resolve({value:void 0,done:!0})},` +
	`"throw":function(e){return Promise.reject(e)}};` +
	`it[Symbol.asyncIterator]=function(){return it};return it})()`

// asyncGenRewrite reports what rewriteAsyncGenerators did.
type asyncGenRewrite struct {
	Source string
	Count  int // number of definitions rewritten
}

// isIdentStart / isIdentChar cover ASCII identifiers plus any
// non-ASCII byte (part of a multi-byte UTF-8 identifier or char);
// keyword matching itself is pure ASCII so this is sufficient.
func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isIdentChar(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }

type asyncGenScanner struct {
	src string
	i   int
	// lastKind classifies the previous significant token for the
	// regex-vs-division heuristic: 'v' = value (identifier, number,
	// string, template, regex, ')', ']', '}'), 'o' = operator or
	// keyword that may precede a regex, 0 = start.
	lastKind byte
	lastWord string
}

func (s *asyncGenScanner) eof() bool { return s.i >= len(s.src) }

// skipSpaceAndComments advances past whitespace and comments.
func (s *asyncGenScanner) skipSpaceAndComments() {
	for !s.eof() {
		c := s.src[s.i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			s.i++
			continue
		}
		if c == '/' && s.i+1 < len(s.src) {
			if s.src[s.i+1] == '/' {
				s.skipLineComment()
				continue
			}
			if s.src[s.i+1] == '*' {
				s.skipBlockComment()
				continue
			}
		}
		return
	}
}

func (s *asyncGenScanner) skipLineComment() {
	for !s.eof() && s.src[s.i] != '\n' {
		s.i++
	}
}

func (s *asyncGenScanner) skipBlockComment() {
	s.i += 2
	for !s.eof() {
		if s.src[s.i] == '*' && s.i+1 < len(s.src) && s.src[s.i+1] == '/' {
			s.i += 2
			return
		}
		s.i++
	}
}

// skipString assumes s.src[s.i] is the opening quote.
func (s *asyncGenScanner) skipString() {
	q := s.src[s.i]
	s.i++
	for !s.eof() {
		c := s.src[s.i]
		if c == '\\' {
			s.i += 2
			continue
		}
		s.i++
		if c == q {
			return
		}
	}
}

// skipTemplate assumes s.src[s.i] == '`'. Handles ${} nesting,
// including nested templates inside interpolations.
func (s *asyncGenScanner) skipTemplate() {
	s.i++
	for !s.eof() {
		c := s.src[s.i]
		if c == '\\' {
			s.i += 2
			continue
		}
		if c == '`' {
			s.i++
			return
		}
		if c == '$' && s.i+1 < len(s.src) && s.src[s.i+1] == '{' {
			s.i += 2
			s.skipBalancedBraces(1)
			continue
		}
		s.i++
	}
}

// skipBalancedBraces consumes input until the brace depth that was
// already opened (depth) returns to 0, skipping strings, templates,
// comments and regexes. It reports whether the closing brace was
// found before EOF.
func (s *asyncGenScanner) skipBalancedBraces(depth int) bool {
	for !s.eof() && depth > 0 {
		c := s.src[s.i]
		switch {
		case c == '/' && s.i+1 < len(s.src) && s.src[s.i+1] == '/':
			s.skipLineComment()
		case c == '/' && s.i+1 < len(s.src) && s.src[s.i+1] == '*':
			s.skipBlockComment()
		case c == '/' && s.regexAllowed():
			s.skipRegex()
		case c == '"' || c == '\'':
			s.skipString()
			s.lastKind = 'v'
		case c == '`':
			s.skipTemplate()
			s.lastKind = 'v'
		case c == '{':
			depth++
			s.i++
			s.lastKind = 'o'
		case c == '}':
			depth--
			s.i++
			s.lastKind = 'v'
		case isIdentStart(c):
			w := s.readWord()
			s.lastKind = kindOfWord(w)
			s.lastWord = w
		case c >= '0' && c <= '9':
			s.skipNumber()
			s.lastKind = 'v'
		case c == ')' || c == ']':
			s.i++
			s.lastKind = 'v'
		default:
			s.i++
			s.lastKind = 'o'
		}
	}
	return depth == 0
}

// regexAllowed applies the standard heuristic: a '/' starts a regex
// unless the previous token is a value.
func (s *asyncGenScanner) regexAllowed() bool {
	return s.lastKind != 'v'
}

var regexKeywords = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true,
	"of": true, "new": true, "delete": true, "void": true, "case": true,
	"do": true, "else": true, "yield": true, "await": true, "throw": true,
}

func kindOfWord(w string) byte {
	if regexKeywords[w] {
		return 'o'
	}
	return 'v'
}

// readWord consumes an identifier starting at s.i.
func (s *asyncGenScanner) readWord() string {
	start := s.i
	for !s.eof() && isIdentChar(s.src[s.i]) {
		s.i++
	}
	return s.src[start:s.i]
}

func (s *asyncGenScanner) skipNumber() {
	for !s.eof() && (isIdentChar(s.src[s.i]) || s.src[s.i] == '.') {
		s.i++
	}
}

// skipRegex assumes s.src[s.i] == '/' and it starts a regex literal.
func (s *asyncGenScanner) skipRegex() {
	s.i++
	inClass := false
	for !s.eof() {
		c := s.src[s.i]
		if c == '\\' {
			s.i += 2
			continue
		}
		if c == '[' {
			inClass = true
		} else if c == ']' {
			inClass = false
		} else if c == '/' && !inClass {
			s.i++
			// flags
			for !s.eof() && isIdentChar(s.src[s.i]) {
				s.i++
			}
			s.lastKind = 'v'
			return
		} else if c == '\n' {
			return // unterminated; bail
		}
		s.i++
	}
}

// matchAsyncGeneratorAt reports whether the word just read ("async",
// ending at s.i) begins an async generator definition, and if so
// returns the full span [start, end) of the definition (from the
// 'a' of async to the closing brace of the body), the name (possibly
// "") and the parameter list text (including parentheses).
// On false, the scanner position is restored.
func (s *asyncGenScanner) matchAsyncGeneratorAt(asyncStart int) (end int, name, params string, ok bool) {
	save := s.i
	defer func() {
		if !ok {
			s.i = save
		}
	}()
	s.skipSpaceAndComments()
	if !s.hasWord("function") {
		return 0, "", "", false
	}
	s.i += len("function")
	s.skipSpaceAndComments()
	if s.eof() || s.src[s.i] != '*' {
		return 0, "", "", false
	}
	s.i++
	s.skipSpaceAndComments()
	// Optional name.
	if !s.eof() && isIdentStart(s.src[s.i]) {
		name = s.readWord()
		s.skipSpaceAndComments()
	}
	// Parameter list: balanced parens.
	if s.eof() || s.src[s.i] != '(' {
		return 0, "", "", false
	}
	pStart := s.i
	if !s.skipBalancedParens() {
		return 0, "", "", false
	}
	params = s.src[pStart:s.i]
	s.skipSpaceAndComments()
	// Body: balanced braces.
	if s.eof() || s.src[s.i] != '{' {
		return 0, "", "", false
	}
	s.i++
	s.lastKind = 'o'
	if !s.skipBalancedBraces(1) {
		return 0, "", "", false
	}
	return s.i, name, params, true
}

func (s *asyncGenScanner) hasWord(w string) bool {
	if s.i+len(w) > len(s.src) {
		return false
	}
	if s.src[s.i:s.i+len(w)] != w {
		return false
	}
	// word boundary after
	j := s.i + len(w)
	return j >= len(s.src) || !isIdentChar(s.src[j])
}

// skipBalancedParens assumes s.src[s.i] == '(' and consumes through
// the matching ')'.
func (s *asyncGenScanner) skipBalancedParens() bool {
	depth := 0
	for !s.eof() {
		c := s.src[s.i]
		switch {
		case c == '/' && s.i+1 < len(s.src) && s.src[s.i+1] == '/':
			s.skipLineComment()
		case c == '/' && s.i+1 < len(s.src) && s.src[s.i+1] == '*':
			s.skipBlockComment()
		case c == '"' || c == '\'':
			s.skipString()
		case c == '`':
			s.skipTemplate()
		case c == '(':
			depth++
			s.i++
		case c == ')':
			depth--
			s.i++
			if depth == 0 {
				return true
			}
		default:
			s.i++
		}
	}
	return false
}

// prevSignificant returns the last non-space, non-comment byte before
// position pos, or 0.
func prevSignificant(src string, pos int) byte {
	sub := &asyncGenScanner{src: src[:pos]}
	_ = sub
	i := pos - 1
	for i >= 0 {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i--
			continue
		}
		return c
	}
	return 0
}

// rewriteAsyncGenerators rewrites async generator definitions in
// src as described at the top of this file.
func rewriteAsyncGenerators(src string) asyncGenRewrite {
	var out strings.Builder
	s := &asyncGenScanner{src: src}
	copied := 0 // src[:copied] already flushed to out
	res := asyncGenRewrite{}
	for !s.eof() {
		c := s.src[s.i]
		switch {
		case c == '/' && s.i+1 < len(s.src) && s.src[s.i+1] == '/':
			s.skipLineComment()
		case c == '/' && s.i+1 < len(s.src) && s.src[s.i+1] == '*':
			s.skipBlockComment()
		case c == '/' && s.regexAllowed():
			s.skipRegex()
		case c == '"' || c == '\'':
			s.skipString()
			s.lastKind = 'v'
		case c == '`':
			s.skipTemplate()
			s.lastKind = 'v'
		case isIdentStart(c):
			start := s.i
			w := s.readWord()
			if w == "async" && prevSignificant(s.src, start) != '.' {
				if end, name, params, ok := s.matchAsyncGeneratorAt(start); ok {
					out.WriteString(s.src[copied:start])
					stub := "function"
					if name != "" {
						stub += " " + name
					}
					stub += params + "{return " + asyncGenEmptyIter + "}"
					out.WriteString(stub)
					// Pad to the original span length (keeping
					// newlines) so positions of following code
					// do not move when the stub is shorter.
					orig := s.src[start:end]
					if len(stub) < len(orig) {
						pad := []byte(orig[len(stub):])
						for j, b := range pad {
							if b != '\n' {
								pad[j] = ' '
							}
						}
						out.Write(pad)
					}
					s.i = end
					copied = end
					res.Count++
					s.lastKind = 'v'
					continue
				}
			}
			s.lastKind = kindOfWord(w)
			s.lastWord = w
		case c >= '0' && c <= '9':
			s.skipNumber()
			s.lastKind = 'v'
		case c == ')' || c == ']' || c == '}':
			s.i++
			s.lastKind = 'v'
		case c == '{':
			s.i++
			s.lastKind = 'o'
		default:
			s.i++
			if !isSpace(c) {
				s.lastKind = 'o'
			}
		}
	}
	out.WriteString(s.src[copied:])
	res.Source = out.String()
	return res
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// asyncGenUnsupported is the exact text Jswani's compiler uses to
// reject async generator functions. The fallback is keyed on it so
// no other compile error ever triggers a rewrite.
const asyncGenUnsupported = "Async generators are not supported yet"

// isAsyncGeneratorError reports whether err is Jswani's async
// generator rejection (from compiling a classic script or linking a
// module graph).
func isAsyncGeneratorError(err error) bool {
	return err != nil && strings.Contains(err.Error(), asyncGenUnsupported)
}
