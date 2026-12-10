//go:build asagao_websocket

package cdpcmd

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// maxWSConns caps the live WebSocket connections. CDP is a local
// debugging interface; a handful of clients (a test runner plus a
// DevTools front end) is generous, and the cap keeps a leaked token
// from exhausting file descriptors with idle connections.
const maxWSConns = 8

// wsRegistry tracks the live WebSocket connections so close can
// shut them all down: http.Server.Shutdown does not close hijacked
// connections.
type wsRegistry struct {
	mu    sync.Mutex
	conns map[*websocket.Conn]struct{}
}

func (r *wsRegistry) add(c *websocket.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.conns) >= maxWSConns {
		return false
	}
	if r.conns == nil {
		r.conns = make(map[*websocket.Conn]struct{})
	}
	r.conns[c] = struct{}{}
	return true
}

func (r *wsRegistry) remove(c *websocket.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.conns, c)
}

func (r *wsRegistry) closeAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for c := range r.conns {
		c.CloseNow()
	}
	r.conns = nil
}

// serveWS upgrades the connection and answers CDP messages until
// the client goes away. mu is taken per message, not per
// connection, so several clients (a test runner plus a DevTools
// front end, say) can stay connected; they simply take turns.
// Events go only to the connection whose command caused them;
// there is no cross-connection broadcast (see docs/cdp.md).
func (s *server) serveWS(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept already wrote the HTTP error
	}
	if !s.ws.add(c) {
		c.Close(websocket.StatusPolicyViolation, "too many CDP connections")
		return
	}
	defer s.ws.remove(c)
	defer c.CloseNow()
	c.SetReadLimit(maxMessageSize)
	ctx := r.Context()
	cs := newConnState()
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		resp, events := s.handleConnMessage(cs, data)
		for _, ev := range events {
			if ev.pre && !writeWS(ctx, c, ev) {
				return
			}
		}
		if !writeWS(ctx, c, resp) {
			return
		}
		for _, ev := range events {
			if !ev.pre && !writeWS(ctx, c, ev) {
				return
			}
		}
	}
}

func writeWS(ctx context.Context, c *websocket.Conn, v any) bool {
	b, err := json.Marshal(v)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, b) == nil
}
