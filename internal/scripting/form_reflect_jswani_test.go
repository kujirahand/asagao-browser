//go:build asagao_js

package scripting

import (
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

const reflectPage = `<form id="f"><input name="a" value="1"><button id="b" type="submit">Go</button></form><div id="d"></div>`

// newReflectSession runs scripts on reflectPage; the returned func reports
// the forms handed to the host by submit().
func newReflectSession(t *testing.T) (*jswaniSession, func() []*dom.Node) {
	t.Helper()
	s := startSession(parseDoc(t, reflectPage), nil, nil, nil, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(s.close)
	var mu sync.Mutex
	var forms []*dom.Node
	s.setOnSubmitForm(func(f, _ *dom.Node) {
		mu.Lock()
		forms = append(forms, f)
		mu.Unlock()
	})
	return s, func() []*dom.Node {
		mu.Lock()
		defer mu.Unlock()
		return append([]*dom.Node(nil), forms...)
	}
}

func evalStr(t *testing.T, s *jswaniSession, src string) string {
	t.Helper()
	out, _, err := s.eval(src, "test")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Rakuten Tag Manager (Issue #806) builds its beacon form from properties
// only; they must land in attributes.
func TestFormIDLReflection(t *testing.T) {
	s, _ := newReflectSession(t)
	got := evalStr(t, s, `var f = document.createElement("form");
		var before = [f.method, JSON.stringify(f.action), f.target === "", f.enctype === ""].join();
		f.method = "POST";
		f.target = "grp15if_1";
		f.acceptCharset = "UTF-8";
		f.action = "https://grp15.ias.rakuten.co.jp/gw.js?v=2";
		f.name = "beacon";
		f.enctype = "text/plain";
		f.autocomplete = "off";
		f.noValidate = true;
		[before, f.method, f.target, f.acceptCharset, f.action, f.name, f.enctype, f.autocomplete, f.noValidate,
		 f.getAttribute("method"), f.getAttribute("accept-charset"), f.getAttribute("novalidate") === ""].join("|")`)
	want := `get,"",true,true|post|grp15if_1|UTF-8|https://grp15.ias.rakuten.co.jp/gw.js?v=2|beacon|text/plain|off|true|POST|UTF-8|true`
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if got := evalStr(t, s, `var f2 = document.getElementById("f"); f2.noValidate = true; f2.noValidate = false; String(f2.hasAttribute("novalidate"))`); got != "false" {
		t.Errorf("noValidate=false left attribute: %q", got)
	}
}

func TestFormActionGetterResolvesAgainstDocument(t *testing.T) {
	s, _ := newReflectSession(t)
	s.b.resolveHref = func(raw string) string { return "https://example.test/dir/" + raw }
	got := evalStr(t, s, `var f = document.getElementById("f"); f.action = "go"; f.action + "|" + f.getAttribute("action")`)
	if got != "https://example.test/dir/go|go" {
		t.Errorf("got %q", got)
	}
}

// form.submit() hands the host a form whose attributes keep the POST
// method, the action URL and the iframe target.
func TestFormSubmitKeepsReflectedSettings(t *testing.T) {
	s, submitted := newReflectSession(t)
	evalStr(t, s, `var f = document.createElement("form");
		f.method = "POST"; f.target = "grp15if_1"; f.acceptCharset = "UTF-8";
		f.action = "https://grp15.ias.rakuten.co.jp/gw.js?v=2";
		var i = document.createElement("input"); i.type = "hidden"; i.name = "service"; i.value = "ichiba";
		f.appendChild(i);
		document.body.appendChild(f);
		f.submit();`)
	forms := submitted()
	if len(forms) != 1 {
		t.Fatalf("submissions = %d, want 1", len(forms))
	}
	f := forms[0]
	if f.Attr["target"] != "grp15if_1" {
		t.Errorf("target = %q", f.Attr["target"])
	}
	sub, err := form.Build(s.doc, "https://www.rakuten.co.jp/", f, nil, &form.Edits{})
	if err != nil {
		t.Fatal(err)
	}
	if sub.Method != "POST" {
		t.Errorf("method = %q, want POST", sub.Method)
	}
	if sub.URL != "https://grp15.ias.rakuten.co.jp/gw.js?v=2" {
		t.Errorf("url = %q", sub.URL)
	}
	if v, err := url.ParseQuery(string(sub.Body)); err != nil || v.Get("service") != "ichiba" {
		t.Errorf("body = %q (%v)", sub.Body, err)
	}
}

// The full RTM pattern: the iframe is named through its name property
// and the form's target copies it; the host must see the target name so
// the in-page frame guard can drop the beacon submission.
func TestFormSubmitTargetCopiedFromIframeNameProperty(t *testing.T) {
	s, submitted := newReflectSession(t)
	evalStr(t, s, `var a = document.createElement("iframe");
		a.style.display = "none"; a.name = "grp15if_1"; a.id = "grp15if_1";
		document.body.appendChild(a);
		var f = document.createElement("form");
		f.method = "POST"; f.target = a.name; f.action = "https://grp15.ias.rakuten.co.jp/gw.js?v=2";
		document.body.appendChild(f);
		f.submit();
		a.getAttribute("name")`)
	if got := evalStr(t, s, `document.querySelector("iframe").name`); got != "grp15if_1" {
		t.Errorf("iframe.name = %q", got)
	}
	forms := submitted()
	if len(forms) != 1 {
		t.Fatalf("submissions = %d, want 1", len(forms))
	}
	if got := forms[0].Attr["target"]; got != "grp15if_1" {
		t.Errorf("form target attr = %q, want grp15if_1", got)
	}
	if !s.doc.InPageFrameTarget(forms[0].Attr["target"]) {
		t.Error("InPageFrameTarget(form target) = false, want true")
	}
}

func TestSubmitterOverrideReflection(t *testing.T) {
	s, _ := newReflectSession(t)
	s.b.resolveHref = func(raw string) string { return "https://example.test/" + raw }
	got := evalStr(t, s, `var b = document.getElementById("b");
		var before = [b.formMethod, JSON.stringify(b.formAction), b.formTarget === "", b.formNoValidate].join();
		b.formAction = "x"; b.formMethod = "POST"; b.formTarget = "fr"; b.formEnctype = "text/plain"; b.formNoValidate = true;
		var inp = document.createElement("input"); inp.type = "submit"; inp.formMethod = "post"; inp.formTarget = "t2";
		[before, b.formAction, b.formMethod, b.formTarget, b.formEnctype, b.formNoValidate,
		 b.getAttribute("formaction"), b.getAttribute("formtarget"), inp.getAttribute("formmethod"), inp.formTarget].join("|")`)
	want := `get,"",true,false|https://example.test/x|post|fr|text/plain|true|x|fr|post|t2`
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
