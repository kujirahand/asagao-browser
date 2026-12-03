package lint

import (
	"bytes"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

var voidElements = map[string]bool{
	"area":     true,
	"base":     true,
	"basefont": true,
	"bgsound":  true,
	"br":       true,
	"col":      true,
	"embed":    true,
	"frame":    true,
	"hr":       true,
	"img":      true,
	"input":    true,
	"keygen":   true,
	"link":     true,
	"meta":     true,
	"param":    true,
	"source":   true,
	"track":    true,
	"wbr":      true,
}

// optionalEndElements never need an end tag, so leaving them open is
// not reported.
var optionalEndElements = map[string]bool{
	"html":     true,
	"head":     true,
	"body":     true,
	"p":        true,
	"li":       true,
	"dt":       true,
	"dd":       true,
	"rt":       true,
	"rp":       true,
	"optgroup": true,
	"option":   true,
	"colgroup": true,
	"thead":    true,
	"tbody":    true,
	"tfoot":    true,
	"tr":       true,
	"td":       true,
	"th":       true,
}

// pClosingElements close an open p element when they start.
var pClosingElements = map[string]bool{
	"address":    true,
	"article":    true,
	"aside":      true,
	"blockquote": true,
	"details":    true,
	"div":        true,
	"dl":         true,
	"fieldset":   true,
	"figcaption": true,
	"figure":     true,
	"footer":     true,
	"form":       true,
	"h1":         true,
	"h2":         true,
	"h3":         true,
	"h4":         true,
	"h5":         true,
	"h6":         true,
	"header":     true,
	"hgroup":     true,
	"hr":         true,
	"main":       true,
	"menu":       true,
	"nav":        true,
	"ol":         true,
	"p":          true,
	"pre":        true,
	"section":    true,
	"table":      true,
	"ul":         true,
}

// pScopeBlockers stop the search for an open p element, approximating
// the "button scope" of the parsing spec.
var pScopeBlockers = map[string]bool{
	"applet": true, "button": true, "caption": true, "html": true,
	"marquee": true, "object": true, "select": true, "table": true,
	"td": true, "template": true, "th": true,
}

// checkStructure scans the raw tokens of a document and reports
// structural problems the parser would silently repair: elements whose
// required end tag never appears (including elements discarded when an
// ancestor's end tag or an implied close pops them), end tags with no
// matching start tag, content a parser moves out of a table, and
// doctype problems. It approximates the tree construction of the spec
// with an element stack; it is not a full parser.
func checkStructure(name string, data []byte) []Finding {
	z := html.NewTokenizer(bytes.NewReader(data))
	var stack []string

	unclosedCounts := make(map[string]int)
	var unclosedOrder []string
	recordUnclosed := func(tag string) {
		if optionalEndElements[tag] {
			return
		}
		if unclosedCounts[tag] == 0 {
			unclosedOrder = append(unclosedOrder, tag)
		}
		unclosedCounts[tag]++
	}
	// popThrough removes stack[i] and everything above it. The elements
	// above are recorded as unclosed when their end tag is required:
	// the parser drops them from the stack, but the source never
	// closed them.
	popThrough := func(i int) {
		for _, tag := range stack[i+1:] {
			recordUnclosed(tag)
		}
		stack = stack[:i]
	}
	popWhileTopIs := func(names map[string]bool) {
		for len(stack) > 0 && names[stack[len(stack)-1]] {
			stack = stack[:len(stack)-1]
		}
	}

	unmatchedCounts := make(map[string]int)
	var unmatchedOrder []string

	var tableFindings []Finding
	tableIndex := make(map[string]int)
	recordTable := func(kind, subject, message string) {
		key := kind + "\x00" + subject
		if i, ok := tableIndex[key]; ok {
			tableFindings[i].Count++
			return
		}
		tableIndex[key] = len(tableFindings)
		f := newFinding(name, SeverityWarning, "html-table-structure", message)
		tableFindings = append(tableFindings, f)
	}

	var doctypeFindings []Finding
	seenDoctype, seenElementStart, seenHTMLStart, seenText := false, false, false, false
	reportedBadName, reportedLate := false, false

	inForeign := func() bool {
		for _, tag := range stack {
			if tag == "svg" || tag == "math" {
				return true
			}
		}
		return false
	}

	// startTag runs the checks and stack updates for a start tag.
	// hiddenInput is true for <input type=hidden>, which may sit
	// directly in a table.
	startTag := func(tag string, hiddenInput bool) {
		seenElementStart = true
		if tag == "html" {
			seenHTMLStart = true
		}

		// A second <form> while one is open is ignored by the parser;
		// a start tag for a, button or a heading closes the open one.
		if tag == "form" || tag == "a" || tag == "button" {
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i] == tag {
					if tag == "form" {
						return // ignored entirely
					}
					popThrough(i)
					break
				}
			}
		}
		if len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6' &&
			len(stack) > 0 {
			if top := stack[len(stack)-1]; len(top) == 2 && top[0] == 'h' && top[1] >= '1' && top[1] <= '6' {
				stack = stack[:len(stack)-1]
			}
		}

		switch {
		case pClosingElements[tag]:
			// Close a p element in scope, if any.
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i] == "p" {
					popThrough(i)
					break
				}
				if pScopeBlockers[stack[i]] {
					break
				}
			}
		case tag == "li" && len(stack) > 0 && stack[len(stack)-1] == "li":
			stack = stack[:len(stack)-1]
		case (tag == "dt" || tag == "dd") &&
			len(stack) > 0 &&
			(stack[len(stack)-1] == "dt" || stack[len(stack)-1] == "dd"):
			stack = stack[:len(stack)-1]
		case tag == "option" && len(stack) > 0 && stack[len(stack)-1] == "option":
			stack = stack[:len(stack)-1]
		case tag == "optgroup":
			popWhileTopIs(map[string]bool{"option": true, "optgroup": true})
		case tag == "tr":
			popWhileTopIs(map[string]bool{"td": true, "th": true, "tr": true})
		case tag == "td" || tag == "th":
			popWhileTopIs(map[string]bool{"td": true, "th": true})
		case tag == "thead" || tag == "tbody" || tag == "tfoot":
			popWhileTopIs(map[string]bool{
				"td": true, "th": true, "tr": true,
				"thead": true, "tbody": true, "tfoot": true,
			})
		case tag == "body":
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i] == "head" {
					stack = stack[:i]
					break
				}
			}
		}

		// Table structure: with the implied closes applied, the element
		// now on top is the context this start tag lands in. Content
		// that cannot sit directly in a table context is moved out of
		// the table (foster parenting) by parsers. A form in a table
		// context is inserted and immediately closed by the parser,
		// so it never goes on the stack.
		formInTable := false
		if len(stack) > 0 {
			ctx := stack[len(stack)-1]
			switch ctx {
			case "table", "thead", "tbody", "tfoot":
				switch tag {
				case "caption", "colgroup", "thead", "tbody", "tfoot", "tr", "script", "style", "template":
					if ctx != "table" && tag != "tr" && tag != "script" && tag != "style" && tag != "template" {
						recordTable("element", tag, "element <"+tag+"> is not allowed directly inside <"+ctx+">; the parser moves it out of the table")
					}
				case "td", "th":
					recordTable("cell", tag, "table cell <"+tag+"> is not inside a row (tr)")
				case "form":
					recordTable("element", tag, "a form element directly inside <"+ctx+"> is inserted empty and closed at once by the parser, so controls after it end up outside the form")
					formInTable = true
				case "input":
					if hiddenInput {
						recordTable("hidden-input", tag, "a hidden input directly inside <"+ctx+"> is not moved out of the table; the parser keeps it there, which is rarely intended")
					} else {
						recordTable("element", tag, "element <input> is not allowed directly inside <"+ctx+">; the parser moves it out of the table")
					}
				default:
					recordTable("element", tag, "element <"+tag+"> is not allowed directly inside <"+ctx+">; the parser moves it out of the table")
				}
			case "tr":
				switch tag {
				case "td", "th", "script", "style", "template":
				case "form":
					recordTable("element", tag, "a form element directly inside <tr> is inserted empty and closed at once by the parser, so controls after it end up outside the form")
					formInTable = true
				case "input":
					if hiddenInput {
						recordTable("hidden-input", tag, "a hidden input directly inside <tr> is not moved out of the table; the parser keeps it there, which is rarely intended")
					} else {
						recordTable("element", tag, "element <input> is not allowed directly inside <tr>; the parser moves it out of the table")
					}
				default:
					recordTable("element", tag, "element <"+tag+"> is not allowed directly inside <tr>; the parser moves it out of the table")
				}
			}
		}

		if !voidElements[tag] && !formInTable {
			stack = append(stack, tag)
		}
	}

	for {
		switch z.Next() {
		case html.ErrorToken:
			goto done

		case html.DoctypeToken:
			doctypeName := z.Token().Data
			if seenDoctype || seenElementStart || seenText {
				if !reportedLate {
					doctypeFindings = append(doctypeFindings, newFinding(name, SeverityWarning, "html-doctype",
						"the doctype is not the first thing in the document and is ignored"))
					reportedLate = true
				}
			}
			seenDoctype = true
			if doctypeName != "html" && !reportedBadName {
				doctypeFindings = append(doctypeFindings, newFinding(name, SeverityWarning, "html-doctype",
					fmt.Sprintf("the doctype name is %q, not \"html\"; browsers use quirks mode", doctypeName)))
				reportedBadName = true
			}

		case html.StartTagToken:
			tag, _ := z.TagName()
			startTag(string(tag), inputTypeHidden(z))

		case html.SelfClosingTagToken:
			tag, _ := z.TagName()
			seenElementStart = true
			tagName := string(tag)
			if tagName == "html" {
				seenHTMLStart = true
			}
			// In foreign content (SVG/MathML) a self-closing tag is
			// real. Everywhere else the flag is ignored on non-void
			// elements, so the tag is handled like a start tag; void
			// elements need no handling at all.
			if !voidElements[tagName] && tagName != "svg" && tagName != "math" && !inForeign() {
				startTag(tagName, false)
			}

		case html.TextToken:
			text := string(z.Text())
			if strings.TrimSpace(text) != "" {
				seenText = true
				if len(stack) > 0 {
					switch stack[len(stack)-1] {
					case "table", "thead", "tbody", "tfoot", "tr":
						ctx := stack[len(stack)-1]
						recordTable("text", ctx, "text is not allowed directly inside <"+ctx+">; the parser moves it out of the table")
					}
				}
			}

		case html.EndTagToken:
			tag, _ := z.TagName()
			tagName := string(tag)
			matched := false
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i] == tagName {
					popThrough(i)
					matched = true
					break
				}
			}
			if matched {
				continue
			}
			switch tagName {
			case "html", "head", "body":
				// A fragment input may omit these start tags.
			default:
				if unmatchedCounts[tagName] == 0 {
					unmatchedOrder = append(unmatchedOrder, tagName)
				}
				unmatchedCounts[tagName]++
			}
		}
	}

done:
	for _, tag := range stack {
		recordUnclosed(tag)
	}

	out := make([]Finding, 0, len(unclosedOrder)+len(unmatchedOrder))
	for _, tag := range unclosedOrder {
		finding := newFinding(
			name,
			SeverityWarning,
			"html-unclosed",
			fmt.Sprintf("unclosed element: <%s> is never closed", tag),
		)
		finding.Count = unclosedCounts[tag]
		out = append(out, finding)
	}
	for _, tag := range unmatchedOrder {
		finding := newFinding(
			name,
			SeverityWarning,
			"html-unmatched-end-tag",
			fmt.Sprintf("end tag without a matching start tag: </%s>", tag),
		)
		finding.Count = unmatchedCounts[tag]
		out = append(out, finding)
	}
	out = append(out, tableFindings...)
	if !seenDoctype && seenHTMLStart {
		out = append(out, newFinding(name, SeverityWarning, "html-doctype",
			"the document has no doctype; without one, browsers use quirks mode"))
	}
	out = append(out, doctypeFindings...)
	return out
}

// inputTypeHidden reports whether the tokenizer's current start tag is
// an input element with type=hidden.
func inputTypeHidden(z *html.Tokenizer) bool {
	for {
		key, val, more := z.TagAttr()
		if string(key) == "type" && strings.EqualFold(string(val), "hidden") {
			return true
		}
		if !more {
			return false
		}
	}
}
