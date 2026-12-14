//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func runWindowPostMessage(t *testing.T, page string, src string) string {
	t.Helper()
	var u *url.URL
	if page != "" {
		var err error
		if u, err = url.Parse(page); err != nil {
			t.Fatal(err)
		}
	}
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), u, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: src}})
	// Delivery is a task (Issue #810), so wait for the session to go
	// quiescent like the MessageChannel tests do (Issue #569).
	waitQuiescent(s)
	return logs.String()
}

func TestWindowPostMessageListener(t *testing.T) {
	got := runWindowPostMessage(t, "https://example.com/a", `
		window.addEventListener("message", function(e) {
			console.log("got", e.type, e.data, e.origin, e.source === window, e.ports.length);
		});
		postMessage("hi", "*");
		console.log("sync");
	`)
	want := "log: sync|log: got message hi https://example.com true 0"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowPostMessageOnmessage(t *testing.T) {
	got := runWindowPostMessage(t, "", `
		window.onmessage = function(e) { console.log("on", e.data.n, e.origin); };
		window.postMessage({n: 7}, "*");
	`)
	want := "log: on 7 null"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowPostMessageTargetOrigin(t *testing.T) {
	got := runWindowPostMessage(t, "https://example.com/a", `
		window.addEventListener("message", function(e) { console.log(e.data); });
		postMessage("match", "https://example.com");
		postMessage("mismatch", "https://other.example");
		postMessage("star", "*");
		postMessage("slash", "/");
		postMessage("opts", {targetOrigin: "*"});
		postMessage("optsbad", {targetOrigin: "https://other.example"});
		postMessage("omitted");
	`)
	want := []string{"log: match", "log: star", "log: slash", "log: opts", "log: omitted"}
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

func TestWindowPostMessageIsTask(t *testing.T) {
	got := runWindowPostMessage(t, "https://example.com/a", `
		window.addEventListener("message", function(e) { console.log(e.data); });
		postMessage("msg", "*");
		queueMicrotask(function() { console.log("micro"); });
		console.log("sync");
	`)
	want := "log: sync|log: micro|log: msg"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowPostMessageExists(t *testing.T) {
	got := runWindowPostMessage(t, "", `
		console.log(typeof window.postMessage, typeof postMessage);
		postMessage("x", "*");
		console.log("ok");
	`)
	want := "log: function function|log: ok"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
