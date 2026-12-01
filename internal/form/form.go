// Package form builds HTML form submissions: it collects a form's successful
// controls into an entry list and encodes that list for a GET query or a POST
// body. It never touches the network; sending the request is the caller's job.
package form

import (
	"errors"
	"net/url"
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// Entry is one name/value pair of the entry list.
type Entry struct{ Name, Value string }

// Edits carries values the viewer changed since the document was parsed. A
// nil *Edits, or a missing key, means the document's own value is used.
type Edits struct {
	Value   map[*dom.Node]string
	Checked map[*dom.Node]bool
}

func (e *Edits) value(n *dom.Node) (string, bool) {
	if e == nil {
		return "", false
	}
	v, ok := e.Value[n]
	return v, ok
}

func (e *Edits) checked(n *dom.Node) (bool, bool) {
	if e == nil {
		return false, false
	}
	c, ok := e.Checked[n]
	return c, ok
}

// Owner returns the form owner of the control n: the form that n's form
// attribute names, otherwise the nearest ancestor form, otherwise nil. A form
// attribute that names no form element yields nil.
func Owner(doc *dom.Document, n *dom.Node) *dom.Node {
	if id, ok := n.Attr["form"]; ok {
		if doc == nil || doc.Body == nil || id == "" {
			return nil
		}
		if f := findByID(doc.Body, id); f != nil && f.Tag == "form" {
			return f
		}
		return nil
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Tag == "form" {
			return p
		}
	}
	return nil
}

func findByID(n *dom.Node, id string) *dom.Node {
	if !n.IsText() && n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if f := findByID(c, id); f != nil {
			return f
		}
	}
	return nil
}

// Entries collects the successful controls of form in document order.
// submitter is the submit button that was pressed, or nil for an implicit
// submission.
func Entries(doc *dom.Document, form, submitter *dom.Node, edits *Edits) []Entry {
	var out []Entry
	if doc == nil || doc.Body == nil || form == nil {
		return nil
	}
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.IsText() {
			return
		}
		switch n.Tag {
		case "input", "select", "textarea", "button":
			if Owner(doc, n) == form {
				out = appendControl(out, n, submitter, edits)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	return out
}

func appendControl(out []Entry, n, submitter *dom.Node, edits *Edits) []Entry {
	if _, ok := n.Attr["disabled"]; ok || inDisabledFieldset(n) {
		return out
	}
	name := n.Attr["name"]
	switch n.Tag {
	case "button":
		if name == "" || n != submitter {
			return out
		}
		switch buttonType(n) {
		case "submit":
			return append(out, Entry{name, n.Attr["value"]})
		}
		return out
	case "textarea":
		if name == "" {
			return out
		}
		v, ok := edits.value(n)
		if !ok {
			v = textareaValue(n)
		}
		return append(out, Entry{name, v})
	case "select":
		if name == "" {
			return out
		}
		for _, v := range selectedValues(n) {
			out = append(out, Entry{name, v})
		}
		return out
	}

	// input
	typ := inputType(n)
	switch typ {
	case "button", "reset":
		return out
	case "file":
		// File inputs are skipped: the viewer cannot hold file data yet, so
		// there is nothing to send. Multipart support (F-6) revisits this.
		return out
	case "submit":
		if n != submitter || name == "" {
			return out
		}
		return append(out, Entry{name, n.Attr["value"]})
	case "image":
		if n != submitter {
			return out
		}
		px, py := "x", "y"
		if name != "" {
			px, py = name+".x", name+".y"
		}
		return append(out, Entry{px, "0"}, Entry{py, "0"})
	case "checkbox", "radio":
		if name == "" {
			return out
		}
		checked, ok := edits.checked(n)
		if !ok {
			_, checked = n.Attr["checked"]
		}
		if !checked {
			return out
		}
		v, ok := n.Attr["value"]
		if !ok {
			v = "on"
		}
		return append(out, Entry{name, v})
	}
	if name == "" {
		return out
	}
	v, ok := edits.value(n)
	if !ok {
		v = n.Attr["value"]
	}
	return append(out, Entry{name, v})
}

func inputType(n *dom.Node) string {
	return strings.ToLower(strings.TrimSpace(n.Attr["type"]))
}

// buttonType returns "submit", "reset" or "button"; a missing or unknown type
// is "submit".
func buttonType(n *dom.Node) string {
	switch t := strings.ToLower(strings.TrimSpace(n.Attr["type"])); t {
	case "reset", "button":
		return t
	}
	return "submit"
}

// isSubmitButton reports whether n can submit a form.
func isSubmitButton(n *dom.Node) bool {
	switch n.Tag {
	case "button":
		return buttonType(n) == "submit"
	case "input":
		t := inputType(n)
		return t == "submit" || t == "image"
	}
	return false
}

// inDisabledFieldset reports whether n sits inside a disabled fieldset,
// excluding descendants of that fieldset's first legend child.
func inDisabledFieldset(n *dom.Node) bool {
	prev := n
	for p := n.Parent; p != nil; prev, p = p, p.Parent {
		if p.Tag != "fieldset" {
			continue
		}
		if _, ok := p.Attr["disabled"]; !ok {
			continue
		}
		var legend *dom.Node
		for _, c := range p.Children {
			if c.Tag == "legend" {
				legend = c
				break
			}
		}
		if prev != legend {
			return true
		}
	}
	return false
}

// textareaValue returns the textarea's child text. The HTML parser already
// drops the single newline that may follow the start tag, so it is not
// stripped a second time here.
func textareaValue(n *dom.Node) string {
	var sb strings.Builder
	collectText(n, &sb)
	return sb.String()
}

func collectText(n *dom.Node, sb *strings.Builder) {
	for _, c := range n.Children {
		if c.IsText() {
			sb.WriteString(c.Text)
		} else {
			collectText(c, sb)
		}
	}
}

// selectedValues returns the values of the selected, enabled options of a
// select element.
func selectedValues(sel *dom.Node) []string {
	_, multiple := sel.Attr["multiple"]
	var opts []*dom.Node
	var find func(n *dom.Node)
	find = func(n *dom.Node) {
		for _, c := range n.Children {
			switch c.Tag {
			case "option":
				opts = append(opts, c)
			case "optgroup":
				find(c)
			}
		}
	}
	find(sel)

	var selected []*dom.Node
	for _, o := range opts {
		if _, ok := o.Attr["selected"]; ok {
			selected = append(selected, o)
		}
	}
	if !multiple {
		if len(selected) > 1 {
			selected = selected[len(selected)-1:]
		} else if len(selected) == 0 {
			// A single-choice select with nothing marked shows its first
			// non-disabled option.
			for _, o := range opts {
				if !optionDisabled(o) {
					selected = []*dom.Node{o}
					break
				}
			}
		}
	}
	var vals []string
	for _, o := range selected {
		if optionDisabled(o) {
			continue
		}
		v, ok := o.Attr["value"]
		if !ok {
			var sb strings.Builder
			collectText(o, &sb)
			v = strings.Join(strings.Fields(sb.String()), " ")
		}
		vals = append(vals, v)
	}
	return vals
}

func optionDisabled(o *dom.Node) bool {
	if _, ok := o.Attr["disabled"]; ok {
		return true
	}
	if g := o.Parent; g != nil && g.Tag == "optgroup" {
		_, ok := g.Attr["disabled"]
		return ok
	}
	return false
}

// Submission is a fully built form request, ready to send.
type Submission struct {
	Method      string // "GET" or "POST"
	URL         string
	ContentType string // empty for GET
	Body        []byte // nil for GET
}

// ErrMultipart is returned for enctype multipart/form-data, which is not
// supported yet (F-6).
var ErrMultipart = errors.New("form: multipart/form-data is not supported yet")

// ErrDialog is returned for method=dialog, which submits nothing.
var ErrDialog = errors.New("form: method=dialog does not submit")

// Build assembles the request for submitting form. base is the document URL
// that a missing or relative action resolves against.
func Build(doc *dom.Document, base string, form, submitter *dom.Node, edits *Edits) (Submission, error) {
	if form == nil {
		return Submission{}, errors.New("form: nil form")
	}
	// A submitter only counts if it really is one of this form's submit
	// buttons.
	if submitter != nil && (!isSubmitButton(submitter) || Owner(doc, submitter) != form) {
		submitter = nil
	}
	attr := func(formAttr, submitterAttr string) (string, bool) {
		if submitter != nil {
			if v, ok := submitter.Attr[submitterAttr]; ok {
				return v, true
			}
		}
		v, ok := form.Attr[formAttr]
		return v, ok
	}

	method, _ := attr("method", "formmethod")
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "dialog":
		return Submission{}, ErrDialog
	case "post":
		method = "POST"
	default:
		method = "GET"
	}

	action, _ := attr("action", "formaction")
	action = strings.TrimSpace(action)
	baseURL, err := url.Parse(base)
	if err != nil {
		return Submission{}, err
	}
	target := baseURL
	if action != "" {
		ref, err := url.Parse(action)
		if err != nil {
			return Submission{}, err
		}
		target = baseURL.ResolveReference(ref)
	}
	u := *target

	entries := Entries(doc, form, submitter, edits)

	if method == "GET" {
		u.RawQuery = encodeURL(entries)
		u.ForceQuery = false
		u.Fragment, u.RawFragment = "", ""
		return Submission{Method: "GET", URL: u.String()}, nil
	}

	enctype, _ := attr("enctype", "formenctype")
	switch strings.ToLower(strings.TrimSpace(enctype)) {
	case "multipart/form-data":
		return Submission{}, ErrMultipart
	case "text/plain":
		return Submission{Method: "POST", URL: u.String(), ContentType: "text/plain", Body: []byte(encodePlain(entries))}, nil
	}
	return Submission{
		Method:      "POST",
		URL:         u.String(),
		ContentType: "application/x-www-form-urlencoded",
		Body:        []byte(encodeURL(entries)),
	}, nil
}

// normalizeNewlines converts every CR, LF and CRLF to CRLF.
func normalizeNewlines(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

// encodeURL encodes entries as application/x-www-form-urlencoded.
func encodeURL(entries []Entry) string {
	var sb strings.Builder
	for i, e := range entries {
		if i > 0 {
			sb.WriteByte('&')
		}
		percentEncode(&sb, normalizeNewlines(e.Name))
		sb.WriteByte('=')
		percentEncode(&sb, normalizeNewlines(e.Value))
	}
	return sb.String()
}

func percentEncode(sb *strings.Builder, s string) {
	const hex = "0123456789ABCDEF"
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '*', c == '-', c == '.', c == '_':
			sb.WriteByte(c)
		case c == ' ':
			sb.WriteByte('+')
		default:
			sb.WriteByte('%')
			sb.WriteByte(hex[c>>4])
			sb.WriteByte(hex[c&15])
		}
	}
}

// encodePlain encodes entries as text/plain: one name=value line per entry,
// each terminated by CRLF, with no escaping.
func encodePlain(entries []Entry) string {
	var sb strings.Builder
	for _, e := range entries {
		sb.WriteString(normalizeNewlines(e.Name))
		sb.WriteByte('=')
		sb.WriteString(normalizeNewlines(e.Value))
		sb.WriteString("\r\n")
	}
	return sb.String()
}
