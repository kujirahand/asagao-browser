//go:build asagao_js

package scripting

// hostWait is how the host's UI goroutine waits for the loop (Issue
// #1004).
type hostWait struct {
	goroutine int64
	wait      func(done <-chan struct{})
}

// setHostWait implements Session.SetHostWait.
func (s *jswaniSession) setHostWait(f func(done <-chan struct{})) {
	var h *hostWait
	if f != nil {
		h = &hostWait{goroutine: goid(), wait: f}
	}
	s.cbMu.Lock()
	s.hostWait = h
	s.cbMu.Unlock()
}

// hostWaitSnapshot returns the registered wait. The host calls frame
// sessions directly for the nodes of a frame, so they use the page's.
func (s *jswaniSession) hostWaitSnapshot() *hostWait {
	for ; s != nil; s = s.frameParent {
		s.cbMu.Lock()
		h := s.hostWait
		s.cbMu.Unlock()
		if h != nil {
			return h
		}
	}
	return nil
}

// waitOnHost runs f, which blocks on the loop, on a helper goroutine
// while the calling goroutine waits the host's way. It reports false,
// without running f, unless the caller is the goroutine that registered
// the wait.
func (s *jswaniSession) waitOnHost(f func()) bool {
	h := s.hostWaitSnapshot()
	if h == nil || h.goroutine != goid() {
		return false
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	h.wait(done)
	<-done
	return true
}
