package css

import "github.com/kujirahand/asagao-browser/internal/dom"

// computeProjections records, for every shadow host under start, the
// shadow tree's children as the host's box-tree children, and for every
// <slot> in a shadow tree the host's light children assigned to it
// (Issue #198). A slot with no assigned node is not registered, so its
// fallback content renders as ordinary children.
func (c *Computed) computeProjections(start *dom.Node) {
	var visit func(n *dom.Node)
	visit = func(n *dom.Node) {
		for _, ch := range n.Children {
			visit(ch)
		}
		if n.ShadowRoot != nil {
			c.projectHost(n)
			for _, ch := range n.ShadowRoot.Children {
				visit(ch)
			}
		}
	}
	visit(start)
}

func (c *Computed) projectHost(host *dom.Node) {
	if c.projected == nil {
		c.projected = map[*dom.Node][]*dom.Node{}
	}
	c.projected[host] = host.ShadowRoot.Children
	// A manual-assignment root projects each slot's slot.assign() list,
	// in list order, keeping only the host's current children (Issue
	// #956).
	if host.ShadowRoot.SlotAssignment == "manual" {
		var manual func(n *dom.Node)
		manual = func(n *dom.Node) {
			if !n.IsText() && !n.IsComment() && n.Tag == "slot" {
				var nodes []*dom.Node
				for _, l := range n.ManualAssigned {
					if l.Parent == host {
						nodes = append(nodes, l)
					}
				}
				if len(nodes) > 0 {
					c.projected[n] = nodes
				}
			}
			for _, ch := range n.Children {
				manual(ch)
			}
		}
		for _, ch := range host.ShadowRoot.Children {
			manual(ch)
		}
		return
	}
	// A light child goes to the first slot in tree order whose name it
	// matches; later slots with the same name get nothing and render
	// their fallback content.
	used := map[*dom.Node]bool{}
	var assign func(n *dom.Node)
	assign = func(n *dom.Node) {
		if !n.IsText() && !n.IsComment() && n.Tag == "slot" {
			name := n.Attr["name"]
			var nodes []*dom.Node
			for _, l := range host.Children {
				if l.IsComment() || used[l] {
					continue
				}
				ln := ""
				if !l.IsText() {
					ln = l.Attr["slot"]
				}
				if ln == name {
					nodes = append(nodes, l)
					used[l] = true
				}
			}
			if len(nodes) > 0 {
				c.projected[n] = nodes
			}
		}
		for _, ch := range n.Children {
			assign(ch)
		}
	}
	for _, ch := range host.ShadowRoot.Children {
		assign(ch)
	}
}
