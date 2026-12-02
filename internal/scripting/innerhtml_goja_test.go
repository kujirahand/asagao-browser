//go:build asagao_js

package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

func runHTML(t *testing.T, docHTML, src string) (*dom.Document, string) {
	t.Helper()
	doc := parseDoc(t, docHTML)
	log, out := collectLog()
	New().Run(doc, []Script{{Name: "t", Source: src}}, log)
	return doc, strings.Join(*out, "|")
}

func TestInnerHTMLGetter(t *testing.T) {
	_, got := runHTML(t,
		`<html><body><div id="d"><p class="x">one</p><br><img src="a.png"></div></body></html>`,
		`console.log(document.getElementById("d").innerHTML);`)
	if want := `log: <p class="x">one</p><br><img src="a.png">`; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestInnerHTMLGetterEscapes(t *testing.T) {
	// Text is escaped; a script inserted at runtime (a tree node,
	// unlike parse-time scripts) serializes its text raw.
	_, got := runHTML(t,
		`<html><body><div id="d">a &lt; b &amp; c</div><div id="e"></div></body></html>`,
		`console.log(document.getElementById("d").innerHTML);
		 var e = document.getElementById("e");
		 e.innerHTML = "<script>var s = 'x < y';</" + "script>";
		 console.log(e.innerHTML.indexOf("x < y") >= 0);`)
	if want := `log: a &lt; b &amp; c|log: true`; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestInnerHTMLSetter(t *testing.T) {
	doc, got := runHTML(t,
		`<html><body><div id="d"><p id="old">old</p></div></body></html>`,
		`var d = document.getElementById("d");
		 d.innerHTML = "<span id='new'>new <b>bold</b></span>";
		 console.log(d.textContent, document.getElementById("new") !== null,
			document.getElementById("old") === null);`)
	if want := "log: new bold true true"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	d := find(doc.Body, "d")
	if len(d.Children) != 1 || d.Children[0].Tag != "span" || d.Children[0].Parent != d {
		t.Errorf("children = %+v", d.Children)
	}
	if old := find(doc.Body, "old"); old != nil {
		t.Error("old node still in the tree")
	}
}

func TestInnerHTMLSetterRunsScriptsAndStyles(t *testing.T) {
	doc, got := runHTML(t,
		`<html><body><div id="d"></div></body></html>`,
		`document.getElementById("d").innerHTML =
			"<style>.zz { color: red; }</style><script>console.log('inserted ran');</" + "script><p class='zz'>x</p>";`)
	if want := "log: inserted ran"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	found := false
	for _, sh := range doc.Sheets {
		if strings.Contains(sh.Text, ".zz") {
			found = true
		}
	}
	if !found {
		t.Errorf("inserted style not registered in doc.Sheets: %+v", doc.Sheets)
	}
}

func TestInnerHTMLSetterTableContext(t *testing.T) {
	doc, _ := runHTML(t,
		`<html><body><table id="t"></table></body></html>`,
		`document.getElementById("t").innerHTML = "<tr><td>cell</td></tr>";`)
	tbl := find(doc.Body, "t")
	if len(tbl.Children) != 1 || tbl.Children[0].Tag != "tbody" {
		t.Fatalf("table children = %+v, want a tbody", tbl.Children)
	}
	td := tbl.Children[0].Children[0].Children[0]
	if td.Tag != "td" || td.Children[0].Text != "cell" {
		t.Errorf("cell = %+v", td)
	}
}

func TestInnerHTMLEmptyClears(t *testing.T) {
	doc, _ := runHTML(t,
		`<html><body><div id="d"><p>x</p></div></body></html>`,
		`document.getElementById("d").innerHTML = "";`)
	d := find(doc.Body, "d")
	if len(d.Children) != 0 {
		t.Errorf("children = %+v, want none", d.Children)
	}
}
