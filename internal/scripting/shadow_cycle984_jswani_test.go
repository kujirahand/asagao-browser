//go:build asagao_js

package scripting

import "testing"

// TestShadowCycleRejectedByEveryInsertion checks that no insertion
// method can put a shadow host (or an ancestor of it) inside its own
// shadow tree: each throws HierarchyRequestError and leaves the tree
// as it was (Issue #984).
func TestShadowCycleRejectedByEveryInsertion(t *testing.T) {
	cases := []struct{ name, code string }{
		{"appendChild to root", `sr.appendChild(host)`},
		{"appendChild to descendant", `inner.appendChild(host)`},
		{"ancestor of host", `inner.appendChild(outer)`},
		{"nested shadow tree", `inner.attachShadow({mode: 'open'}).appendChild(host)`},
		{"insertBefore", `sr.insertBefore(host, inner)`},
		{"replaceChild", `sr.replaceChild(host, inner)`},
		{"append", `sr.append(host)`},
		{"append several", `sr.append('x', host)`},
		{"prepend", `sr.prepend(host)`},
		{"replaceChildren", `sr.replaceChildren(host)`},
		{"before", `inner.before(host)`},
		{"after", `inner.after(host)`},
		{"replaceWith", `inner.replaceWith(host)`},
		{"insertAdjacentElement beforebegin", `inner.insertAdjacentElement('beforebegin', host)`},
		{"insertAdjacentElement afterbegin", `inner.insertAdjacentElement('afterbegin', host)`},
		{"insertAdjacentElement beforeend", `inner.insertAdjacentElement('beforeend', host)`},
		{"insertAdjacentElement afterend", `inner.insertAdjacentElement('afterend', host)`},
		{"Range.insertNode", `var r = document.createRange(); r.setStart(inner, 0); r.insertNode(host)`},
		{"Range.insertNode light ancestor", `var r = document.createRange(); r.setStart(host, 0); r.insertNode(outer)`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := runCustomElements(t, `<p>x</p>`, `
				var outer = document.createElement('section');
				var host = document.createElement('div');
				var inner = document.createElement('p');
				document.body.appendChild(outer);
				outer.appendChild(host);
				var sr = host.attachShadow({mode: 'open'});
				sr.appendChild(inner);
				try { `+c.code+`; console.log('no throw'); }
				catch (e) { console.log(e.name, e instanceof DOMException); }
				console.log(host.parentNode === outer, host.isConnected,
					sr.childNodes.length, sr.firstChild === inner, inner.childNodes.length);
			`)
			checkCE(t, got,
				"log: HierarchyRequestError true",
				"log: true true 1 true 0")
		})
	}
}
