package form

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

func parse(t *testing.T, src string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func find(n *dom.Node, pred func(*dom.Node) bool) *dom.Node {
	if !n.IsText() && pred(n) {
		return n
	}
	for _, c := range n.Children {
		if f := find(c, pred); f != nil {
			return f
		}
	}
	return nil
}

func byTag(t *testing.T, doc *dom.Document, tag string) *dom.Node {
	t.Helper()
	n := find(doc.Body, func(n *dom.Node) bool { return n.Tag == tag })
	if n == nil {
		t.Fatalf("no <%s>", tag)
	}
	return n
}

func byID(t *testing.T, doc *dom.Document, id string) *dom.Node {
	t.Helper()
	n := find(doc.Body, func(n *dom.Node) bool { return n.Attr["id"] == id })
	if n == nil {
		t.Fatalf("no #%s", id)
	}
	return n
}

func entries(t *testing.T, src string, submitterID string) []Entry {
	t.Helper()
	doc := parse(t, src)
	var sub *dom.Node
	if submitterID != "" {
		sub = byID(t, doc, submitterID)
	}
	return Entries(doc, byTag(t, doc, "form"), sub, nil)
}

func build(t *testing.T, src, base, submitterID string, edits *Edits) (Submission, error) {
	t.Helper()
	doc := parse(t, src)
	var sub *dom.Node
	if submitterID != "" {
		sub = byID(t, doc, submitterID)
	}
	return Build(doc, base, byTag(t, doc, "form"), sub, edits)
}

func TestGetEncodesAndReplacesQuery(t *testing.T) {
	s, err := build(t, `<form action="/search?old=1#frag"><input name="q" value="日本語"><input name="n" value="a b"></form>`,
		"http://example.com/dir/page", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "http://example.com/search?q=%E6%97%A5%E6%9C%AC%E8%AA%9E&n=a+b"
	if s.Method != "GET" || s.URL != want || s.Body != nil || s.ContentType != "" {
		t.Errorf("got %+v, want URL %s", s, want)
	}
}

func TestGetDefaultsToBase(t *testing.T) {
	s, err := build(t, `<form><input name="a" value="1"></form>`, "http://example.com/p?x=9#f", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "http://example.com/p?a=1" {
		t.Errorf("URL = %s", s.URL)
	}
}

func TestPostURLEncoded(t *testing.T) {
	s, err := build(t, `<form method="POST" action="/post"><input name="a b" value="x y*-._~"></form>`, "http://example.com/", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Method != "POST" || s.URL != "http://example.com/post" ||
		s.ContentType != "application/x-www-form-urlencoded" || string(s.Body) != "a+b=x+y*-._%7E" {
		t.Errorf("got %+v body %q", s, s.Body)
	}
}

func TestCheckboxRadio(t *testing.T) {
	got := entries(t, `<form>
<input type=checkbox name=a value=1>
<input type=checkbox name=b value=2 checked>
<input type=checkbox name=c checked>
<input type=radio name=r value=x>
<input type=radio name=r value=y checked>
<input type=radio name=r value=z>
</form>`, "")
	want := []Entry{{"b", "2"}, {"c", "on"}, {"r", "y"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestSelect(t *testing.T) {
	got := entries(t, `<form>
<select name=a><option value=1>one<option value=2 selected>two</select>
<select name=b><option value=p>P<option value=q>Q</select>
<select name=c multiple><option value=1 selected>1<option value=2>2<option value=3 selected>3</select>
<select name=d><option> Hello   World </option></select>
<select name=e multiple><option value=1>1</select>
</form>`, "")
	want := []Entry{{"a", "2"}, {"b", "p"}, {"c", "1"}, {"c", "3"}, {"d", "Hello World"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestDisabled(t *testing.T) {
	got := entries(t, `<form>
<input name=a value=1 disabled>
<fieldset disabled>
  <legend>L <input name=inleg value=L></legend>
  <input name=b value=2>
  <legend><input name=second value=S></legend>
  <fieldset><input name=nested value=N></fieldset>
</fieldset>
<input name=ok value=ok>
</form>`, "")
	want := []Entry{{"inleg", "L"}, {"ok", "ok"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestFormAttribute(t *testing.T) {
	got := entries(t, `<input name=before form=f value=1>
<form id=f><input name=in value=2></form>
<input name=after form=f value=3>
<input name=other form=nosuch value=4>
<form id=g><input name=elsewhere form=f value=5></form>`, "")
	want := []Entry{{"before", "1"}, {"in", "2"}, {"after", "3"}, {"elsewhere", "5"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	doc := parse(t, `<form id=f></form><input id=i form=f><form><input id=j></form>`)
	if Owner(doc, byID(t, doc, "i")) != byID(t, doc, "f") {
		t.Error("form= owner not found")
	}
	if Owner(doc, byID(t, doc, "j")) != byTag(t, doc, "form") && Owner(doc, byID(t, doc, "j")) == nil {
		t.Error("ancestor owner not found")
	}
}

func TestSubmitters(t *testing.T) {
	src := `<form>
<input name=a value=1>
<input type=submit id=s1 name=go value=One>
<button id=s2 name=go value=Two>Two</button>
<input type=button id=b1 name=btn value=B>
<button type=button id=b2 name=btn2 value=B2>x</button>
<input type=reset name=rs value=R>
<input type=image id=im name=pic src=x.png>
</form>`
	cases := []struct {
		sub  string
		want []Entry
	}{
		{"", []Entry{{"a", "1"}}},
		{"s1", []Entry{{"a", "1"}, {"go", "One"}}},
		{"s2", []Entry{{"a", "1"}, {"go", "Two"}}},
		{"b1", []Entry{{"a", "1"}}},
		{"b2", []Entry{{"a", "1"}}},
		{"im", []Entry{{"a", "1"}, {"pic.x", "0"}, {"pic.y", "0"}}},
	}
	for _, c := range cases {
		if got := entries(t, src, c.sub); !reflect.DeepEqual(got, c.want) {
			t.Errorf("submitter %q: got %v want %v", c.sub, got, c.want)
		}
	}
	got := entries(t, `<form><input type=image id=im></form>`, "im")
	if want := []Entry{{"x", "0"}, {"y", "0"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("nameless image: got %v", got)
	}
}

func TestPlainAndNewlines(t *testing.T) {
	src := `<form method=post enctype="text/plain"><input name=a value="1"><textarea name=t>x
y</textarea></form>`
	s, err := build(t, src, "http://e.com/", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.ContentType != "text/plain" || string(s.Body) != "a=1\r\nt=x\r\ny\r\n" {
		t.Errorf("got %q %q", s.ContentType, s.Body)
	}
	s, err = build(t, `<form method=post><textarea name=t>
x
y</textarea></form>`, "http://e.com/", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(s.Body) != "t=x%0D%0Ay" {
		t.Errorf("urlencoded textarea: %q", s.Body)
	}
}

func TestMultipartAndDialog(t *testing.T) {
	_, err := build(t, `<form method=post enctype="multipart/form-data"></form>`, "http://e.com/", "", nil)
	if !errors.Is(err, ErrMultipart) {
		t.Errorf("err = %v", err)
	}
	_, err = build(t, `<form method=DIALOG></form>`, "http://e.com/", "", nil)
	if !errors.Is(err, ErrDialog) {
		t.Errorf("err = %v", err)
	}
}

func TestLoginForm(t *testing.T) {
	got := entries(t, `<form method=post action=/login>
<input type=hidden name=token value="t0k&n">
<input type=text name=user value=alice>
<input type=password name=pass value=secret>
<input type=submit id=go name=login value=Login>
</form>`, "go")
	want := []Entry{{"token", "t0k&n"}, {"user", "alice"}, {"pass", "secret"}, {"login", "Login"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestEdits(t *testing.T) {
	doc := parse(t, `<form><input id=u name=u value=old><input id=c1 type=checkbox name=c1 checked><input id=c2 type=checkbox name=c2><textarea id=t name=t>doc</textarea></form>`)
	f := byTag(t, doc, "form")
	edits := &Edits{
		Value:   map[*dom.Node]string{byID(t, doc, "u"): "new", byID(t, doc, "t"): "edited"},
		Checked: map[*dom.Node]bool{byID(t, doc, "c1"): false, byID(t, doc, "c2"): true},
	}
	got := Entries(doc, f, nil, edits)
	want := []Entry{{"u", "new"}, {"c2", "on"}, {"t", "edited"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	got = Entries(doc, f, nil, nil)
	want = []Entry{{"u", "old"}, {"c1", "on"}, {"t", "doc"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nil edits: got %v want %v", got, want)
	}
}

func TestSubmitterOverrides(t *testing.T) {
	src := `<form method=get action="/a" enctype="text/plain"><input name=q value=1>
<button id=s formaction="/b" formmethod="post" formenctype="application/x-www-form-urlencoded" name=k value=v>Go</button></form>`
	s, err := build(t, src, "http://e.com/", "s", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Method != "POST" || s.URL != "http://e.com/b" || s.ContentType != "application/x-www-form-urlencoded" ||
		string(s.Body) != "q=1&k=v" {
		t.Errorf("got %+v body %q", s, s.Body)
	}
	s, err = build(t, src, "http://e.com/", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Method != "GET" || s.URL != "http://e.com/a?q=1" {
		t.Errorf("implicit: got %+v", s)
	}
}
