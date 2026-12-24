package dom

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// XML parsing for DOMParser (Issue #866 stage 2). ParseXML builds
// the same node tree as Parse, but follows the XML grammar:
// namespaces are resolved against the in-scope xmlns declarations,
// character and entity references are expanded, CDATA sections
// become CDATA nodes, processing instructions and comments are
// kept wherever they appear, and a well-formedness error is
// reported instead of being repaired the way an HTML parser
// repairs it. The result is an XML document: Body is nil and
// DocChildren holds the document-level children in source order.

const (
	nsXMLURI   = "http://www.w3.org/XML/1998/namespace"
	nsXMLNSURI = "http://www.w3.org/2000/xmlns/"
)

// IsXMLChar reports whether r matches the XML Char production.
func IsXMLChar(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD ||
		(r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

// IsXMLNameStartChar reports whether r matches the XML 1.0 (5th
// edition) NameStartChar production.
func IsXMLNameStartChar(r rune) bool {
	switch {
	case r == ':' || r == '_',
		r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z',
		r >= 0xC0 && r <= 0xD6, r >= 0xD8 && r <= 0xF6,
		r >= 0xF8 && r <= 0x2FF, r >= 0x370 && r <= 0x37D,
		r >= 0x37F && r <= 0x1FFF, r >= 0x200C && r <= 0x200D,
		r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF,
		r >= 0x3001 && r <= 0xD7FF, r >= 0xF900 && r <= 0xFDCF,
		r >= 0xFDF0 && r <= 0xFFFD, r >= 0x10000 && r <= 0xEFFFF:
		return true
	}
	return false
}

// IsXMLNameChar reports whether r matches the XML NameChar
// production.
func IsXMLNameChar(r rune) bool {
	return IsXMLNameStartChar(r) || r == '-' || r == '.' ||
		(r >= '0' && r <= '9') || r == 0xB7 ||
		(r >= 0x300 && r <= 0x36F) || (r >= 0x203F && r <= 0x2040)
}

// ValidXMLName reports whether s matches the XML Name production.
func ValidXMLName(s string) bool {
	for i, r := range s {
		if i == 0 {
			if !IsXMLNameStartChar(r) {
				return false
			}
			continue
		}
		if !IsXMLNameChar(r) {
			return false
		}
	}
	return len(s) > 0
}

// DocumentElement returns the document's root element: the first
// element among DocChildren, or Body's topmost ancestor for an
// HTML document.
func (d *Document) DocumentElement() *Node {
	for _, c := range d.DocChildren {
		if isElementTag(c.Tag) {
			return c
		}
	}
	if d.Body != nil {
		r := d.Body
		for r.Parent != nil {
			r = r.Parent
		}
		return r
	}
	return nil
}

// isElementTag reports whether tag is an element tag (not a text,
// comment, doctype or processing-instruction marker).
func isElementTag(tag string) bool {
	return tag != "" && tag[0] != '#'
}

type xmlParser struct {
	s        string // input, line endings already normalized to \n
	pos      int
	entities map[string]string // internal general entities: raw replacement text
	external map[string]bool   // entities declared with an external id
}

// ParseXML parses one XML document from r. A well-formedness
// error is returned as an error; the caller (DOMParser) turns it
// into a parsererror document.
func ParseXML(r io.Reader) (*Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	// Line-ending normalization (XML 1.0 §2.11) happens before
	// anything else, for the whole input.
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimPrefix(s, "\uFEFF")
	// A lone surrogate arriving from a JavaScript string is carried
	// in WTF-8 form (ED A0..BF 80..BF); browsers replace it with
	// U+FFFD in XML input (Issue #907). Those byte sequences never
	// occur in valid UTF-8, so the replacement is unconditional.
	s = replaceWTF8Surrogates(s)
	p := &xmlParser{s: s, entities: map[string]string{}, external: map[string]bool{}}
	return p.parseDocument()
}

// replaceWTF8Surrogates rewrites each WTF-8 encoded lone surrogate
// (a three-byte sequence ED A0..BF 80..BF, standing for U+D800..DFFF)
// in s to U+FFFD. It returns s unchanged when no 0xED byte is present.
func replaceWTF8Surrogates(s string) string {
	i := strings.IndexByte(s, 0xED)
	if i < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:i])
	for ; i < len(s); i++ {
		if s[i] == 0xED && i+2 < len(s) &&
			s[i+1] >= 0xA0 && s[i+1] <= 0xBF &&
			s[i+2] >= 0x80 && s[i+2] <= 0xBF {
			b.WriteString("\uFFFD")
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (p *xmlParser) errf(format string, args ...any) error {
	return fmt.Errorf("XML parse error at offset %d: %s", p.pos, fmt.Sprintf(format, args...))
}

func (p *xmlParser) eof() bool { return p.pos >= len(p.s) }

func (p *xmlParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.s[p.pos]
}

func (p *xmlParser) hasPrefix(pre string) bool { return strings.HasPrefix(p.s[p.pos:], pre) }

func (p *xmlParser) skipSpace() {
	for !p.eof() {
		switch p.s[p.pos] {
		case ' ', '\t', '\n':
			p.pos++
		default:
			return
		}
	}
}

// skipSpace1 consumes a run of whitespace and reports whether any
// was present (the S production in positions where it is required).
func (p *xmlParser) skipSpace1() bool {
	n := p.pos
	p.skipSpace()
	return p.pos > n
}

// parseName consumes and returns an XML Name, or "" if the input
// at the current position does not start with one.
func (p *xmlParser) parseName() string {
	start := p.pos
	for !p.eof() {
		r, size := utf8.DecodeRuneInString(p.s[p.pos:])
		if p.pos == start {
			if !IsXMLNameStartChar(r) {
				break
			}
		} else if !IsXMLNameChar(r) {
			break
		}
		p.pos += size
	}
	return p.s[start:p.pos]
}

// checkChars validates that every rune of s matches the XML Char
// production.
func (p *xmlParser) checkChars(s string) error {
	for _, r := range s {
		if !IsXMLChar(r) {
			return p.errf("invalid character U+%04X", r)
		}
	}
	return nil
}

func (p *xmlParser) parseDocument() (*Document, error) {
	doc := &Document{}
	// The XML declaration is only a declaration at the very
	// start; "<?xml" followed by anything but whitespace or "?"
	// is an ordinary (reserved-target) processing instruction.
	if p.hasPrefix("<?xml") && (len(p.s) == 5 || p.s[5] == '?' || p.s[5] == ' ' || p.s[5] == '\t' || p.s[5] == '\n') {
		end := strings.Index(p.s, "?>")
		if end < 0 {
			return nil, p.errf("unterminated XML declaration")
		}
		if err := p.checkChars(p.s[:end]); err != nil {
			return nil, err
		}
		p.pos = end + 2
	}
	var root *Node
	for {
		p.skipSpace()
		if p.eof() {
			break
		}
		switch {
		case p.hasPrefix("<!--"):
			c, err := p.parseComment(nil)
			if err != nil {
				return nil, err
			}
			doc.DocChildren = append(doc.DocChildren, c)
		case p.hasPrefix("<?"):
			pi, err := p.parsePI(nil)
			if err != nil {
				return nil, err
			}
			doc.DocChildren = append(doc.DocChildren, pi)
		case p.hasPrefix("<!DOCTYPE"):
			if doc.Doctype != nil {
				return nil, p.errf("duplicate DOCTYPE")
			}
			if root != nil {
				return nil, p.errf("DOCTYPE after the root element")
			}
			dt, err := p.parseDoctype()
			if err != nil {
				return nil, err
			}
			doc.Doctype = dt
			doc.DocChildren = append(doc.DocChildren, dt)
		case p.peek() == '<':
			if root != nil {
				return nil, p.errf("multiple root elements")
			}
			el, err := p.parseElement(nil, map[string]string{})
			if err != nil {
				return nil, err
			}
			root = el
			doc.DocChildren = append(doc.DocChildren, el)
		default:
			return nil, p.errf("unexpected content outside the root element")
		}
	}
	if root == nil {
		return nil, p.errf("no root element")
	}
	doc.ContentType = "application/xml"
	return doc, nil
}

// parseComment consumes "<!--" ... "-->" and returns the comment
// node.
func (p *xmlParser) parseComment(parent *Node) (*Node, error) {
	p.pos += 4
	i := strings.Index(p.s[p.pos:], "-->")
	if i < 0 {
		return nil, p.errf("unterminated comment")
	}
	text := p.s[p.pos : p.pos+i]
	if strings.Contains(text, "--") {
		return nil, p.errf("\"--\" inside a comment")
	}
	if err := p.checkChars(text); err != nil {
		return nil, err
	}
	p.pos += i + 3
	return &Node{Tag: "#comment", Text: text, Parent: parent, Attr: map[string]string{}}, nil
}

// parsePI consumes "<?" target (S data)? "?>" and returns the
// processing instruction node.
func (p *xmlParser) parsePI(parent *Node) (*Node, error) {
	p.pos += 2
	target := p.parseName()
	if target == "" {
		return nil, p.errf("processing instruction without a target")
	}
	if strings.EqualFold(target, "xml") {
		return nil, p.errf("the target %q is reserved", target)
	}
	data := ""
	if !p.hasPrefix("?>") {
		if !p.skipSpace1() {
			return nil, p.errf("expected whitespace after the processing instruction target")
		}
		i := strings.Index(p.s[p.pos:], "?>")
		if i < 0 {
			return nil, p.errf("unterminated processing instruction")
		}
		data = p.s[p.pos : p.pos+i]
		p.pos += i
	}
	if err := p.checkChars(data); err != nil {
		return nil, err
	}
	p.pos += 2
	return &Node{Tag: piTagName, Text: data, Attr: map[string]string{"target": target}, Parent: parent}, nil
}

// parseDoctype consumes a DOCTYPE declaration, recording simple
// internal general entity declarations for later expansion.
func (p *xmlParser) parseDoctype() (*Node, error) {
	p.pos += len("<!DOCTYPE")
	if !p.skipSpace1() {
		return nil, p.errf("expected whitespace after DOCTYPE")
	}
	name := p.parseName()
	if name == "" {
		return nil, p.errf("DOCTYPE without a name")
	}
	dt := &Node{Tag: "#doctype", Text: name, Attr: map[string]string{"publicId": "", "systemId": ""}}
	p.skipSpace()
	if p.hasPrefix("SYSTEM") || p.hasPrefix("PUBLIC") {
		pub := p.hasPrefix("PUBLIC")
		if pub {
			p.pos += len("PUBLIC")
		} else {
			p.pos += len("SYSTEM")
		}
		if !p.skipSpace1() {
			return nil, p.errf("expected whitespace in the external ID")
		}
		lit, err := p.parseLiteral()
		if err != nil {
			return nil, err
		}
		if pub {
			dt.Attr["publicId"] = lit
			if !p.skipSpace1() {
				return nil, p.errf("expected whitespace in the external ID")
			}
			lit, err = p.parseLiteral()
			if err != nil {
				return nil, err
			}
		}
		dt.Attr["systemId"] = lit
		p.skipSpace()
	}
	if p.peek() == '[' {
		p.pos++
		if err := p.parseInternalSubset(); err != nil {
			return nil, err
		}
		p.skipSpace()
	}
	if p.peek() != '>' {
		return nil, p.errf("expected '>' to close the DOCTYPE")
	}
	p.pos++
	return dt, nil
}

// parseLiteral consumes a single- or double-quoted literal and
// returns its raw contents.
func (p *xmlParser) parseLiteral() (string, error) {
	q := p.peek()
	if q != '"' && q != '\'' {
		return "", p.errf("expected a quoted literal")
	}
	p.pos++
	i := strings.IndexByte(p.s[p.pos:], q)
	if i < 0 {
		return "", p.errf("unterminated literal")
	}
	v := p.s[p.pos : p.pos+i]
	p.pos += i + 1
	return v, nil
}

// parseInternalSubset consumes declarations up to and including
// the closing "]". Only internal general entity declarations are
// interpreted; everything else is scanned and skipped.
func (p *xmlParser) parseInternalSubset() error {
	for {
		p.skipSpace()
		if p.eof() {
			return p.errf("unterminated internal DTD subset")
		}
		switch {
		case p.peek() == ']':
			p.pos++
			return nil
		case p.hasPrefix("<!--"):
			if _, err := p.parseComment(nil); err != nil {
				return err
			}
		case p.hasPrefix("<?"):
			if _, err := p.parsePI(nil); err != nil {
				return err
			}
		case p.hasPrefix("<!ENTITY"):
			if err := p.parseEntityDecl(); err != nil {
				return err
			}
		case p.hasPrefix("<!"):
			if err := p.skipDecl(); err != nil {
				return err
			}
		case p.peek() == '%':
			// A parameter-entity reference between declarations:
			// skip "%name;" without expanding it.
			p.pos++
			if n := p.parseName(); n == "" || p.peek() != ';' {
				return p.errf("malformed parameter-entity reference")
			}
			p.pos++
		default:
			return p.errf("unexpected content in the internal DTD subset")
		}
	}
}

// skipDecl consumes one "<!...>" declaration, honouring quoted
// literals and a bracketed conditional section body.
func (p *xmlParser) skipDecl() error {
	depth := 0
	for !p.eof() {
		switch p.s[p.pos] {
		case '"', '\'':
			if _, err := p.parseLiteral(); err != nil {
				return err
			}
		case '[':
			depth++
			p.pos++
		case ']':
			depth--
			p.pos++
		case '>':
			if depth <= 0 {
				p.pos++
				return nil
			}
			p.pos++
		default:
			p.pos++
		}
	}
	return p.errf("unterminated declaration")
}

// parseEntityDecl consumes one <!ENTITY ...> declaration. Simple
// internal general entities are recorded; parameter entities and
// external entities are only noted (external ones make later
// references an error, as the external subset is never read).
func (p *xmlParser) parseEntityDecl() error {
	p.pos += len("<!ENTITY")
	if !p.skipSpace1() {
		return p.errf("expected whitespace after ENTITY")
	}
	param := false
	if p.peek() == '%' {
		param = true
		p.pos++
		if !p.skipSpace1() {
			return p.errf("expected whitespace in the entity declaration")
		}
	}
	name := p.parseName()
	if name == "" {
		return p.errf("entity declaration without a name")
	}
	if !p.skipSpace1() {
		return p.errf("expected whitespace in the entity declaration")
	}
	if q := p.peek(); q == '"' || q == '\'' {
		value, err := p.parseLiteral()
		if err != nil {
			return err
		}
		if !param {
			if _, dup := p.entities[name]; !dup {
				p.entities[name] = value
			}
		}
	} else {
		// An external entity (SYSTEM / PUBLIC ...): skipped, and
		// referencing it is an error.
		if err := p.skipDeclTail(); err != nil {
			return err
		}
		if !param {
			p.external[name] = true
		}
		return nil
	}
	p.skipSpace()
	if p.peek() != '>' {
		return p.errf("expected '>' to close the entity declaration")
	}
	p.pos++
	return nil
}

// skipDeclTail consumes the rest of a declaration after its first
// token, up to and including the closing '>'.
func (p *xmlParser) skipDeclTail() error {
	for !p.eof() {
		switch p.s[p.pos] {
		case '"', '\'':
			if _, err := p.parseLiteral(); err != nil {
				return err
			}
		case '>':
			p.pos++
			return nil
		default:
			p.pos++
		}
	}
	return p.errf("unterminated declaration")
}

// parseReference consumes "&...;" at the current position (which
// must point at '&') and returns the referenced character (for a
// character reference) or the replacement text (for an entity
// reference, already recursively expanded as character data).
func (p *xmlParser) parseReference(inAttr bool) (string, error) {
	p.pos++ // consume '&'
	if p.peek() == '#' {
		p.pos++
		var v int64
		var err error
		if p.peek() == 'x' {
			p.pos++
			start := p.pos
			for !p.eof() && isHexDigit(p.s[p.pos]) {
				p.pos++
			}
			if p.pos == start {
				return "", p.errf("empty character reference")
			}
			v, err = strconv.ParseInt(p.s[start:p.pos], 16, 32)
		} else {
			start := p.pos
			for !p.eof() && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
				p.pos++
			}
			if p.pos == start {
				return "", p.errf("empty character reference")
			}
			v, err = strconv.ParseInt(p.s[start:p.pos], 10, 32)
		}
		if err != nil || p.peek() != ';' {
			return "", p.errf("malformed character reference")
		}
		p.pos++
		if !IsXMLChar(rune(v)) {
			return "", p.errf("character reference to U+%04X, which is not an XML character", v)
		}
		return string(rune(v)), nil
	}
	name := p.parseName()
	if name == "" || p.peek() != ';' {
		return "", p.errf("malformed entity reference")
	}
	p.pos++
	switch name {
	case "amp":
		return "&", nil
	case "lt":
		return "<", nil
	case "gt":
		return ">", nil
	case "quot":
		return "\"", nil
	case "apos":
		return "'", nil
	}
	raw, ok := p.entities[name]
	if !ok {
		return "", p.errf("undefined entity &%s;", name)
	}
	return p.expandEntity(name, raw, inAttr, 0)
}

// expandEntity expands the replacement text of an internal
// entity: character references and nested entity references are
// resolved recursively. In attribute values, literal whitespace
// of the replacement text is normalized to a space and a literal
// '<' is an error, per the attribute-value normalization rules;
// in content the text is taken as character data as-is.
func (p *xmlParser) expandEntity(name, raw string, inAttr bool, depth int) (string, error) {
	if depth > 40 {
		return "", p.errf("entity expansion too deep at &%s;", name)
	}
	sub := &xmlParser{s: raw, entities: p.entities, external: p.external}
	var sb strings.Builder
	for !sub.eof() {
		switch sub.s[sub.pos] {
		case '&':
			v, err := sub.parseReference(inAttr)
			if err != nil {
				return "", err
			}
			sb.WriteString(v)
		case '<':
			if inAttr {
				return "", p.errf("'<' in the replacement text of &%s;", name)
			}
			sb.WriteByte('<')
			sub.pos++
		case '\t', '\n':
			if inAttr {
				sb.WriteByte(' ')
			} else {
				sb.WriteByte(sub.s[sub.pos])
			}
			sub.pos++
		default:
			r, size := utf8.DecodeRuneInString(sub.s[sub.pos:])
			if !IsXMLChar(r) {
				return "", p.errf("invalid character in the replacement text of &%s;", name)
			}
			sb.WriteString(sub.s[sub.pos : sub.pos+size])
			sub.pos += size
		}
	}
	return sb.String(), nil
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// attrValue consumes a quoted attribute value: references are
// expanded and literal tab / newline characters become spaces
// (attribute-value normalization for CDATA-type attributes).
func (p *xmlParser) attrValue() (string, error) {
	q := p.peek()
	if q != '"' && q != '\'' {
		return "", p.errf("expected a quoted attribute value")
	}
	p.pos++
	var sb strings.Builder
	for {
		if p.eof() {
			return "", p.errf("unterminated attribute value")
		}
		switch c := p.s[p.pos]; c {
		case q:
			p.pos++
			return sb.String(), nil
		case '<':
			return "", p.errf("'<' in an attribute value")
		case '&':
			v, err := p.parseReference(true)
			if err != nil {
				return "", err
			}
			sb.WriteString(v)
		case '\t', '\n':
			sb.WriteByte(' ')
			p.pos++
		default:
			r, size := utf8.DecodeRuneInString(p.s[p.pos:])
			if !IsXMLChar(r) {
				return "", p.errf("invalid character in an attribute value")
			}
			sb.WriteString(p.s[p.pos : p.pos+size])
			p.pos += size
		}
	}
}

// parseElement consumes one element starting at '<'. scope holds
// the in-scope namespace bindings (prefix -> URI, "" for the
// default namespace) inherited from the ancestors.
func (p *xmlParser) parseElement(parent *Node, scope map[string]string) (*Node, error) {
	p.pos++ // consume '<'
	qname := p.parseName()
	if qname == "" {
		return nil, p.errf("expected an element name")
	}
	type rawAttr struct{ name, value string }
	var raw []rawAttr
	seen := map[string]bool{}
	empty := false
	for {
		hadSpace := p.skipSpace1()
		if p.eof() {
			return nil, p.errf("unterminated start tag")
		}
		if p.hasPrefix("/>") {
			p.pos += 2
			empty = true
			break
		}
		if p.peek() == '>' {
			p.pos++
			break
		}
		if !hadSpace {
			return nil, p.errf("expected whitespace before an attribute")
		}
		aname := p.parseName()
		if aname == "" {
			return nil, p.errf("expected an attribute name")
		}
		if seen[aname] {
			return nil, p.errf("duplicate attribute %q", aname)
		}
		seen[aname] = true
		p.skipSpace()
		if p.peek() != '=' {
			return nil, p.errf("expected '=' after the attribute name")
		}
		p.pos++
		p.skipSpace()
		v, err := p.attrValue()
		if err != nil {
			return nil, err
		}
		raw = append(raw, rawAttr{aname, v})
	}

	// Namespace processing: this element's xmlns declarations
	// extend the inherited scope before anything is resolved.
	inner := scope
	cloned := false
	cloneScope := func() {
		if !cloned {
			cloned = true
			inner = make(map[string]string, len(scope)+2)
			for k, v := range scope {
				inner[k] = v
			}
		}
	}
	for _, a := range raw {
		switch {
		case a.name == "xmlns":
			cloneScope()
			inner[""] = a.value
		case strings.HasPrefix(a.name, "xmlns:"):
			prefix := a.name[len("xmlns:"):]
			if prefix == "" {
				return nil, p.errf("a namespace declaration must not have an empty prefix")
			}
			if prefix == "xmlns" {
				return nil, p.errf("the xmlns prefix must not be declared")
			}
			if a.value == "" {
				return nil, p.errf("the prefix %q must not be undeclared", prefix)
			}
			if a.value == nsXMLNSURI {
				return nil, p.errf("the XMLNS namespace must not be bound to a prefix")
			}
			if prefix == "xml" && a.value != nsXMLURI {
				return nil, p.errf("the xml prefix must be bound to the XML namespace")
			}
			cloneScope()
			inner[prefix] = a.value
		}
	}
	lookup := func(prefix string) (string, bool) {
		if prefix == "xml" {
			return nsXMLURI, true
		}
		if prefix == "xmlns" {
			return nsXMLNSURI, true
		}
		v, ok := inner[prefix]
		return v, ok && v != ""
	}
	elPrefix := ""
	if i := strings.IndexByte(qname, ':'); i >= 0 {
		elPrefix = qname[:i]
		if elPrefix == "" || qname[i+1:] == "" {
			return nil, p.errf("empty prefix or local name in the element name %q", qname)
		}
		if strings.IndexByte(qname[i+1:], ':') >= 0 {
			return nil, p.errf("multiple colons in the element name %q", qname)
		}
	}
	elNS := ""
	if elPrefix != "" {
		ns, ok := lookup(elPrefix)
		if !ok {
			return nil, p.errf("unbound element prefix %q", elPrefix)
		}
		elNS = ns
	} else {
		elNS = inner[""]
	}
	n := &Node{Tag: qname, NS: elNS, Prefix: elPrefix, Attr: map[string]string{}, Parent: parent}
	type nsKey struct{ ns, local string }
	attrKeys := map[nsKey]bool{}
	for _, a := range raw {
		ns, prefix, local := "", "", a.name
		switch {
		case a.name == "xmlns":
			ns, local = nsXMLNSURI, "xmlns"
		case strings.HasPrefix(a.name, "xmlns:"):
			ns, prefix, local = nsXMLNSURI, "xmlns", a.name[len("xmlns:"):]
		default:
			if i := strings.IndexByte(a.name, ':'); i >= 0 {
				prefix, local = a.name[:i], a.name[i+1:]
				if prefix == "" || local == "" {
					// An attribute name with an empty prefix (":x")
					// never resolves through the default namespace;
					// it is not namespace-well-formed (Issue #907).
					return nil, p.errf("empty prefix or local name in the attribute name %q", a.name)
				}
				if strings.IndexByte(local, ':') >= 0 {
					return nil, p.errf("multiple colons in the attribute name %q", a.name)
				}
				v, ok := lookup(prefix)
				if !ok {
					return nil, p.errf("unbound attribute prefix %q", prefix)
				}
				ns = v
			}
		}
		key := nsKey{ns, local}
		if attrKeys[key] {
			return nil, p.errf("duplicate attribute %q after namespace resolution", a.name)
		}
		attrKeys[key] = true
		skey := AttrKeyFor(ns, prefix, local)
		if ns != "" || prefix != "" {
			n.SetAttrNS(skey, ns, prefix)
		}
		n.SetAttrEntry(skey, a.value)
	}
	if empty {
		return n, nil
	}
	if err := p.parseContent(n, qname, inner); err != nil {
		return nil, err
	}
	return n, nil
}

// parseContent consumes the content of the element n (whose start
// tag had the qualified name qname) up to and including its end
// tag.
func (p *xmlParser) parseContent(n *Node, qname string, scope map[string]string) error {
	var text strings.Builder
	flushText := func() {
		if text.Len() > 0 {
			n.Children = append(n.Children, &Node{Text: text.String(), Parent: n})
			text.Reset()
		}
	}
	for {
		if p.eof() {
			return p.errf("unterminated element %q", qname)
		}
		switch {
		case p.hasPrefix("</"):
			flushText()
			p.pos += 2
			name := p.parseName()
			p.skipSpace()
			if p.peek() != '>' {
				return p.errf("expected '>' in the end tag")
			}
			p.pos++
			if name != qname {
				return p.errf("end tag %q does not match the start tag %q", name, qname)
			}
			return nil
		case p.hasPrefix("<!--"):
			flushText()
			c, err := p.parseComment(n)
			if err != nil {
				return err
			}
			n.Children = append(n.Children, c)
		case p.hasPrefix("<![CDATA["):
			flushText()
			p.pos += len("<![CDATA[")
			i := strings.Index(p.s[p.pos:], "]]>")
			if i < 0 {
				return p.errf("unterminated CDATA section")
			}
			data := p.s[p.pos : p.pos+i]
			if err := p.checkChars(data); err != nil {
				return err
			}
			p.pos += i + 3
			n.Children = append(n.Children, &Node{Text: data, CDATA: true, Parent: n})
		case p.hasPrefix("<?"):
			flushText()
			pi, err := p.parsePI(n)
			if err != nil {
				return err
			}
			n.Children = append(n.Children, pi)
		case p.hasPrefix("<!"):
			return p.errf("unexpected markup declaration in content")
		case p.peek() == '<':
			flushText()
			el, err := p.parseElement(n, scope)
			if err != nil {
				return err
			}
			n.Children = append(n.Children, el)
		case p.peek() == '&':
			v, err := p.parseReference(false)
			if err != nil {
				return err
			}
			text.WriteString(v)
		default:
			// A run of character data up to the next '<' or '&'.
			start := p.pos
			for !p.eof() && p.s[p.pos] != '<' && p.s[p.pos] != '&' {
				p.pos++
			}
			run := p.s[start:p.pos]
			if strings.Contains(run, "]]>") {
				return p.errf("\"]]>\" in character data")
			}
			if err := p.checkChars(run); err != nil {
				return err
			}
			text.WriteString(run)
		}
	}
}
