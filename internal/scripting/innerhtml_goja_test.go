//go:build asagao_js

package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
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

// A <style> set on a detached element must not register as a
// document sheet; it registers when the element is inserted.
func TestInnerHTMLDetachedStyleNotRegistered(t *testing.T) {
	doc, _ := runHTML(t,
		`<html><body><p>x</p></body></html>`,
		`var d = document.createElement("div");
		 d.innerHTML = "<style>.det { color: blue; }</style><p>y</p>";`)
	for _, sh := range doc.Sheets {
		if strings.Contains(sh.Text, ".det") {
			t.Errorf("detached style registered: %+v", doc.Sheets)
		}
	}
}

func TestInnerHTMLDetachedStyleRegisteredOnInsert(t *testing.T) {
	doc, _ := runHTML(t,
		`<html><body><p>x</p></body></html>`,
		`var d = document.createElement("div");
		 d.innerHTML = "<style>.det { color: blue; }</style><p>y</p>";
		 document.body.appendChild(d);`)
	found := false
	for _, sh := range doc.Sheets {
		if strings.Contains(sh.Text, ".det") {
			found = true
		}
	}
	if !found {
		t.Errorf("style not registered on insert: %+v", doc.Sheets)
	}
}

// Setting innerHTML on a <style> element itself registers its
// new text as a sheet.
func TestInnerHTMLOnStyleElement(t *testing.T) {
	doc, _ := runHTML(t,
		`<html><body><p>x</p></body></html>`,
		`document.body.innerHTML = "<style id='st'>.a { color: red; }</style><p>y</p>";
		 document.getElementById("st").innerHTML = ".b { color: blue; }";`)
	var texts []string
	for _, sh := range doc.Sheets {
		texts = append(texts, sh.Text)
	}
	joined := strings.Join(texts, " ")
	if !strings.Contains(joined, ".a") || !strings.Contains(joined, ".b") {
		t.Errorf("sheets = %q, want both .a and .b", joined)
	}
}

// noscript content is parsed as elements (scripting is off), so
// its text serializes escaped, not raw.
func TestInnerHTMLNoscriptEscapes(t *testing.T) {
	_, got := runHTML(t,
		`<html><body><div id="d"><noscript>a &amp; b</noscript></div></body></html>`,
		`console.log(document.getElementById("d").innerHTML);`)
	if want := `log: <noscript>a &amp; b</noscript>`; got != want {
		t.Errorf("log = %q, want %q", got, want)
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

// Issue #421: a raw text element's own innerHTML must not escape
// its text (the fragment serializing algorithm decides rawness by
// the text's parent, which for the innerHTML getter is the element
// itself). Templates stored in <script type="text/html"> blocks and
// read back through innerHTML — the pattern Rakuten's R.ui relies
// on — came back as "&lt;div&gt;..." and died in jQuery's Sizzle.
func TestInnerHTMLRawTextElement421(t *testing.T) {
	_, got := runHTML(t,
		`<html><body><script type="text/html" id="tpl"><div class="x">a & b</div></script></body></html>`,
		`var t = document.getElementById("tpl");
		 console.log(t.innerHTML);
		 console.log(t.innerHTML === t.textContent);
		 t.innerHTML = t.innerHTML;
		 console.log(t.innerHTML);`)
	want := `log: <div class="x">a & b</div>|log: true|log: <div class="x">a & b</div>`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Issue #421: raw text elements built with createElement behave
// the same (a parsed <style> is not restored into the tree, so the
// created-element path is the reachable one for style).
func TestInnerHTMLRawTextCreated421(t *testing.T) {
	_, got := runHTML(t,
		`<html><body></body></html>`,
		`["style","xmp","iframe","noembed","noframes"].forEach(function(tag){
		   var e = document.createElement(tag);
		   e.textContent = "x < y & z";
		   console.log(tag + "=" + e.innerHTML);
		 });`)
	want := `log: style=x < y & z|log: xmp=x < y & z|log: iframe=x < y & z|log: noembed=x < y & z|log: noframes=x < y & z`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Issue #421: nesting — text directly under a normal element still
// escapes, a script child's content stays raw, and that script's
// own innerHTML is raw too.
func TestInnerHTMLRawTextNested421(t *testing.T) {
	_, got := runHTML(t,
		`<html><body><div id="d"></div></body></html>`,
		`var d = document.getElementById("d");
		 d.innerHTML = "1 &lt; 2<script type='text/html'><b>x &amp; y</b></scr" + "ipt>";
		 console.log(d.innerHTML);
		 console.log(d.querySelector("script").innerHTML);`)
	want := `log: 1 &lt; 2<script type="text/html"><b>x &amp; y</b></script>|log: <b>x &amp; y</b>`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Issue #421: a comment node created with createComment serializes
// as <!--data--> inside a parent's innerHTML, not as a bogus
// <#comment> element.
func TestInnerHTMLCommentChild421(t *testing.T) {
	_, got := runHTML(t,
		`<html><body><div id="d"><span>x</span></div></body></html>`,
		`var d = document.getElementById("d");
		 d.appendChild(document.createComment("note"));
		 console.log(d.innerHTML);`)
	if want := `log: <span>x</span><!--note-->`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
