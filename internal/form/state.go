package form

import "github.com/kujirahand/asagao-browser/internal/dom"

// State holds the checked state of the checkboxes and radio buttons and the
// option selection of the selects of one document, independent of any viewer.
// It starts from the checked and selected attributes and changes as the user
// clicks.
type State struct {
	selects map[*dom.Node][]*dom.Node // select -> its options in document order
	selInit map[*dom.Node]bool        // option -> initially selected
	selCur  map[*dom.Node]bool
	selOrd  []*dom.Node // selects in document order
	init    map[*dom.Node]bool
	cur     map[*dom.Node]bool
	order   []*dom.Node
	members map[*dom.Node][]*dom.Node // radio -> every radio of its group
}

type radioGroup struct {
	owner *dom.Node
	name  string
}

// NewState reads the initial checked state from doc. In a radio group (same
// form owner and same non-empty name) the last checked radio in document
// order wins; a radio without a name is a group of its own.
func NewState(doc *dom.Document) *State {
	s := &State{
		init:    map[*dom.Node]bool{},
		cur:     map[*dom.Node]bool{},
		members: map[*dom.Node][]*dom.Node{},
		selects: map[*dom.Node][]*dom.Node{},
		selInit: map[*dom.Node]bool{},
		selCur:  map[*dom.Node]bool{},
	}
	if doc == nil || doc.Body == nil {
		return s
	}
	groups := map[radioGroup][]*dom.Node{}
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.IsText() {
			return
		}
		switch n.Tag {
		case "datalist":
			return
		case "select":
			s.addSelect(n)
			return
		case "input":
			typ := inputType(n)
			if typ != "checkbox" && typ != "radio" {
				break
			}
			checked := Checked(n)
			s.order = append(s.order, n)
			if typ == "radio" {
				if name := n.Attr["name"]; name != "" {
					k := radioGroup{Owner(doc, n), name}
					if checked {
						for _, o := range groups[k] {
							s.cur[o] = false
						}
					}
					groups[k] = append(groups[k], n)
				} else {
					s.members[n] = []*dom.Node{n}
				}
			}
			s.cur[n] = checked
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	// Point every named radio at its group's final member list.
	for _, g := range groups {
		for _, n := range g {
			s.members[n] = g
		}
	}
	for n, v := range s.cur {
		s.init[n] = v
	}
	return s
}

// addSelect records the options of sel and their initial selection: every
// selected option for a multiple select; for a single select the last selected
// one, or the first non-disabled option when none is marked.
func (s *State) addSelect(sel *dom.Node) {
	opts := selectOptions(sel)
	s.selects[sel] = opts
	s.selOrd = append(s.selOrd, sel)
	for _, o := range selectedOptions(sel, opts, nil) {
		s.selCur[o] = true
	}
	for _, o := range opts {
		s.selInit[o] = s.selCur[o]
	}
}

// Choose selects the option opt of the select sel. In a single select opt
// becomes the only selected option; in a multiple select its selection is
// toggled. A disabled option, or an option that does not belong to sel, is
// ignored.
func (s *State) Choose(sel, opt *dom.Node) {
	if optionDisabled(opt) {
		return
	}
	found := false
	for _, o := range s.selects[sel] {
		if o == opt {
			found = true
			break
		}
	}
	if !found {
		return
	}
	if _, multiple := sel.Attr["multiple"]; multiple {
		s.selCur[opt] = !s.selCur[opt]
		SetOptionSelected(opt, s.selCur[opt])
		return
	}
	for _, o := range s.selects[sel] {
		s.selCur[o] = false
	}
	s.selCur[opt] = true
	SetOptionSelected(opt, true)
}

// Options returns the options of sel in document order, including those inside
// an optgroup. A node that is not a select of the document has none.
func (s *State) Options(sel *dom.Node) []*dom.Node { return s.selects[sel] }

// OptionDisabled reports whether the option o is disabled, by its own disabled
// attribute or through a disabled optgroup.
func OptionDisabled(o *dom.Node) bool { return optionDisabled(o) }

// Selected returns the currently selected options of sel in document order.
func (s *State) Selected(sel *dom.Node) []*dom.Node {
	var out []*dom.Node
	for _, o := range s.selects[sel] {
		if s.selCur[o] {
			out = append(out, o)
		}
	}
	return out
}

// Checked reports whether the checkbox or radio n is checked. Any other node
// is not.
func (s *State) Checked(n *dom.Node) bool { return s.cur[n] }

// Click toggles a checkbox, or selects a radio and clears the rest of its
// group. Nodes that are not a checkbox or radio of the document are ignored.
func (s *State) Click(n *dom.Node) {
	if _, ok := s.cur[n]; !ok {
		return
	}
	if inputType(n) == "checkbox" {
		s.SetChecked(n, !s.cur[n])
		return
	}
	s.SetChecked(n, true)
}

// SetChecked sets a control's live checkedness, applying radio exclusivity.
func (s *State) SetChecked(n *dom.Node, checked bool) {
	if checked {
		for _, o := range s.members[n] {
			s.cur[o] = false
			unchecked := false
			o.FormChecked = &unchecked
		}
	}
	s.cur[n] = checked
	n.FormChecked = &checked
}

// Edits returns the controls whose state differs from the initial one, with
// their current state in Checked. For a select whose selection changed, every
// one of its options is listed in Selected, because Build treats a select with
// any registered option as fully described by the map.
func (s *State) Edits() *Edits {
	e := &Edits{Checked: map[*dom.Node]bool{}, Selected: map[*dom.Node]bool{}}
	for _, sel := range s.selOrd {
		changed := false
		for _, o := range s.selects[sel] {
			if s.selCur[o] != s.selInit[o] {
				changed = true
				break
			}
		}
		if changed {
			for _, o := range s.selects[sel] {
				e.Selected[o] = s.selCur[o]
			}
		}
	}
	for _, n := range s.order {
		if s.cur[n] != s.init[n] {
			e.Checked[n] = s.cur[n]
		}
	}
	return e
}

// Disabled reports whether the control n is disabled, by its own disabled
// attribute or through a disabled fieldset.
func Disabled(n *dom.Node) bool {
	_, ok := n.Attr["disabled"]
	return ok || inDisabledFieldset(n)
}
