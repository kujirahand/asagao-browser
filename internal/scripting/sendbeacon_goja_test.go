//go:build asagao_js

package scripting

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type beaconRecord struct {
	method, url, contentType, body string
}

func beaconClient(status int, mu *sync.Mutex, got *[]beaconRecord) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(req.Body)
		mu.Lock()
		*got = append(*got, beaconRecord{req.Method, req.URL.String(), req.Header.Get("Content-Type"), string(b)})
		mu.Unlock()
		return makeResponse(req, status, http.StatusText(status), "", nil), nil
	})}
}

func TestSendBeaconPosts(t *testing.T) {
	var mu sync.Mutex
	var got []beaconRecord
	s, logs := fetchSession(t, beaconClient(204, &mu, &got), `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `console.log(navigator.sendBeacon("/log?x=1", "hello"));`}})
	waitUntil(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got) > 0
	})
	if l := logs.String(); l != "log: true" {
		t.Errorf("logs: %s", l)
	}
	mu.Lock()
	defer mu.Unlock()
	want := beaconRecord{"POST", "https://example.com/log?x=1", "text/plain;charset=UTF-8", "hello"}
	if got[0] != want {
		t.Errorf("request:\n got %+v\nwant %+v", got[0], want)
	}
}

func TestSendBeaconRejects(t *testing.T) {
	var mu sync.Mutex
	var got []beaconRecord
	s, logs := fetchSession(t, beaconClient(200, &mu, &got), `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		console.log(navigator.sendBeacon("file:///etc/passwd", "x"));
		console.log(navigator.sendBeacon("http://[bad", "x"));
		console.log(navigator.sendBeacon("", "x"));
		console.log(navigator.sendBeacon());
		console.log(navigator.sendBeacon("/big", new Array(64*1024 + 2).join("a") + "aa"));
	`}})
	want := strings.Repeat("log: false|", 4) + "log: false"
	if l := logs.String(); l != want {
		t.Errorf("logs:\n got %s\nwant %s", l, want)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 0 {
		t.Errorf("unexpected requests: %+v", got)
	}
}

func TestSendBeaconServerErrorStillTrue(t *testing.T) {
	var mu sync.Mutex
	var got []beaconRecord
	s, logs := fetchSession(t, beaconClient(500, &mu, &got), `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `console.log(navigator.sendBeacon("/fail", "x"));`}})
	waitUntil(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got) > 0
	})
	if l := logs.String(); l != "log: true" {
		t.Errorf("logs: %s", l)
	}
}
