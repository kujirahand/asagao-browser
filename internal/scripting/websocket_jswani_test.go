//go:build asagao_js && asagao_websocket

package scripting

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// wsTestSession starts a session whose document lives at pageURL.
func wsTestSession(t *testing.T, pageURL string) (*jswaniSession, *syncLog) {
	t.Helper()
	u, err := url.Parse(pageURL)
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<html><body></body></html>`), u, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(func() { s.close() })
	return s, logs
}

// wsServer starts a coder/websocket server; handle gets each accepted
// connection. Origin checks are off: the page and server differ in host.
func wsServer(t *testing.T, subprotocols []string, handle func(*websocket.Conn)) (srv *httptest.Server, wsURL string, hits *atomic.Int32) {
	t.Helper()
	hits = &atomic.Int32{}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			Subprotocols:       subprotocols,
			InsecureSkipVerify: true,
		})
		if err != nil {
			return
		}
		defer c.CloseNow()
		handle(c)
	}))
	t.Cleanup(srv.Close)
	return srv, "ws" + strings.TrimPrefix(srv.URL, "http"), hits
}

func echoHandler(c *websocket.Conn) {
	ctx := context.Background()
	for {
		typ, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		if c.Write(ctx, typ, data) != nil {
			return
		}
	}
}

func waitLog(t *testing.T, logs *syncLog, want string) {
	t.Helper()
	waitUntil(t, 3*time.Second, func() bool { return strings.Contains(logs.String(), want) })
}

func TestWebSocketEcho(t *testing.T) {
	srv, wsURL, _ := wsServer(t, nil, echoHandler)
	s, logs := wsTestSession(t, srv.URL+"/")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `");
		console.log("init", ws.readyState, WebSocket.OPEN, ws.extensions === "", ws.binaryType);
		ws.onopen = function() {
			console.log("open", ws.readyState);
			ws.send("hello");
		};
		ws.onmessage = function(e) {
			console.log("msg", e.data, e.origin);
			ws.close();
		};
		ws.onclose = function(e) { console.log("closed", ws.readyState, e.wasClean); };
	`}})
	waitLog(t, logs, "log: closed 3 true")
	got := logs.String()
	origin := "ws" + strings.TrimPrefix(srv.URL, "http")
	for _, want := range []string{"log: init 0 1 true blob", "log: open 1", "log: msg hello " + origin} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestWebSocketRelativeAndHTTPURL(t *testing.T) {
	// Relative URLs resolve against the document URL and http(s) maps
	// onto ws(s), as in browsers.
	srv, _, _ := wsServer(t, nil, echoHandler)
	s, logs := wsTestSession(t, srv.URL+"/page.html")
	s.run([]Script{{Name: "inline", Source: `
		var a = new WebSocket("/socket");
		console.log("relurl", a.url);
		a.onopen = function() { a.send("via-relative"); };
		a.onmessage = function(e) { console.log("rel", e.data); a.close(); };
		var b = new WebSocket("` + srv.URL + `/socket");
		console.log("httpurl", b.url);
		b.onopen = function() { b.send("via-http"); };
		b.onmessage = function(e) { console.log("http", e.data); b.close(); };
	`}})
	waitLog(t, logs, "log: rel via-relative")
	waitLog(t, logs, "log: http via-http")
	got := logs.String()
	for _, want := range []string{"log: relurl ws://", "/socket", "log: httpurl ws://"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestWebSocketBinary(t *testing.T) {
	srv, wsURL, _ := wsServer(t, nil, echoHandler)
	s, logs := wsTestSession(t, srv.URL+"/")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `");
		ws.binaryType = "bogus";
		console.log("bt", ws.binaryType);
		ws.binaryType = "arraybuffer";
		var round = 0;
		ws.onopen = function() { ws.send(new Uint8Array([1, 2, 3, 250])); };
		ws.onmessage = function(e) {
			if (round === 0) {
				console.log("ab", e.data instanceof ArrayBuffer, Array.from(new Uint8Array(e.data)).join(","));
				ws.binaryType = "blob";
				round = 1;
				ws.send(new Uint8Array([9, 8, 7]));
			} else {
				console.log("blob", e.data instanceof Blob, e.data.size);
				ws.close();
			}
		};
	`}})
	waitLog(t, logs, "log: blob true 3")
	got := logs.String()
	for _, want := range []string{"log: bt blob", "log: ab true 1,2,3,250"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestWebSocketSubprotocol(t *testing.T) {
	srv, wsURL, _ := wsServer(t, []string{"chat"}, func(c *websocket.Conn) { _, _, _ = c.Read(context.Background()) })
	s, logs := wsTestSession(t, srv.URL+"/")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `", ["chat", "super"]);
		console.log("before", JSON.stringify(ws.protocol));
		ws.onopen = function() { console.log("proto", ws.protocol); ws.close(); };
	`}})
	waitLog(t, logs, "log: proto chat")
	if !strings.Contains(logs.String(), `log: before ""`) {
		t.Errorf("protocol should be empty before open:\n%s", logs.String())
	}
}

func TestWebSocketServerClose(t *testing.T) {
	srv, wsURL, _ := wsServer(t, nil, func(c *websocket.Conn) {
		_ = c.Close(4001, "bye")
	})
	s, logs := wsTestSession(t, srv.URL+"/")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `");
		var n = 0;
		ws.addEventListener("close", function(e) { n++; console.log("close", e.code, e.reason, e.wasClean, ws.readyState); });
		ws.onerror = function() { console.log("error"); };
	`}})
	waitLog(t, logs, "log: close 4001 bye true 3")
	time.Sleep(100 * time.Millisecond)
	if strings.Contains(logs.String(), "log: error") || strings.Count(logs.String(), "log: close") != 1 {
		t.Errorf("want exactly one close and no error:\n%s", logs.String())
	}
}

func TestWebSocketClientClose(t *testing.T) {
	type result struct {
		code   websocket.StatusCode
		reason string
	}
	got := make(chan result, 1)
	srv, wsURL, _ := wsServer(t, nil, func(c *websocket.Conn) {
		_, _, err := c.Read(context.Background())
		var ce websocket.CloseError
		_ = errors.As(err, &ce)
		got <- result{ce.Code, ce.Reason}
	})
	s, logs := wsTestSession(t, srv.URL+"/")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `");
		ws.onopen = function() { ws.close(3000, "done"); console.log("state", ws.readyState); };
		ws.onclose = function(e) { console.log("closed", e.code, e.wasClean); };
	`}})
	waitLog(t, logs, "log: closed ")
	select {
	case r := <-got:
		if r.code != 3000 || r.reason != "done" {
			t.Errorf("server saw close %d %q, want 3000 \"done\"", r.code, r.reason)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not observe the close")
	}
	if !strings.Contains(logs.String(), "log: state 2") || !strings.Contains(logs.String(), "log: closed 3000 true") {
		t.Errorf("unexpected logs:\n%s", logs.String())
	}
}

func TestWebSocketErrors(t *testing.T) {
	srv, wsURL, _ := wsServer(t, nil, echoHandler)
	s, logs := wsTestSession(t, srv.URL+"/")
	long := strings.Repeat("a", 124)
	s.run([]Script{{Name: "inline", Source: `
		function name(f) { try { f(); return "none"; } catch (e) { return e.name; } }
		console.log("http", name(function() { new WebSocket("ftp://example.com/"); }));
		console.log("frag", name(function() { new WebSocket("` + wsURL + `#x"); }));
		console.log("dup", name(function() { new WebSocket("` + wsURL + `", ["a", "a"]); }));
		console.log("bad", name(function() { new WebSocket("` + wsURL + `", ["a b"]); }));
		console.log("creds", name(function() { new WebSocket("ws://user:pass@example.com/"); }));
		console.log("noarg", name(function() { new WebSocket(); }));
		var ws = new WebSocket("` + wsURL + `");
		console.log("send", name(function() { ws.send("x"); }));
		ws.onopen = function() {
			console.log("c1001", name(function() { ws.close(1001); }));
			console.log("reason", name(function() { ws.close(1000, "` + long + `"); }));
			console.log("obj", name(function() { ws.send({}); }));
			ws.close();
		};
	`}})
	waitLog(t, logs, "log: obj ")
	got := logs.String()
	for _, want := range []string{
		"log: http SyntaxError", "log: frag SyntaxError", "log: dup SyntaxError", "log: bad SyntaxError", "log: creds SyntaxError",
		"log: noarg TypeError", "log: send InvalidStateError",
		"log: c1001 InvalidAccessError", "log: reason SyntaxError", "log: obj TypeError",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestWebSocketMixedContentRefused(t *testing.T) {
	_, wsURL, hits := wsServer(t, nil, echoHandler)
	s, logs := wsTestSession(t, "https://example.com/page.html")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `");
		ws.onerror = function() { console.log("error", ws.readyState); };
		ws.onclose = function(e) { console.log("close", e.code, e.wasClean, ws.readyState); };
	`}})
	waitLog(t, logs, "log: close 1006 false 3")
	if !strings.Contains(logs.String(), "log: error 3|log: close") {
		t.Errorf("error must precede close:\n%s", logs.String())
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("server was contacted %d times, want 0", n)
	}
}

func TestWebSocketSessionTeardown(t *testing.T) {
	dropped := make(chan struct{})
	srv, wsURL, _ := wsServer(t, nil, func(c *websocket.Conn) {
		_, _, _ = c.Read(context.Background()) // returns when the client goes away
		close(dropped)
	})
	s, logs := wsTestSession(t, srv.URL+"/")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `");
		ws.onopen = function() { console.log("open"); };
	`}})
	waitLog(t, logs, "log: open")
	s.close()
	select {
	case <-dropped:
	case <-time.After(3 * time.Second):
		t.Fatal("server never saw the connection drop")
	}
}
