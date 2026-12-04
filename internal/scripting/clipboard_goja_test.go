//go:build asagao_js

package scripting

import (
	"errors"
	"strings"
	"testing"
)

func TestNavigatorClipboardTrustedInput(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.test/", "<button id=b>Copy</button>")
	var queued []ClipboardRequest
	ts.setClipboard(func(req ClipboardRequest) bool { queued = append(queued, req); return true })
	b := findByID(ts.doc.Body, "b")
	_, _, err := ts.eval(`
		navigator.clipboard.readText().catch(e => console.log("load", e.name));
		const b = document.getElementById("b");
		b.onclick = () => {
			navigator.clipboard.writeText("日本語").then(() => console.log("copied"));
			navigator.clipboard.readText().catch(e => console.log("second", e.name));
		};
		b.click();
		b.dispatchEvent(new MouseEvent("click"));
	`, "clipboard")
	if err != nil {
		t.Fatal(err)
	}
	if len(queued) != 0 {
		t.Fatal("a script-initiated click or load reached the host")
	}
	ts.dispatchClick(b)
	if len(queued) != 1 || queued[0].Read || queued[0].Text != "日本語" {
		t.Fatalf("unexpected clipboard operations: %+v", queued)
	}
	queued[0].Complete("", nil)
	if got := ts.logs.String(); !strings.Contains(got, "log: load NotAllowedError") ||
		!strings.Contains(got, "log: second NotAllowedError") || !strings.Contains(got, "log: copied") {
		t.Fatalf("logs = %s", got)
	}
}

func TestNavigatorClipboardReadCompletion(t *testing.T) {
	ts := newTestSessionURL(t, "http://127.0.0.1:8080/", "<button id=b>Paste</button>")
	var req ClipboardRequest
	ts.setClipboard(func(r ClipboardRequest) bool { req = r; return true })
	_, _, err := ts.eval(`
		document.getElementById("b").onclick = () => navigator.clipboard.readText()
			.then(s => console.log("pasted", s), e => console.log("rejected", e.name));
	`, "clipboard")
	if err != nil {
		t.Fatal(err)
	}
	b := findByID(ts.doc.Body, "b")
	ts.dispatchClick(b)
	if !req.Read || req.Complete == nil || strings.Contains(ts.logs.String(), "pasted") {
		t.Fatal("read must be pending until the viewer approves and completes it")
	}
	req.Complete("", errors.New("denied"))
	ts.dispatchClick(b)
	req.Complete("日本語", nil)
	if got := ts.logs.String(); !strings.Contains(got, "log: rejected NotAllowedError") ||
		!strings.Contains(got, "log: pasted 日本語") {
		t.Fatalf("logs = %s", got)
	}
}

func TestNavigatorClipboardInsecureAndHeadless(t *testing.T) {
	insecure := newTestSessionURL(t, "http://example.test/", "<button id=b>Paste</button>")
	if got, _, err := insecure.eval(`typeof navigator.clipboard`, "clipboard"); err != nil || got != "undefined" {
		t.Fatalf("insecure context clipboard = %q, err = %v", got, err)
	}
	headless := newTestSessionURL(t, "https://example.test/", "<button id=b>Copy</button>")
	_, _, err := headless.eval(`
		document.getElementById("b").onclick = () => navigator.clipboard.writeText("no")
			.catch(e => console.log(e.name));
	`, "clipboard")
	if err != nil {
		t.Fatal(err)
	}
	headless.dispatchClick(findByID(headless.doc.Body, "b"))
	if got := headless.logs.String(); !strings.Contains(got, "log: NotAllowedError") {
		t.Fatalf("headless clipboard was not denied: %s", got)
	}
}
