// Package browser holds the navigation and form-submission machinery
// shared by the GUI viewer and the headless driver (Issue #287): building
// a form submission into a netload.Request, loading pages, waiting for
// scripts to settle, and the headless Tab that the driver operates.
package browser

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// BookmarksLoc is the location string of the internal bookmarks
// management page (Issue #238). The viewer owns the page itself; this
// package only needs the name so a submission from that page back to
// itself can be recognised.
const BookmarksLoc = "asagao:bookmarks"

// IsBookmarksLoc reports whether loc names the internal bookmarks page,
// with or without a query.
func IsBookmarksLoc(loc string) bool {
	return loc == BookmarksLoc || strings.HasPrefix(loc, BookmarksLoc+"?")
}

// ErrUnsupportedSubmit is a submission that cannot be sent: a target
// that is not http(s), method=dialog, a button that is not a submit
// button, and so on.
var ErrUnsupportedSubmit = errors.New("unsupported submission")

// SubmitRequest builds the netload.Request for clicking the submit
// button btn in the document doc, whose location is loc. edits carries
// the host's changed control values; a nil edits means the document's
// own live values are used (the page scripts' value writes live on the
// DOM nodes, so they are picked up either way). click is the click
// position for an input type=image submitter, relative to the control's
// top-left corner, in points.
//
// A submission that cannot be sent returns an error wrapping
// ErrUnsupportedSubmit.
func SubmitRequest(doc *dom.Document, loc string, btn *dom.Node, edits *form.Edits, click image.Point) (netload.Request, error) {
	if !form.IsSubmitButton(btn) || form.Disabled(btn) {
		return netload.Request{}, fmt.Errorf("%w: not a submit button", ErrUnsupportedSubmit)
	}
	f := form.Owner(doc, btn)
	if f == nil {
		return netload.Request{}, fmt.Errorf("%w: button has no form", ErrUnsupportedSubmit)
	}
	if edits == nil {
		edits = &form.Edits{}
	}
	if btn.Tag == "input" && strings.EqualFold(strings.TrimSpace(btn.Attr["type"]), "image") {
		cp := *edits
		cp.Click = map[*dom.Node]form.Point{btn: {X: click.X, Y: click.Y}}
		edits = &cp
	}
	return submitBuild(doc, loc, f, btn, edits)
}

// SubmitForm builds the request for submitting the form f without a
// submitter (element.submit(), implicit submission with no default
// button). The same refusals as SubmitRequest apply.
func SubmitForm(doc *dom.Document, loc string, f *dom.Node) (netload.Request, error) {
	return submitForm(doc, loc, f, &form.Edits{})
}

// SubmitFormEdits is SubmitForm with the viewer's unsaved edits applied
// (implicit submission by pressing Enter in a text field).
func SubmitFormEdits(doc *dom.Document, loc string, f *dom.Node, edits *form.Edits) (netload.Request, error) {
	return submitForm(doc, loc, f, edits)
}

// submitForm is SubmitForm with explicit edits (the Tab passes the
// file data chosen through the driver for file inputs).
func submitForm(doc *dom.Document, loc string, f *dom.Node, edits *form.Edits) (netload.Request, error) {
	if f == nil || f.Tag != "form" {
		return netload.Request{}, fmt.Errorf("%w: not a form", ErrUnsupportedSubmit)
	}
	if edits == nil {
		edits = &form.Edits{}
	}
	return submitBuild(doc, loc, f, nil, edits)
}

// submitBuild is the shared tail of SubmitRequest and SubmitForm:
// build the submission and turn it into a netload.Request.
func submitBuild(doc *dom.Document, loc string, f, btn *dom.Node, edits *form.Edits) (netload.Request, error) {
	sub, err := form.Build(doc, loc, f, btn, edits)
	if err != nil {
		if errors.Is(err, form.ErrDialog) {
			return netload.Request{}, fmt.Errorf("%w: %v", ErrUnsupportedSubmit, err)
		}
		return netload.Request{}, err
	}
	// The internal bookmarks page may submit its rename form back to
	// itself (Issue #238); every other non-http(s) target is refused.
	// The target must be exactly the bookmarks page (a query is fine);
	// a mere prefix such as asagao:bookmarksX does not qualify.
	internal := false
	if IsBookmarksLoc(loc) {
		if u, err := url.Parse(sub.URL); err == nil {
			internal = giobackend.IsBookmarksPage(u)
		}
	}
	if !internal && !strings.HasPrefix(sub.URL, "http://") && !strings.HasPrefix(sub.URL, "https://") {
		return netload.Request{}, fmt.Errorf("%w: %s", ErrUnsupportedSubmit, sub.URL)
	}
	if sub.Method == "GET" {
		return netload.Request{URL: sub.URL}, nil
	}
	if internal {
		return netload.Request{}, fmt.Errorf("%w: %s", ErrUnsupportedSubmit, sub.URL)
	}
	return netload.Request{Method: sub.Method, URL: sub.URL, Body: sub.Body, ContentType: sub.ContentType}, nil
}
