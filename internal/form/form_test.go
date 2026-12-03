package form

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"reflect"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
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
	want := "http://example.com/search?q=%E6%97%A5%E6%9C%AC%E8%AA%9E&n=a+b#frag"
	if s.Method != "GET" || s.URL != want || s.Body != nil || s.ContentType != "" {
		t.Errorf("got %+v, want URL %s", s, want)
	}
}

func TestGetDefaultsToBase(t *testing.T) {
	s, err := build(t, `<form><input name="a" value="1"></form>`, "http://example.com/p?x=9#f", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "http://example.com/p?a=1#f" {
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
	doc := parse(t, `<form id=f></form><input id=i form=f><form id=g><input id=j></form>`)
	if got, want := Owner(doc, byID(t, doc, "i")), byID(t, doc, "f"); got != want {
		t.Errorf("form= owner = %v, want #f", got)
	}
	if got, want := Owner(doc, byID(t, doc, "j")), byID(t, doc, "g"); got != want {
		t.Errorf("ancestor owner = %v, want #g", got)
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

func TestTextareaEditNewlinesEncoded(t *testing.T) {
	doc := parse(t, `<form method=post><textarea name=t>old</textarea></form>`)
	edits := &Edits{Value: map[*dom.Node]string{byTag(t, doc, "textarea"): "a\nb\r\nc\rd"}}
	s, err := Build(doc, "http://e.com/", byTag(t, doc, "form"), nil, edits)
	if err != nil {
		t.Fatal(err)
	}
	if string(s.Body) != "t=a%0D%0Ab%0D%0Ac%0D%0Ad" {
		t.Errorf("edited textarea body = %q", s.Body)
	}
}

type mpPart struct {
	name, filename, ctype, body string
}

func readMultipart(t *testing.T, s Submission) []mpPart {
	t.Helper()
	mt, params, err := mime.ParseMediaType(s.ContentType)
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		t.Fatalf("ContentType = %q (%v)", s.ContentType, err)
	}
	r := multipart.NewReader(bytes.NewReader(s.Body), params["boundary"])
	var out []mpPart
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(p)
		out = append(out, mpPart{p.FormName(), p.FileName(), p.Header.Get("Content-Type"), string(b)})
	}
}

const multipartForm = `<form method=post action=/up enctype="multipart/form-data">
<input type=text name=t value="a
b">
<input type=hidden name=h value=secret>
<input type=file id=f name=up>
</form>`

func TestMultipartFields(t *testing.T) {
	s, err := build(t, multipartForm, "http://e.com/", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Method != "POST" || s.URL != "http://e.com/up" {
		t.Errorf("method/url = %s %s", s.Method, s.URL)
	}
	want := []mpPart{
		{"t", "", "", "a\r\nb"},
		{"h", "", "", "secret"},
		{"up", "", "application/octet-stream", ""},
	}
	if got := readMultipart(t, s); !reflect.DeepEqual(got, want) {
		t.Errorf("parts = %q, want %q", got, want)
	}
}

func TestMultipartFileContent(t *testing.T) {
	doc := parse(t, multipartForm)
	edits := &Edits{Files: map[*dom.Node]FileData{
		byID(t, doc, "f"): {Filename: `my "doc".txt`, ContentType: "text/plain", Data: []byte("hello\nworld")},
	}}
	s, err := Build(doc, "http://e.com/", byTag(t, doc, "form"), nil, edits)
	if err != nil {
		t.Fatal(err)
	}
	got := readMultipart(t, s)
	want := mpPart{"up", `my "doc".txt`, "text/plain", "hello\nworld"}
	if len(got) != 3 || got[2] != want {
		t.Errorf("parts = %q", got)
	}

	// A file without a content type is sent as application/octet-stream.
	edits.Files[byID(t, doc, "f")] = FileData{Filename: "a.bin", Data: []byte{0, 1}}
	s, err = Build(doc, "http://e.com/", byTag(t, doc, "form"), nil, edits)
	if err != nil {
		t.Fatal(err)
	}
	got = readMultipart(t, s)
	if want := (mpPart{"up", "a.bin", "application/octet-stream", "\x00\x01"}); got[2] != want {
		t.Errorf("part = %q", got[2])
	}
}

func TestMultipartViaSubmitterEnctype(t *testing.T) {
	s, err := build(t, `<form method=post><input name=a value=1><input type=submit id=s formenctype="multipart/form-data"></form>`, "http://e.com/", "s", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readMultipart(t, s); len(got) != 1 || got[0].name != "a" || got[0].body != "1" {
		t.Errorf("parts = %q", got)
	}
}

func TestMultipartDirname(t *testing.T) {
	s, err := build(t, `<form method=post enctype="multipart/form-data"><input name=q dirname=q.dir value=x></form>`, "http://e.com/", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []mpPart{{"q", "", "", "x"}, {"q.dir", "", "", "ltr"}}
	if got := readMultipart(t, s); !reflect.DeepEqual(got, want) {
		t.Errorf("parts = %q", got)
	}
}

func TestDialog(t *testing.T) {
	_, err := build(t, `<form method=DIALOG></form>`, "http://e.com/", "", nil)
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

func TestImageClick(t *testing.T) {
	doc := parse(t, `<form><input type=image id=im name=pic src=x.png></form>`)
	f, im := byTag(t, doc, "form"), byID(t, doc, "im")
	edits := &Edits{Click: map[*dom.Node]Point{im: {12, 34}}}
	got := Entries(doc, f, im, edits)
	want := []Entry{{"pic.x", "12"}, {"pic.y", "34"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	got = Entries(doc, f, im, &Edits{})
	want = []Entry{{"pic.x", "0"}, {"pic.y", "0"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("no click: got %v want %v", got, want)
	}
}

func TestSelectEdits(t *testing.T) {
	doc := parse(t, `<form>
<select name=a><option id=a1 value=1>1<option id=a2 value=2 selected>2<option id=a3 value=3>3</select>
<select name=m multiple><option id=m1 value=1 selected>1<option id=m2 value=2>2<option id=m3 value=3>3</select>
</form>`)
	f := byTag(t, doc, "form")
	n := func(id string) *dom.Node { return byID(t, doc, id) }
	cases := []struct {
		name string
		sel  map[*dom.Node]bool
		want []Entry
	}{
		{"none", nil, []Entry{{"a", "2"}, {"m", "1"}}},
		{"single change", map[*dom.Node]bool{n("a3"): true}, []Entry{{"a", "3"}, {"m", "1"}}},
		{"multiple change", map[*dom.Node]bool{n("m2"): true, n("m3"): true},
			[]Entry{{"a", "2"}, {"m", "2"}, {"m", "3"}}},
		{"multiple deselect", map[*dom.Node]bool{n("m1"): false}, []Entry{{"a", "2"}}},
		{"single deselect falls back to first", map[*dom.Node]bool{n("a2"): false}, []Entry{{"a", "1"}, {"m", "1"}}},
	}
	for _, c := range cases {
		got := Entries(doc, f, nil, &Edits{Selected: c.sel})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestDatalistExcluded(t *testing.T) {
	got := entries(t, `<input form=f name=outside value=0>
<form id=f><input name=a value=1><datalist id=d><input form=f name=x value=1><option value=o></datalist></form>
<datalist><input form=f name=y value=2></datalist>`, "")
	want := []Entry{{"outside", "0"}, {"a", "1"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestDirname(t *testing.T) {
	got := entries(t, `<form><textarea name=t dirname=t.dir>x</textarea><input name=q dirname=q.dir value=v></form>`, "")
	want := []Entry{{"t", "x"}, {"t.dir", "ltr"}, {"q", "v"}, {"q.dir", "ltr"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	got = entries(t, `<div dir=rtl><form><textarea name=t dirname=t.dir>x</textarea></form></div>`, "")
	want = []Entry{{"t", "x"}, {"t.dir", "rtl"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rtl: got %v want %v", got, want)
	}
}

func TestCharset(t *testing.T) {
	got := entries(t, `<form><input type=hidden name=_charset_><input type=hidden name=_charset_ value=Shift_JIS></form>`, "")
	want := []Entry{{"_charset_", "UTF-8"}, {"_charset_", "Shift_JIS"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestFileInput(t *testing.T) {
	got := entries(t, `<form><input type=file name=up><input type=file><input type=file name=off disabled></form>`, "")
	want := []Entry{{"up", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestRadioGroupSubmitsLastCheckedOnly(t *testing.T) {
	got := entries(t, `<form>
<input type="radio" name="r" value="a" checked>
<input type="radio" name="r" value="b" checked>
<input type="radio" name="s" value="x" checked>
<input type="radio" name="s" value="y">
</form>`, "")
	want := []Entry{{"r", "b"}, {"s", "x"}}
	if len(got) != len(want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entries[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestMultipartContentTypeInjection(t *testing.T) {
	src := `<form method="post" enctype="multipart/form-data" action="/u"><input type="file" id="f" name="f"></form>`
	doc := parse(t, src)
	fnode := byID(t, doc, "f")
	edits := &Edits{Files: map[*dom.Node]FileData{fnode: {Filename: "a.txt", ContentType: "text/plain\r\nX-Injected: yes", Data: []byte("x")}}}
	sub, err := Build(doc, "https://example.com/", byTag(t, doc, "form"), nil, edits)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sub.Body), "X-Injected") {
		t.Errorf("content type injected a header into the body:\n%s", sub.Body)
	}
	parts := readMultipart(t, sub)
	if len(parts) != 1 || parts[0].ctype != "application/octet-stream" {
		t.Errorf("parts = %+v, want the file part downgraded to application/octet-stream", parts)
	}
}

func TestBuildResolvesActionAgainstBaseElement(t *testing.T) {
	src := `<html><head><base href="http://cdn.example.com/app/"></head><body>` +
		`<form action="submit"><input name="a" value="1"></form></body></html>`
	s, err := build(t, src, "http://example.com/dir/page", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "http://cdn.example.com/app/submit?a=1"; s.URL != want {
		t.Errorf("got %s, want %s", s.URL, want)
	}
	// Without an action, the submission goes to the base URL itself.
	src = `<html><head><base href="http://cdn.example.com/app/"></head><body>` +
		`<form><input name="a" value="1"></form></body></html>`
	s, err = build(t, src, "http://example.com/dir/page", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "http://cdn.example.com/app/?a=1"; s.URL != want {
		t.Errorf("no action: got %s, want %s", s.URL, want)
	}
}

func TestBuildIgnoresDangerousBaseHref(t *testing.T) {
	for _, href := range []string{"javascript:alert(1)", "data:text/html,x", "file:///etc/passwd"} {
		src := `<html><head><base href="` + href + `"></head><body>` +
			`<form action="go"><input name="a" value="1"></form></body></html>`
		s, err := build(t, src, "http://example.com/dir/page", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if want := "http://example.com/dir/go?a=1"; s.URL != want {
			t.Errorf("base %q: got %s, want %s", href, s.URL, want)
		}
	}
}
