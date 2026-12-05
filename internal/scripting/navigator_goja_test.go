//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// TestNavigatorGlobal checks that navigator and window.navigator are defined
// with standard properties (Issue #72: "ReferenceError: navigator is not defined").
func TestNavigatorGlobal(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		console.log(typeof navigator, window.navigator === navigator);
		console.log(navigator.userAgent);
		console.log(navigator.appName, navigator.appCodeName, navigator.product);
		console.log(navigator.onLine, navigator.cookieEnabled, navigator.webdriver, navigator.doNotTrack);
		console.log(typeof navigator.language, Array.isArray(navigator.languages), navigator.languages.length >= 1);
		console.log(navigator.hardwareConcurrency >= 1, navigator.maxTouchPoints, navigator.javaEnabled());
		console.log(navigator.sendBeacon("/beacon", "ok"));
	`}})
	want := []string{
		"log: object true",
		"log: " + DefaultUserAgent,
		"log: Netscape Mozilla Gecko",
		"log: true true false null",
		"log: string true true",
		"log: true 0 false",
		"warn: navigator.sendBeacon is not supported: /beacon",
		"log: false",
	}
	if got := logs.String(); got != strings.Join(want, "|") {
		t.Errorf("logs:\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
}

func TestNavigatorReadOnly(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		navigator.userAgent = "spoofed";
		navigator.languages.push("xx");
		console.log(navigator.userAgent === ` + "`" + DefaultUserAgent + "`" + `, navigator.languages.indexOf("xx"));
	`}})
	if got, want := logs.String(), "log: true -1"; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

// TestNavigatorCustomUserAgent checks that a host-configured User-Agent
// (Issue #393) is what scripts see, in navigator.userAgent and in the
// derived navigator.appVersion, and that it stays read-only.
func TestNavigatorCustomUserAgent(t *testing.T) {
	const custom = "Mozilla/5.0 (X11; Linux x86_64) CustomBrowser/1.0"
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setUserAgent(custom)
	s.run([]Script{{Name: "inline", Source: `
		console.log(navigator.userAgent);
		console.log(navigator.appVersion);
		navigator.userAgent = "spoofed";
		console.log(navigator.userAgent === "Mozilla/5.0 (X11; Linux x86_64) CustomBrowser/1.0");
	`}})
	want := []string{
		"log: " + custom,
		"log: 5.0 (X11; Linux x86_64) CustomBrowser/1.0",
		"log: true",
	}
	if got := logs.String(); got != strings.Join(want, "|") {
		t.Errorf("logs:\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
}

// TestNavigatorUserAgentReset checks that setting an empty User-Agent
// restores the default.
func TestNavigatorUserAgentReset(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setUserAgent("CustomBrowser/1.0")
	s.setUserAgent("")
	s.run([]Script{{Name: "inline", Source: `console.log(navigator.userAgent);`}})
	if got, want := logs.String(), "log: "+DefaultUserAgent; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}
