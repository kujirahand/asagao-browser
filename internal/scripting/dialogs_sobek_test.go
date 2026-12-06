//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func runDialogs(t *testing.T, html, src string, h DialogHandler) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, html), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setDialogHandler(h)
	s.run([]Script{{Name: "inline", Source: src}})
	s.sync(func() {})
	return logs.String()
}

func TestDialogDefaultsNoHandler(t *testing.T) {
	logs := runDialogs(t, "", `
		console.log(typeof alert);
		console.log(typeof confirm);
		console.log(typeof prompt);
		console.log(alert("hi") === undefined);
		console.log(confirm("ok?") === false);
		console.log(prompt("name?") === null);
	`, nil)

	for _, want := range []string{
		"log: function",
		"log: alert: hi",
		"log: confirm: ok?",
		"log: prompt: name?",
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs missing %q:\n%s", want, logs)
		}
	}
	// The three === checks (alert undefined, confirm false, prompt null)
	// must each log true, and nothing may log false.
	if n := strings.Count(logs, "log: true"); n != 3 {
		t.Errorf("logs contain %d \"log: true\", want 3:\n%s", n, logs)
	}
	if strings.Contains(logs, "log: false") {
		t.Errorf("logs contain \"log: false\":\n%s", logs)
	}
}

func TestDialogHandlerResponses(t *testing.T) {
	var requests []DialogRequest
	h := DialogHandlerFunc(func(req DialogRequest) (string, bool) {
		requests = append(requests, req)
		if req.Kind == DialogPrompt {
			return "typed", true
		}
		return "", true
	})
	logs := runDialogs(t, "", `
		console.log(confirm("continue?"));
		console.log(prompt("name?", "bob"));
		console.log(alert("hey") === undefined);
	`, h)

	if !strings.Contains(logs, "log: true") {
		t.Errorf("confirm result missing from logs:\n%s", logs)
	}
	// alert ignores whatever the handler returns and yields undefined,
	// which the third log line (=== undefined) proves.
	if !strings.Contains(logs, "log: typed") {
		t.Errorf("prompt result missing from logs:\n%s", logs)
	}
	if len(requests) != 3 {
		t.Fatalf("handler calls = %d, want 3", len(requests))
	}
	if got, want := requests[0], (DialogRequest{Kind: DialogConfirm, Message: "continue?"}); got != want {
		t.Errorf("confirm request = %#v, want %#v", got, want)
	}
	if got, want := requests[1], (DialogRequest{
		Kind:    DialogPrompt,
		Message: "name?",
		Default: "bob",
	}); got != want {
		t.Errorf("prompt request = %#v, want %#v", got, want)
	}
}

// Waiting for a dialog answer must not consume the job's time limit:
// the handler sleeps far beyond the limit, and the script still runs
// to completion after the dialog closes (Issue #308 E2E regression:
// without the guard pause, the job was interrupted on return).
func TestDialogWaitDoesNotConsumeTimeLimit(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, ""), nil, nil, logs.add, newFakeClock(), 200*time.Millisecond, defaultMemLimit)
	defer s.close()
	s.setDialogHandler(DialogHandlerFunc(func(DialogRequest) (string, bool) {
		time.Sleep(900 * time.Millisecond)
		return "", true
	}))
	s.run([]Script{{Name: "inline", Source: `
		confirm("wait");
		console.log("after dialog");
	`}})
	s.sync(func() {})
	got := logs.String()
	if !strings.Contains(got, "log: after dialog") {
		t.Errorf("script did not continue after the dialog:\n%s", got)
	}
	if strings.Contains(got, "time limit exceeded") {
		t.Errorf("dialog wait consumed the time limit:\n%s", got)
	}
}

func TestDialogPromptCancel(t *testing.T) {
	h := DialogHandlerFunc(func(DialogRequest) (string, bool) {
		return "", false
	})
	logs := runDialogs(t, "", `
		console.log(prompt("name?") === null);
		console.log(confirm("continue?") === false);
	`, h)

	if strings.Count(logs, "log: true") != 2 {
		t.Errorf("logs = %q, want two true results", logs)
	}
}

func TestDialogArgumentConversion(t *testing.T) {
	var requests []DialogRequest
	h := DialogHandlerFunc(func(req DialogRequest) (string, bool) {
		requests = append(requests, req)
		return "", true
	})
	runDialogs(t, "", `
		alert();
		alert(42);
		prompt("m");
		alert(undefined);
		prompt("m", undefined);
	`, h)

	if len(requests) != 5 {
		t.Fatalf("handler calls = %d, want 5", len(requests))
	}
	if got, want := requests[0], (DialogRequest{Kind: DialogAlert}); got != want {
		t.Errorf("alert() request = %#v, want %#v", got, want)
	}
	if got, want := requests[1], (DialogRequest{Kind: DialogAlert, Message: "42"}); got != want {
		t.Errorf("alert(42) request = %#v, want %#v", got, want)
	}
	if got, want := requests[2], (DialogRequest{Kind: DialogPrompt, Message: "m"}); got != want {
		t.Errorf("prompt request = %#v, want %#v", got, want)
	}
	// An explicit undefined message converts to "undefined" (Web IDL
	// DOMString conversion), unlike a missing message.
	if got, want := requests[3], (DialogRequest{Kind: DialogAlert, Message: "undefined"}); got != want {
		t.Errorf("alert(undefined) request = %#v, want %#v", got, want)
	}
	// An explicit undefined default falls back to "".
	if got, want := requests[4], (DialogRequest{Kind: DialogPrompt, Message: "m"}); got != want {
		t.Errorf("prompt(m, undefined) request = %#v, want %#v", got, want)
	}
}
