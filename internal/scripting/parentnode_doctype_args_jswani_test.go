//go:build asagao_js

package scripting

import "testing"

// Several ParentNode arguments are converted through a temporary
// DocumentFragment, which cannot hold a doctype, so a doctype among
// them is a HierarchyRequestError even on a document that could accept
// it; a lone doctype argument is inserted directly (Issue #990).
func TestParentNodeMultipleArgsRejectDoctype(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		var impl = document.implementation;
		function mkDoc() {
			var d = impl.createDocument(null, '');
			d.appendChild(d.createComment('c'));
			return d;
		}
		function mkDt() { return impl.createDocumentType('html', '', ''); }
		function attempt(target, method, args) {
			try { target[method].apply(target, args); return 'ok'; }
			catch (e) { return e.name; }
		}
		['append', 'prepend', 'replaceChildren'].forEach(function (m) {
			// Orders the document itself would accept.
			var d = mkDoc(), kept = d.firstChild, dt = mkDt(), el = d.createElement('r');
			console.log(m, 'dt,el', attempt(d, m, [dt, el]),
				d.childNodes.length, d.firstChild === kept, d.doctype === null,
				dt.parentNode === null, el.parentNode === null);
			console.log(m, 'comment,dt', attempt(d, m, [d.createComment('n'), dt]), d.childNodes.length);
			// An empty fragment still counts as an argument.
			console.log(m, 'dt,frag', attempt(d, m, [dt, d.createDocumentFragment()]), d.childNodes.length);

			// A lone doctype, and several arguments without one.
			console.log(m, 'dt', attempt(d, m, [dt]), d.doctype === dt);
			var d2 = mkDoc();
			console.log(m, 'comment,el', attempt(d2, m, [d2.createComment('n'), d2.createElement('r')]),
				d2.documentElement !== null);

			// Elements and fragments reject a doctype in any count.
			[document.createElement('div'), document.createDocumentFragment()].forEach(function (p) {
				p.appendChild(document.createElement('i'));
				var b = document.createElement('b');
				console.log(m, attempt(p, m, [b, mkDt()]), attempt(p, m, [mkDt()]),
					p.childNodes.length, b.parentNode === null);
			});
		});
	`)
	var want []string
	for _, m := range []string{"append", "prepend", "replaceChildren"} {
		want = append(want,
			"log: "+m+" dt,el HierarchyRequestError 1 true true true true",
			"log: "+m+" comment,dt HierarchyRequestError 1",
			"log: "+m+" dt,frag HierarchyRequestError 1",
			"log: "+m+" dt ok true",
			"log: "+m+" comment,el ok true",
			"log: "+m+" HierarchyRequestError HierarchyRequestError 1 true",
			"log: "+m+" HierarchyRequestError HierarchyRequestError 1 true")
	}
	checkCE(t, got, want...)
}
