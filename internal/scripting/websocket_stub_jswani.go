//go:build asagao_js && !asagao_websocket

package scripting

// installWebSocket is a no-op without the asagao_websocket build tag: the
// WebSocket constructor is not exposed, and github.com/coder/websocket is
// not linked. See websocket_jswani.go for the real implementation.
func (s *jswaniSession) installWebSocket() {}
