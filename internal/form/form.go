// Package form builds HTML form submissions: it collects a form's successful
// controls into an entry list and encodes that list for a GET query or a POST
// body. It never touches the network; sending the request is the caller's job.
package form

import (
	"bytes"
	"errors"
	"mime"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Entry is one name/value pair of the entry list.
type Entry struct{ Name, Value string }

// Edits carries values the viewer changed since the document was parsed. A
// nil *Edits, or a missing key, means the document's own value is used.
type Edits struct {
	Value   map[*dom.Node]string
	Checked map[*dom.Node]bool
	// Selected overrides option selection, keyed by option element. If any
	// option of a select is registered, that select's selection is decided by
	// the map alone (an unregistered option is unselected).
	Selected map[*dom.Node]bool
	// Click holds the click position of an image submitter. An image submitter
	// without an entry (for example a keyboard submission) reports 0, 0.
	Click map[*dom.Node]Point
	// Files holds the file chosen in a file input, keyed by the input. A
	// file input without an entry is submitted as if no file was selected.
	Files map[*dom.Node]FileData
}

// FileData is a file chosen in a file input.
type FileData struct {
	Filename    string
	ContentType string // empty means application/octet-stream
	Data        []byte
}

// Point is a click position in an image submitter, in CSS pixels.
type Point struct{ X, Y int }

func (e *Edits) selected(o *dom.Node) (bool, bool) {
	if e == nil {
		return false, false
	}
	s, ok := e.Selected[o]
	return s, ok
}

func (e *Edits) click(n *dom.Node) Point {
	if e == nil {
		return Point{}
	}
	return e.Click[n]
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
	out, _ := collect(doc, form, submitter, edits)
	return out
}

// collect is Entries plus a map from the index of each file input's entry to
// that input, which multipart encoding needs to find the file content.
func collect(doc *dom.Document, form, submitter *dom.Node, edits *Edits) ([]Entry, map[int]*dom.Node) {
	var out []Entry
	files := map[int]*dom.Node{}
	if doc == nil || doc.Body == nil || form == nil {
		return nil, files
	}
	winners := radioWinners(doc, form, edits)
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.IsText() {
			return
		}
		switch n.Tag {
		case "datalist":
			// Controls inside a datalist are barred from submission.
			return
		case "input", "select", "textarea", "button":
			if Owner(doc, n) == form {
				out = appendControl(out, files, n, submitter, edits, winners)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	return out, files
}

// radioWinners returns the set of radio inputs that may contribute an
// entry: within each group (same form owner and name), only the last
// effectively checked radio wins. A parsed document can carry several
// checked attributes in one group, which a browser's parser would have
// normalized away; the entry list must do the same. Effective
// checkedness honors edits over the attribute.
func radioWinners(doc *dom.Document, form *dom.Node, edits *Edits) map[*dom.Node]bool {
	last := map[string]*dom.Node{}
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.IsText() {
			return
		}
		if n.Tag == "datalist" {
			return
		}
		if n.Tag == "input" && inputType(n) == "radio" && Owner(doc, n) == form {
			if name := n.Attr["name"]; name != "" {
				checked, ok := edits.checked(n)
				if !ok {
					checked = Checked(n)
				}
				if checked {
					last[name] = n
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	winners := make(map[*dom.Node]bool, len(last))
	for _, n := range last {
		winners[n] = true
	}
	return winners
}

func appendControl(out []Entry, files map[int]*dom.Node, n, submitter *dom.Node, edits *Edits, winners map[*dom.Node]bool) []Entry {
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
			v = ControlValue(n)
		}
		out = append(out, Entry{name, v})
		return appendDirname(out, n)
	case "select":
		if name == "" {
			return out
		}
		for _, v := range selectedValues(n, edits) {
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
		// Outside multipart a file input submits only its (empty) file name;
		// files records the input so multipart can build a real file part.
		if name == "" {
			return out
		}
		files[len(out)] = n
		return append(out, Entry{name, ""})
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
		pt := edits.click(n)
		return append(out, Entry{px, strconv.Itoa(pt.X)}, Entry{py, strconv.Itoa(pt.Y)})
	case "checkbox", "radio":
		if name == "" {
			return out
		}
		checked, ok := edits.checked(n)
		if !ok {
			checked = Checked(n)
		}
		if !checked {
			return out
		}
		if typ == "radio" && !winners[n] {
			// Another radio in the group is the checked one.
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
		v = ControlValue(n)
	}
	if typ == "hidden" && name == "_charset_" {
		// The value is the submission's encoding name; this package always
		// encodes as UTF-8. An explicit value attribute or edit wins.
		if _, has := n.Attr["value"]; !has && !ok && n.FormValue == nil {
			v = "UTF-8"
		}
	}
	out = append(out, Entry{name, v})
	if typ != "hidden" {
		out = appendDirname(out, n)
	}
	return out
}

// appendDirname adds the dirname entry that follows a control carrying a
// non-empty dirname attribute: the attribute's value as name, the control's
// directionality as value.
func appendDirname(out []Entry, n *dom.Node) []Entry {
	dn := n.Attr["dirname"]
	if dn == "" {
		return out
	}
	return append(out, Entry{dn, direction(n)})
}

// direction returns "rtl" if n or the nearest ancestor with a dir attribute
// says rtl, and "ltr" otherwise. dir=auto needs bidirectional text detection,
// which is not done here; it is approximated as "ltr".
func direction(n *dom.Node) string {
	for p := n; p != nil; p = p.Parent {
		if p.IsText() {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(p.Attr["dir"])) {
		case "rtl":
			return "rtl"
		case "ltr":
			return "ltr"
		}
	}
	return "ltr"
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

// IsSubmitButton reports whether n can submit a form: an input of type submit
// or image, or a button element whose type is submit or missing.
func IsSubmitButton(n *dom.Node) bool { return isSubmitButton(n) }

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

// ControlValue returns the live input or textarea value, falling back to its
// markup default until the control is edited.
func ControlValue(n *dom.Node) string {
	value := n.Attr["value"]
	if n.FormValue != nil {
		value = *n.FormValue
	} else if n.Tag == "textarea" {
		// The parser has already dropped the first newline after the start tag.
		var sb strings.Builder
		collectText(n, &sb)
		value = sb.String()
	}
	if n.Tag == "textarea" {
		return strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	}
	return value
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

// Checked reports the current checkedness of a checkbox or radio.
func Checked(n *dom.Node) bool {
	if n.FormChecked != nil {
		return *n.FormChecked
	}
	_, checked := n.Attr["checked"]
	return checked
}

// OptionValue returns the value used for an option in scripts and submissions.
func OptionValue(o *dom.Node) string {
	if v, ok := o.Attr["value"]; ok {
		return v
	}
	var sb strings.Builder
	collectText(o, &sb)
	return strings.Join(strings.Fields(sb.String()), " ")
}

// SelectedOptions returns the current selected options in document order.
func SelectedOptions(sel *dom.Node) []*dom.Node {
	return selectedOptions(sel, selectOptions(sel), nil)
}

// OptionSelected returns an option's current selectedness.
func OptionSelected(o *dom.Node) bool {
	if sel := optionSelect(o); sel != nil {
		for _, selected := range SelectedOptions(sel) {
			if selected == o {
				return true
			}
		}
		return false
	}
	if o.FormSelected != nil {
		return *o.FormSelected
	}
	_, selected := o.Attr["selected"]
	return selected
}

// SetOptionSelected updates the live selection without changing the markup.
func SetOptionSelected(o *dom.Node, selected bool) {
	sel := optionSelect(o)
	if sel != nil {
		_, multiple := sel.Attr["multiple"]
		if selected && !multiple {
			for _, opt := range selectOptions(sel) {
				on := opt == o
				opt.FormSelected = &on
			}
		}
	}
	o.FormSelected = &selected
}

func optionSelect(o *dom.Node) *dom.Node {
	parent := o.Parent
	if parent != nil && parent.Tag == "optgroup" {
		parent = parent.Parent
	}
	if parent != nil && parent.Tag == "select" {
		return parent
	}
	return nil
}

// SetSelectValue selects the first option with the given value and clears the
// selection when none matches, including for multiple selects.
func SetSelectValue(sel *dom.Node, value string) {
	var matched bool
	for _, o := range selectOptions(sel) {
		on := !matched && OptionValue(o) == value
		o.FormSelected = &on
		matched = matched || on
	}
}

func selectedOptions(sel *dom.Node, opts []*dom.Node, edits *Edits) []*dom.Node {
	_, multiple := sel.Attr["multiple"]
	overridden := false
	explicit := false
	for _, o := range opts {
		_, edited := edits.selected(o)
		overridden = overridden || edited
		explicit = explicit || o.FormSelected != nil
	}
	var selected []*dom.Node
	for _, o := range opts {
		var on bool
		if overridden {
			on, _ = edits.selected(o)
		} else if o.FormSelected != nil {
			on = *o.FormSelected
		} else {
			_, on = o.Attr["selected"]
		}
		if on {
			selected = append(selected, o)
		}
	}
	if multiple {
		return selected
	}
	if len(selected) > 1 {
		return selected[len(selected)-1:]
	}
	if len(selected) == 0 && (!explicit || overridden) {
		for _, o := range opts {
			if !optionDisabled(o) {
				return []*dom.Node{o}
			}
		}
	}
	return selected
}

// selectedValues returns the values of selected, enabled options.
func selectedValues(sel *dom.Node, edits *Edits) []string {
	var vals []string
	for _, o := range selectedOptions(sel, selectOptions(sel), edits) {
		if !optionDisabled(o) {
			vals = append(vals, OptionValue(o))
		}
	}
	return vals
}

// selectOptions returns the options of a select in document order, including
// those inside an optgroup.
func selectOptions(sel *dom.Node) []*dom.Node {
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
	return opts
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

// ErrMultipart is returned when a multipart/form-data body cannot be
// assembled, for example when the multipart writer fails. A successful
// multipart submission never returns it.
var ErrMultipart = errors.New("form: cannot build multipart/form-data body")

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
	// A <base href> in the document replaces the document URL as
	// the base the action resolves against. Only http/https (or a
	// scheme-less local) base is adopted: a javascript:, data: or
	// file: base href must not become a submission target.
	if doc != nil {
		if href := doc.BaseHref(); href != "" {
			if bu, err := url.Parse(href); err == nil {
				resolved := baseURL.ResolveReference(bu)
				switch resolved.Scheme {
				case "http", "https", "":
					baseURL = resolved
				}
			}
		}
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

	entries, files := collect(doc, form, submitter, edits)

	if method == "GET" {
		u.RawQuery = encodeURL(entries)
		u.ForceQuery = false
		return Submission{Method: "GET", URL: u.String()}, nil
	}

	enctype, _ := attr("enctype", "formenctype")
	switch strings.ToLower(strings.TrimSpace(enctype)) {
	case "multipart/form-data":
		ct, body, err := encodeMultipart(entries, files, edits)
		if err != nil {
			return Submission{}, errors.Join(ErrMultipart, err)
		}
		return Submission{Method: "POST", URL: u.String(), ContentType: ct, Body: body}, nil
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

// encodeMultipart encodes entries as multipart/form-data. Entries whose index
// is in files become file parts, filled from edits; the rest are plain form
// fields. It returns the Content-Type (with the boundary) and the body.
func encodeMultipart(entries []Entry, files map[int]*dom.Node, edits *Edits) (string, []byte, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, e := range entries {
		name := normalizeNewlines(e.Name)
		if n, ok := files[i]; ok {
			var fd FileData
			if edits != nil {
				fd = edits.Files[n]
			}
			ct := fd.ContentType
			if ct == "" || !validContentType(ct) {
				// A content type is copied into a part header verbatim,
				// so anything that is not a clean media type (notably
				// one carrying CR/LF) must not reach the header.
				ct = "application/octet-stream"
			}
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", `form-data; name="`+quoteEscaper.Replace(name)+`"; filename="`+quoteEscaper.Replace(fd.Filename)+`"`)
			h.Set("Content-Type", ct)
			pw, err := w.CreatePart(h)
			if err != nil {
				return "", nil, err
			}
			if _, err := pw.Write(fd.Data); err != nil {
				return "", nil, err
			}
			continue
		}
		if err := w.WriteField(name, normalizeNewlines(e.Value)); err != nil {
			return "", nil, err
		}
	}
	if err := w.Close(); err != nil {
		return "", nil, err
	}
	return w.FormDataContentType(), buf.Bytes(), nil
}

// quoteEscaper escapes a name or file name for a quoted header parameter, as
// the standard library's multipart writer does.
var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "%0D", "\n", "%0A")

// validContentType reports whether s is usable as a part Content-Type:
// a media type that mime.ParseMediaType accepts and that contains no
// control characters.
func validContentType(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return false
		}
	}
	_, _, err := mime.ParseMediaType(s)
	return err == nil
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
