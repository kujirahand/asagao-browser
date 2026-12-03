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

func checkStructure(name string, data []byte) []Finding {
	z := html.NewTokenizer(bytes.NewReader(data))
	var stack []string
	unmatchedCounts := make(map[string]int)
	var unmatchedOrder []string

	var doctypeFindings []Finding
	seenDoctype, seenElementStart, seenHTMLStart := false, false, false
	reportedBadName, reportedLate := false, false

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

	popWhileTopIs := func(names map[string]bool) {
		for len(stack) > 0 && names[stack[len(stack)-1]] {
			stack = stack[:len(stack)-1]
		}
	}

	for {
		switch z.Next() {
		case html.ErrorToken:
			goto done

		case html.DoctypeToken:
			doctypeName := z.Token().Data
			seenDoctype = true
			if doctypeName != "html" && !reportedBadName {
				doctypeFindings = append(doctypeFindings, newFinding(name, SeverityWarning, "html-doctype",
					fmt.Sprintf("the doctype name is %q, not \"html\"; browsers use quirks mode", doctypeName)))
				reportedBadName = true
			}
			if seenElementStart && !reportedLate {
				doctypeFindings = append(doctypeFindings, newFinding(name, SeverityWarning, "html-doctype",
					"the doctype is not the first thing in the document and is ignored"))
				reportedLate = true
			}

		case html.StartTagToken:
			tag, _ := z.TagName()
			name := string(tag)
			seenElementStart = true
			if name == "html" {
				seenHTMLStart = true
			}

			// A second <form> while one is open is ignored by the
			// parser, and a start tag for a, button or a heading
			// closes the open one of the same kind.
			if name == "form" || name == "a" || name == "button" {
				skip := false
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i] == name {
						if name == "form" {
							skip = true
						} else {
							stack = stack[:i]
						}
						break
					}
				}
				if skip {
					continue
				}
			}
			if len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' &&
				len(stack) > 0 {
				if top := stack[len(stack)-1]; len(top) == 2 && top[0] == 'h' && top[1] >= '1' && top[1] <= '6' {
					stack = stack[:len(stack)-1]
				}
			}

			switch {
			case pClosingElements[name] && len(stack) > 0 && stack[len(stack)-1] == "p":
				stack = stack[:len(stack)-1]

			case name == "li" && len(stack) > 0 && stack[len(stack)-1] == "li":
				stack = stack[:len(stack)-1]

			case (name == "dt" || name == "dd") &&
				len(stack) > 0 &&
				(stack[len(stack)-1] == "dt" || stack[len(stack)-1] == "dd"):
				stack = stack[:len(stack)-1]

			case name == "option" && len(stack) > 0 && stack[len(stack)-1] == "option":
				stack = stack[:len(stack)-1]

			case name == "optgroup":
				popWhileTopIs(map[string]bool{
					"option":   true,
					"optgroup": true,
				})

			case name == "tr":
				popWhileTopIs(map[string]bool{
					"td": true,
					"th": true,
					"tr": true,
				})

			case name == "td" || name == "th":
				popWhileTopIs(map[string]bool{
					"td": true,
					"th": true,
				})

			case name == "thead" || name == "tbody" || name == "tfoot":
				popWhileTopIs(map[string]bool{
					"td":    true,
					"th":    true,
					"tr":    true,
					"thead": true,
					"tbody": true,
					"tfoot": true,
				})

			case name == "body":
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i] == "head" {
						stack = stack[:i]
						break
					}
				}
			}

			// Table structure: with the implied closes applied, the
			// element now on top is the context this start tag lands
			// in. Content that cannot sit directly in a table context
			// is foster-parented (moved out of the table) by parsers.
			if len(stack) > 0 {
				ctx := stack[len(stack)-1]
				switch ctx {
				case "table", "thead", "tbody", "tfoot":
					switch name {
					case "caption", "colgroup", "thead", "tbody", "tfoot", "tr", "script", "style", "template":
						if ctx != "table" && name != "tr" && name != "script" && name != "style" && name != "template" {
							recordTable("element", name, "element <"+name+"> is not allowed directly inside <"+ctx+">; the parser moves it out of the table")
						}
					case "td", "th":
						recordTable("cell", name, "table cell <"+name+"> is not inside a row (tr)")
					default:
						recordTable("element", name, "element <"+name+"> is not allowed directly inside <"+ctx+">; the parser moves it out of the table")
					}
				case "tr":
					switch name {
					case "td", "th", "script", "style", "template":
					default:
						recordTable("element", name, "element <"+name+"> is not allowed directly inside <tr>; the parser moves it out of the table")
					}
				}
			}

			if !voidElements[name] {
				stack = append(stack, name)
			}

		case html.TextToken:
			if len(stack) > 0 {
				switch stack[len(stack)-1] {
				case "table", "thead", "tbody", "tfoot", "tr":
					if strings.TrimSpace(string(z.Text())) != "" {
						ctx := stack[len(stack)-1]
						recordTable("text", ctx, "text is not allowed directly inside <"+ctx+">; the parser moves it out of the table")
					}
				}
			}

		case html.SelfClosingTagToken:
			seenElementStart = true
			continue

		case html.EndTagToken:
			tag, _ := z.TagName()
			name := string(tag)

			matched := false
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i] == name {
					stack = stack[:i]
					matched = true
					break
				}
			}
			if matched {
				continue
			}
			switch name {
			case "html", "head", "body":
				// A fragment input may omit these start tags.
			default:
				if unmatchedCounts[name] == 0 {
					unmatchedOrder = append(unmatchedOrder, name)
				}
				unmatchedCounts[name]++
			}
		}
	}

done:
	counts := make(map[string]int)
	var order []string

	for _, tag := range stack {
		if optionalEndElements[tag] {
			continue
		}
		if counts[tag] == 0 {
			order = append(order, tag)
		}
		counts[tag]++
	}

	out := make([]Finding, 0, len(order)+len(unmatchedOrder))
	for _, tag := range order {
		finding := newFinding(
			name,
			SeverityWarning,
			"html-unclosed",
			fmt.Sprintf("unclosed element: <%s> is never closed", tag),
		)
		finding.Count = counts[tag]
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
