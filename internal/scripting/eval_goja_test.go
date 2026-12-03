//go:build asagao_js

package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestEvalReturnsValueAndMutatesDOM(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<p id="t">before</p>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`document.getElementById('t').textContent = 'after'; 1 + 2`, "-script #1")
	if err != nil {
		t.Fatal(err)
	}
	if !has || got != "3" {
		t.Errorf("Eval = %q, %v; want \"3\", true", got, has)
	}
	var text string
	s.Sync(func() { text = dom.Serialize(doc.Body) })
	if !strings.Contains(text, "after") {
		t.Errorf("document = %q, want it to contain \"after\"", text)
	}
}

func TestEvalUndefinedHasNoValue(t *testing.T) {
	log, _ := collectLog()
	s := NewSession(emptyDoc(t), nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`var q = 1;`, "-script #1")
	if err != nil {
		t.Fatal(err)
	}
	if has || got != "" {
		t.Errorf("Eval = %q, %v; want \"\", false", got, has)
	}
}

func TestEvalExceptionIsErrorWithNameContext(t *testing.T) {
	log, _ := collectLog()
	s := NewSession(emptyDoc(t), nil, nil, log)
	defer s.Close()
	s.Run(nil)
	_, _, err := s.Eval(`throw new Error("boom")`, "setup.js")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Eval error = %v, want it to mention boom", err)
	}
}

func TestEvalAfterCloseIsError(t *testing.T) {
	log, _ := collectLog()
	s := NewSession(emptyDoc(t), nil, nil, log)
	s.Run(nil)
	s.Close()
	if _, _, err := s.Eval(`1`, "-script #1"); err == nil {
		t.Error("Eval after Close succeeded, want an error")
	}
}
