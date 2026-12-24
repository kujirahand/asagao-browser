//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #173: insertAdjacentHTML inserts a parsed fragment at the
// four positions, in document order, with the parent as the parsing
// context for beforebegin/afterend.
func TestInsertAdjacentHTMLPositions(t *testing.T) {
	doc, got := runHTML(t,
		`<html><body><div id="host"><p id="a">A</p><p id="b">B</p></div></body></html>`,
		`var host = document.getElementById("host");
		 var a = document.getElementById("a"), b = document.getElementById("b");
		 host.insertAdjacentHTML("AfterBegin", "<p>F</p>");
		 b.insertAdjacentHTML("beforebegin", "<p>M</p>");
		 a.insertAdjacentHTML("afterend", "<p>PA</p>");
		 host.insertAdjacentHTML("beforeend", "<p>Z</p>");
		 console.log(host.textContent);`)
	if want := "log: FAPAMBZ"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	host := find(doc.Body, "host")
	if len(host.Children) != 6 {
		t.Fatalf("host children = %d, want 6", len(host.Children))
	}
	for _, c := range host.Children {
		if c.Parent != host {
			t.Errorf("inserted child %q has wrong parent", c.Text)
		}
	}
}

func TestInsertAdjacentHTMLInvalidPosition(t *testing.T) {
	_, got := runHTML(t,
		`<html><body><div id="d"></div></body></html>`,
		`var d = document.getElementById("d");
		 try { d.insertAdjacentHTML("sideways", "<p>x</p>"); console.log("no throw"); }
		 catch (e) { console.log("caught"); }
		 try { document.documentElement.insertAdjacentHTML("bogus", "<p>x</p>"); console.log("no throw 2"); }
		 catch (e) { console.log("caught 2"); }
		 // beforebegin on the document element (whose parent is the
		 // Document) throws NoModificationAllowedError per the DOM
		 // Parsing spec; WPT insert-adjacent-parent-errors.html
		 // requires it (Issue #907). This expectation previously
		 // asserted the call did not throw, which contradicted both.
		 try { document.documentElement.insertAdjacentHTML("beforebegin", "<p>x</p>"); console.log("no throw 3"); }
		 catch (e) { console.log(e.name); }`)
	for _, frag := range []string{"log: caught", "log: caught 2", "log: NoModificationAllowedError"} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if strings.Contains(got, "no throw") {
		t.Errorf("invalid position did not throw: %s", got)
	}
}

// Scripts in an insertAdjacentHTML fragment never run (unlike
// innerHTML), but its styles register and its elements land in the
// tree.
func TestInsertAdjacentHTMLScriptNotRun(t *testing.T) {
	doc, got := runHTML(t,
		`<html><body><div id="d"></div></body></html>`,
		`document.getElementById("d").insertAdjacentHTML("beforeend",
			"<style>.zz { color: red; }</style><script>console.log('fragment ran');</" + "script><p id='ins'>x</p>");`)
	if strings.Contains(got, "fragment ran") {
		t.Errorf("fragment script ran: %s", got)
	}
	found := false
	for _, sh := range doc.Sheets {
		if strings.Contains(sh.Text, ".zz") {
			found = true
		}
	}
	if !found {
		t.Errorf("fragment style not registered in doc.Sheets: %+v", doc.Sheets)
	}
	if find(doc.Body, "ins") == nil {
		t.Error("inserted element not in the tree")
	}
}

// The fragment is parsed in the context the position implies: a
// row inserted into a table gains its tbody wrapper.
func TestInsertAdjacentHTMLTableContext(t *testing.T) {
	doc, _ := runHTML(t,
		`<html><body><table id="t"></table></body></html>`,
		`document.getElementById("t").insertAdjacentHTML("beforeend", "<tr><td>cell</td></tr>");`)
	tbl := find(doc.Body, "t")
	if len(tbl.Children) != 1 || tbl.Children[0].Tag != "tbody" {
		t.Fatalf("table children = %+v, want a tbody", tbl.Children)
	}
	td := tbl.Children[0].Children[0].Children[0]
	if td.Tag != "td" || td.Children[0].Text != "cell" {
		t.Errorf("cell = %q %q, want td/cell", td.Tag, td.Children[0].Text)
	}
}

// Issue #173: insertAdjacentElement moves an element to the four
// positions, returns it, returns null when there is no parent to
// insert next to, and throws for bad positions, non-elements and
// cycles. Inserting next to the document element throws
// HierarchyRequestError instead of returning null: its parent is
// the document, and an element cannot be inserted into a document
// that already has one (Issue #866, per the DOM spec and WPT
// insert-adjacent.html).
func TestInsertAdjacentElement(t *testing.T) {
	_, got := runHTML(t,
		`<html><body><div id="host"><p id="a">A</p><p id="b">B</p></div><p id="m">M</p></body></html>`,
		`var host = document.getElementById("host");
		 var a = document.getElementById("a"), b = document.getElementById("b");
		 var m = document.getElementById("m");
		 var ret = b.insertAdjacentElement("beforebegin", m);
		 console.log("ret", ret === m, host.textContent);
		 ret = a.insertAdjacentElement("afterend", b);
		 console.log("moved", ret === b, host.textContent);
		 try { document.documentElement.insertAdjacentElement("beforebegin", m); console.log("root no throw"); }
		 catch (e) { console.log("root throws", e.name); }
		 var x = document.getElementById("a");
		 x.insertAdjacentElement("afterend", document.getElementById("b"));
		 host.insertAdjacentElement("afterbegin", x);
		 console.log("selfref noop", host.textContent);
		 try { host.insertAdjacentElement("beforeend", host); console.log("no throw cycle"); }
		 catch (e) { console.log("caught cycle"); }
		 try { host.insertAdjacentElement("up", m); console.log("no throw pos"); }
		 catch (e) { console.log("caught pos"); }
		 try { host.insertAdjacentElement("beforeend", {}); console.log("no throw arg"); }
		 catch (e) { console.log("caught arg"); }`)
	for _, frag := range []string{
		"log: ret true AMB", "log: moved true ABM", "log: root throws HierarchyRequestError",
		"log: selfref noop ABM",
		"log: caught cycle", "log: caught pos", "log: caught arg",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if strings.Contains(got, "no throw") {
		t.Errorf("expected throws missing: %s", got)
	}
}
