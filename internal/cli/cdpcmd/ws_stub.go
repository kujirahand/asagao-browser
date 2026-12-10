//go:build !asagao_websocket

package cdpcmd

import "net/http"

// wsRegistry is empty in this build: there are no WebSocket
// connections to track.
type wsRegistry struct{}

func (r *wsRegistry) closeAll() {}

// serveWS is a stub in builds without the asagao_websocket tag: the
// coder/websocket dependency is kept out of the plain and
// JavaScript-only builds (scripts/check-no-websocket.sh), and the
// release builds of gao enable the tag, so CDP over WebSocket works
// there. The /json endpoints stay available in every build.
func (s *server) serveWS(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "CDP WebSocket is not included in this build (rebuild with -tags asagao_websocket)", http.StatusNotImplemented)
}
