//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// document.referrer is "" for a direct load and never undefined
// (Issue #372: Yahoo's log sender crashed reading .indexOf of
// undefined).
func TestDocumentReferrerDefault(t *testing.T) {
	u, _ := url.Parse("https://example.com/page")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), u, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `console.log(typeof document.referrer, JSON.stringify(document.referrer))`}})
	if got := logs.String(); got != "log: string \"\"" {
		t.Errorf("logs = %s, want %q", got, "log: string \"\"")
	}
}

// A referrer set by the host before the scripts run is what
// document.referrer reports.
func TestDocumentReferrerSet(t *testing.T) {
	u, _ := url.Parse("https://example.com/page")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), u, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setReferrer("https://referrer.example/from")
	s.run([]Script{{Name: "inline", Source: `console.log(document.referrer, document.referrer.indexOf("referrer"))`}})
	if got := logs.String(); !strings.Contains(got, "https://referrer.example/from 8") {
		t.Errorf("logs = %s, want the referrer and its indexOf", got)
	}
}
