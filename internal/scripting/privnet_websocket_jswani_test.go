//go:build asagao_js && asagao_websocket

package scripting

import (
	"strings"
	"testing"
)

// Private Network Access guard (Issue #251) for WebSocket: a public
// page must not open a socket to a loopback destination; the failure
// is reported as an unclean close (1006), like a network failure, and
// the server is never contacted.

func TestPrivNetBlocksWebSocket(t *testing.T) {
	_, wsURL, hits := wsServer(t, nil, echoHandler)
	s, logs := wsTestSession(t, "https://example.com/page.html")
	s.run([]Script{{Name: "inline", Source: `
		var ws = new WebSocket("` + wsURL + `");
		ws.onclose = function(e) { console.log("ws-closed", e.code, e.wasClean); };
	`}})
	waitLog(t, logs, "log: ws-closed 1006 false")
	if hits.Load() != 0 {
		t.Fatalf("blocked WebSocket reached the server %d times", hits.Load())
	}
	if !strings.Contains(logs.String(), "log: ws-closed 1006 false") {
		t.Fatalf("close event not logged:\n%s", logs.String())
	}
}
