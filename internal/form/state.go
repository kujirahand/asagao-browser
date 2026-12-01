package form

import "github.com/kujirahand/html2pdf-go/internal/dom"

// State holds the checked state of the checkboxes and radio buttons of one
// document, independent of any viewer. It starts from the checked attributes
// and changes as the user clicks.
type State struct {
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
		case "input":
			typ := inputType(n)
			if typ != "checkbox" && typ != "radio" {
				break
			}
			_, checked := n.Attr["checked"]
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
		s.cur[n] = !s.cur[n]
		return
	}
	for _, o := range s.members[n] {
		s.cur[o] = false
	}
	s.cur[n] = true
}

// Edits returns the controls whose state differs from the initial one, with
// their current state in Checked.
func (s *State) Edits() *Edits {
	e := &Edits{Checked: map[*dom.Node]bool{}}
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
