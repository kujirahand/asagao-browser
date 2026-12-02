package giobackend

import "testing"

// ParseFile's Session must be reachable from both Parsed and the laid-out
// Document, and be the same object.
func TestParseFileSessionReachableFromDocument(t *testing.T) {
	p, err := ParseFile(writeHTML(t, `<html><body><p>hi</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	if p.Session == nil {
		t.Fatal("Parsed.Session is nil")
	}
	doc := layoutOrSkip(t, NewRenderer(), p)
	if doc.Session == nil || doc.Session != p.Session {
		t.Errorf("Document.Session = %p, want Parsed.Session %p", doc.Session, p.Session)
	}
	// Relayout keeps handing out the same session.
	if again := layoutOrSkip(t, NewRenderer(), p); again.Session != p.Session {
		t.Error("second Layout returned a different Session")
	}
}
