//go:build asagao_js

package scripting

import (
	"net"
	"net/url"
	"strings"
	"sync"

	"github.com/kujirahand/jswani-go/jswani"
)

func clipboardOriginAllowed(u *url.URL) bool {
	if u == nil {
		return false
	}
	switch u.Scheme {
	case "https":
		return u.Hostname() != ""
	case "file":
		return u.Host == "" || strings.EqualFold(u.Host, "localhost")
	case "http":
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		return host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host).IsLoopback()
	default:
		return false
	}
}

func (s *jswaniSession) setClipboard(f func(ClipboardRequest) bool) {
	// Not a job: the host must be able to register the handler without
	// waiting for a running script (Issue #1003).
	s.cbMu.Lock()
	s.clipboard = f
	s.cbMu.Unlock()
}

func (s *jswaniSession) clipboardHandler() func(ClipboardRequest) bool {
	s.cbMu.Lock()
	defer s.cbMu.Unlock()
	return s.clipboard
}

func (s *jswaniSession) newClipboardObject() *jswani.Object {
	vm := s.vm
	cb := vm.NewObject()
	request := func(read bool, call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		handler := s.clipboardHandler()
		if handler == nil || !s.clipboardActive {
			_ = reject(s.namedError("NotAllowedError", "Clipboard requires a direct action in the browser window"))
			return vm.ToValue(p)
		}
		s.clipboardActive = false
		req := ClipboardRequest{Read: read}
		if !read {
			if len(call.Arguments) == 0 {
				_ = reject(vm.NewTypeError("writeText requires a text argument"))
				return vm.ToValue(p)
			}
			req.Text = call.Argument(0).String()
			if len(req.Text) > ClipboardTextLimit {
				_ = reject(s.namedError("NotAllowedError", "Clipboard text exceeds the size limit"))
				return vm.ToValue(p)
			}
		}
		var once sync.Once
		req.Complete = func(text string, err error) {
			once.Do(func() {
				s.submit(func() {
					s.runJob(func() {
						switch {
						case err != nil:
							_ = reject(s.namedError("NotAllowedError", err.Error()))
						case read && len(text) <= ClipboardTextLimit:
							_ = resolve(vm.ToValue(text))
						case read:
							_ = reject(s.namedError("NotAllowedError", "Clipboard text exceeds the size limit"))
						default:
							_ = resolve(jswani.Undefined())
						}
					})
				})
			})
		}
		if !handler(req) {
			_ = reject(s.namedError("NotAllowedError", "Clipboard is busy"))
		}
		return vm.ToValue(p)
	}
	cb.Set("writeText", func(call jswani.FunctionCall) jswani.Value { return request(false, call) })
	cb.Set("readText", func(call jswani.FunctionCall) jswani.Value { return request(true, call) })
	return cb
}
