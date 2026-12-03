package browser

import (
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

func parseDoc(t *testing.T, src string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func findNode(n *dom.Node, pred func(*dom.Node) bool) *dom.Node {
	if n == nil {
		return nil
	}
	if !n.IsText() && pred(n) {
		return n
	}
	for _, c := range n.Children {
		if r := findNode(c, pred); r != nil {
			return r
		}
	}
	return nil
}

func submitBtn(t *testing.T, doc *dom.Document) *dom.Node {
	t.Helper()
	b := findNode(doc.Body, func(n *dom.Node) bool { return form.IsSubmitButton(n) })
	if b == nil {
		t.Fatal("no submit button")
	}
	return b
}

func TestSubmitRequestPOST(t *testing.T) {
	doc := parseDoc(t, `<html><body><form method="post" action="/login">
<input type="text" name="user" value="alice">
<input type="submit" name="go" value="Log in"></form></body></html>`)
	req, err := SubmitRequest(doc, "https://example.com/app/", submitBtn(t, doc), nil, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != "POST" || req.URL != "https://example.com/login" {
		t.Errorf("req = %+v", req)
	}
	if string(req.Body) != "user=alice&go=Log+in" {
		t.Errorf("body = %q", req.Body)
	}
	if req.ContentType != "application/x-www-form-urlencoded" {
		t.Errorf("contentType = %q", req.ContentType)
	}
}

func TestSubmitRequestGET(t *testing.T) {
	doc := parseDoc(t, `<html><body><form action="/search">
<input type="text" name="q" value="go lang">
<button type="submit">Go</button></form></body></html>`)
	req, err := SubmitRequest(doc, "https://example.com/", submitBtn(t, doc), nil, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != "" || req.URL != "https://example.com/search?q=go+lang" {
		t.Errorf("req = %+v", req)
	}
}

func TestSubmitRequestRefusals(t *testing.T) {
	cases := []struct {
		name, html, loc string
	}{
		{"non-http target", `<form method="post" action="ftp://example.com/x"><input type="submit"></form>`, "https://example.com/"},
		{"dialog", `<form method="dialog"><input type="submit"></form>`, "https://example.com/"},
		{"javascript target", `<form action="javascript:alert(1)"><input type="submit"></form>`, "https://example.com/"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := parseDoc(t, "<html><body>"+c.html+"</body></html>")
			if _, err := SubmitRequest(doc, c.loc, submitBtn(t, doc), nil, image.Point{}); !errors.Is(err, ErrUnsupportedSubmit) {
				t.Errorf("err = %v, want ErrUnsupportedSubmit", err)
			}
		})
	}
}

func TestSubmitRequestNotAButtonAndNoForm(t *testing.T) {
	doc := parseDoc(t, `<html><body><form><input type="text" name="a"></form><input type="submit"></body></html>`)
	text := findNode(doc.Body, func(n *dom.Node) bool { return n.Tag == "input" && n.Attr["type"] == "text" })
	if _, err := SubmitRequest(doc, "https://example.com/", text, nil, image.Point{}); !errors.Is(err, ErrUnsupportedSubmit) {
		t.Errorf("text input: err = %v, want ErrUnsupportedSubmit", err)
	}
	orphan := findNode(doc.Body, func(n *dom.Node) bool {
		return n.Tag == "input" && n.Attr["type"] == "submit"
	})
	if _, err := SubmitRequest(doc, "https://example.com/", orphan, nil, image.Point{}); !errors.Is(err, ErrUnsupportedSubmit) {
		t.Errorf("orphan submit: err = %v, want ErrUnsupportedSubmit", err)
	}
}

func TestSubmitRequestImageClick(t *testing.T) {
	doc := parseDoc(t, `<html><body><form action="/go"><input type="image" name="pin"></form></body></html>`)
	req, err := SubmitRequest(doc, "https://example.com/", submitBtn(t, doc), nil, image.Pt(7, 3))
	if err != nil {
		t.Fatal(err)
	}
	if req.URL != "https://example.com/go?pin.x=7&pin.y=3" {
		t.Errorf("url = %q", req.URL)
	}
}

func TestSubmitRequestLiveDOMValue(t *testing.T) {
	// A value written the way page scripts write it (the node's live
	// form value) must be what gets submitted: the DOM is the single
	// source of truth (Issue #287, PR2 investigation).
	doc := parseDoc(t, `<html><body><form method="post" action="/login">
<input type="text" name="user" value="">
<input type="submit"></form></body></html>`)
	in := findNode(doc.Body, func(n *dom.Node) bool { return n.Attr["name"] == "user" })
	v := "written-by-script"
	in.FormValue = &v
	req, err := SubmitRequest(doc, "https://example.com/", submitBtn(t, doc), nil, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if string(req.Body) != "user=written-by-script" {
		t.Errorf("body = %q", req.Body)
	}
}
