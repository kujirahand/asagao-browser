package reqguard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func resp(req *http.Request, code int, body string, hdr http.Header) *http.Response {
	if hdr == nil {
		hdr = http.Header{}
	}
	return &http.Response{
		StatusCode: code,
		Status:     http.StatusText(code),
		Header:     hdr,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func get(t *testing.T, rt http.RoundTripper, ctx context.Context, method, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rt.RoundTrip(req)
}

func TestCoalesceConcurrentGET(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	base := rtFunc(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return resp(r, 200, "hello", http.Header{"X-A": {"1"}}), nil
	})
	tr := NewTransport(base)

	type result struct {
		body string
		hdr  string
		err  error
	}
	results := make(chan result, 2)
	run := func() {
		rp, err := get(t, tr, context.Background(), "GET", "http://a.test/x")
		if err != nil {
			results <- result{err: err}
			return
		}
		b, _ := io.ReadAll(rp.Body)
		rp.Body.Close()
		results <- result{body: string(b), hdr: rp.Header.Get("X-A")}
	}
	go run()
	<-started
	go run()
	// Wait until the follower has attached.
	deadline := time.Now().Add(2 * time.Second)
	for {
		tr.mu.Lock()
		n := 0
		for _, c := range tr.calls {
			n += c.followers
		}
		tr.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("follower did not attach")
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err != nil || r.body != "hello" || r.hdr != "1" {
			t.Fatalf("result %d = %+v", i, r)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("base calls = %d, want 1", n)
	}
}

func TestSequentialNotCoalesced(t *testing.T) {
	var calls atomic.Int32
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return resp(r, 200, "x", nil), nil
	}))
	for i := 0; i < 2; i++ {
		rp, err := get(t, tr, context.Background(), "GET", "http://a.test/x")
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, rp.Body)
		rp.Body.Close()
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("base calls = %d, want 2", n)
	}
}

func TestPOSTNotCoalesced(t *testing.T) {
	var calls atomic.Int32
	gate := make(chan struct{})
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		<-gate
		return resp(r, 200, "x", nil), nil
	}))
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rp, err := get(t, tr, context.Background(), "POST", "http://a.test/x")
			if err == nil {
				rp.Body.Close()
			}
		}()
	}
	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("base calls = %d, want 2 concurrent", calls.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(gate)
	wg.Wait()
}

func TestLargeBodyFollowersFallBack(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		<-release
		return resp(r, 200, "0123456789", nil), nil
	}))
	tr.shareLimit = 4

	out := make(chan string, 2)
	run := func() {
		rp, err := get(t, tr, context.Background(), "GET", "http://a.test/big")
		if err != nil {
			out <- "err:" + err.Error()
			return
		}
		b, _ := io.ReadAll(rp.Body)
		rp.Body.Close()
		out <- string(b)
	}
	go run()
	for calls.Load() < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	go run()
	for {
		tr.mu.Lock()
		n := 0
		for _, c := range tr.calls {
			n += c.followers
		}
		tr.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	for i := 0; i < 2; i++ {
		if b := <-out; b != "0123456789" {
			t.Fatalf("body = %q", b)
		}
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("base calls = %d, want 2 (follower fallback)", n)
	}
}

func cooldownBase(hdr http.Header, calls *atomic.Int32) rtFunc {
	return func(r *http.Request) (*http.Response, error) {
		n := calls.Add(1)
		if n == 1 && r.URL.Host == "a.test" {
			return resp(r, 429, "slow down", hdr), nil
		}
		return resp(r, 200, "ok", nil), nil
	}
}

func doClose(t *testing.T, tr http.RoundTripper, url string) {
	t.Helper()
	rp, err := get(t, tr, context.Background(), "GET", url)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, rp.Body)
	rp.Body.Close()
}

func TestCooldownRetryAfter(t *testing.T) {
	var calls atomic.Int32
	tr := NewTransport(cooldownBase(http.Header{"Retry-After": {"1"}}, &calls))
	doClose(t, tr, "http://a.test/1") // 429

	start := time.Now()
	doClose(t, tr, "http://b.test/1")
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("other host waited %v", d)
	}

	start = time.Now()
	doClose(t, tr, "http://a.test/2")
	if d := time.Since(start); d < 900*time.Millisecond {
		t.Fatalf("same host waited only %v, want >= ~1s", d)
	}
}

func TestCooldownDefault(t *testing.T) {
	var calls atomic.Int32
	tr := NewTransport(cooldownBase(nil, &calls))
	tr.defaultCooldown = 1 * time.Second
	doClose(t, tr, "http://a.test/1")
	start := time.Now()
	doClose(t, tr, "http://a.test/2")
	if d := time.Since(start); d < 900*time.Millisecond {
		t.Fatalf("waited only %v, want default cooldown", d)
	}
	if NewTransport(nil).defaultCooldown != 5*time.Second {
		t.Fatal("default cooldown is not 5s")
	}
}

func TestCooldownInvalidHeaderUsesDefault(t *testing.T) {
	var calls atomic.Int32
	tr := NewTransport(cooldownBase(http.Header{"Retry-After": {"soon"}}, &calls))
	tr.defaultCooldown = time.Second
	doClose(t, tr, "http://a.test/1")
	start := time.Now()
	doClose(t, tr, "http://a.test/2")
	if d := time.Since(start); d < 900*time.Millisecond {
		t.Fatalf("waited only %v", d)
	}
}

func TestCooldownContextCancel(t *testing.T) {
	var calls atomic.Int32
	tr := NewTransport(cooldownBase(http.Header{"Retry-After": {"30"}}, &calls))
	doClose(t, tr, "http://a.test/1")

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := get(t, tr, ctx, "GET", "http://a.test/2")
	if err == nil {
		t.Fatal("expected error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("cancel took %v", d)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("base calls = %d, want 1", n)
	}
	// The slot must have been released.
	if len(tr.hosts["a.test"].sem) != 0 {
		t.Fatal("slot leaked after cancel")
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		in string
		d  time.Duration
		ok bool
	}{
		{"3", 3 * time.Second, true},
		{" 0 ", 0, true},
		{"-1", 0, false},
		{"", 0, false},
		{"abc", 0, false},
		{"+5", 0, false},
		{"5x", 0, false},
		{" 5x", 0, false},
		{"99999999999999999999", 5 * time.Minute, true},
		{now.Add(10 * time.Second).Format(http.TimeFormat), 10 * time.Second, true},
		{now.Add(-time.Hour).Format(http.TimeFormat), 0, true},
		{"99999", 5 * time.Minute, true},
	}
	for _, c := range cases {
		d, ok := ParseRetryAfter(c.in, now)
		if d != c.d || ok != c.ok {
			t.Errorf("ParseRetryAfter(%q) = %v,%v want %v,%v", c.in, d, ok, c.d, c.ok)
		}
	}
	if d, ok := RetryDelay(http.Header{"Retry-After": {"0"}}, now); !ok || d != time.Second {
		t.Errorf("RetryDelay(0) = %v,%v want 1s", d, ok)
	}
	if d, ok := RetryDelay(http.Header{"Retry-After": {"1000"}}, now); !ok || d != 5*time.Minute {
		t.Errorf("RetryDelay(1000) = %v,%v want 5m", d, ok)
	}
	if _, ok := RetryDelay(http.Header{}, now); ok {
		t.Error("RetryDelay without header should not be ok")
	}
}

func TestPerHostConcurrencyCap(t *testing.T) {
	var cur, peak atomic.Int32
	var started atomic.Int32
	release := make(chan struct{})
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		started.Add(1)
		<-release
		cur.Add(-1)
		return resp(r, 200, "x", nil), nil
	}))

	const total = 9
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// Distinct URLs so nothing is coalesced.
			rp, err := get(t, tr, context.Background(), "GET", "http://a.test/"+string(rune('a'+i)))
			if err != nil {
				t.Error(err)
				return
			}
			io.Copy(io.Discard, rp.Body)
			rp.Body.Close()
		}(i)
	}
	deadline := time.Now().Add(2 * time.Second)
	for started.Load() < 8 {
		if time.Now().After(deadline) {
			t.Fatalf("only %d started", started.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	if n := started.Load(); n != 8 {
		t.Fatalf("started = %d while blocked, want 8 (9th must wait)", n)
	}

	// A different host is not limited by this host's cap.
	other := make(chan struct{})
	go func() {
		defer close(other)
		// Blocks on release too; just confirm it starts.
		rp, err := get(t, tr, context.Background(), "GET", "http://b.test/")
		if err == nil {
			rp.Body.Close()
		}
	}()
	deadline = time.Now().Add(2 * time.Second)
	for started.Load() < 9 {
		if time.Now().After(deadline) {
			t.Fatal("other host was blocked by a.test cap")
		}
		time.Sleep(5 * time.Millisecond)
	}

	close(release)
	wg.Wait()
	<-other
	if p := peak.Load(); p > 9 { // 8 for a.test + 1 for b.test
		t.Fatalf("peak = %d", p)
	}
	if n := started.Load(); n != total+1 {
		t.Fatalf("started = %d, want %d", n, total+1)
	}
}

func TestSlotHeldUntilBodyClosed(t *testing.T) {
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		return resp(r, 200, "x", nil), nil
	}))
	tr.perHost = 1
	rp, err := get(t, tr, context.Background(), "GET", "http://a.test/1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := get(t, tr, ctx, "GET", "http://a.test/2"); err == nil {
		t.Fatal("second request should wait for the slot")
	}
	rp.Body.Close()
	rp.Body.Close() // idempotent
	doClose(t, tr, "http://a.test/3")
}

func getH(t *testing.T, rt http.RoundTripper, ctx context.Context, method, url string, hdr http.Header) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	return rt.RoundTrip(req)
}

// waitFollowers blocks until n followers are attached to in-flight calls.
func waitFollowers(t *testing.T, tr *Transport, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		tr.mu.Lock()
		got := 0
		for _, c := range tr.calls {
			got += c.followers
		}
		tr.mu.Unlock()
		if got == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("followers = %d, want %d", got, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// assertNotCoalesced runs two concurrent GETs of one URL with the given
// headers and requires that the base sees both.
func assertNotCoalesced(t *testing.T, h1, h2 http.Header) {
	t.Helper()
	var calls atomic.Int32
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		<-gate
		return resp(r, 200, "x", nil), nil
	}))
	var wg sync.WaitGroup
	for _, h := range []http.Header{h1, h2} {
		wg.Add(1)
		go func(h http.Header) {
			defer wg.Done()
			rp, err := getH(t, tr, context.Background(), "GET", "http://a.test/x", h)
			if err != nil {
				t.Error(err)
				return
			}
			io.Copy(io.Discard, rp.Body)
			rp.Body.Close()
		}(h)
	}
	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("base calls = %d, want 2 (not coalesced)", calls.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	open()
	wg.Wait()
	if n := calls.Load(); n != 2 {
		t.Fatalf("base calls = %d, want 2", n)
	}
}

func TestDifferentAcceptNotCoalesced(t *testing.T) {
	assertNotCoalesced(t, http.Header{"Accept": {"text/html"}}, http.Header{"Accept": {"application/json"}})
}

func TestRangeNotCoalesced(t *testing.T) {
	assertNotCoalesced(t, http.Header{"Range": {"bytes=0-9"}}, nil)
}

func TestCredentialedAndConditionalNotCoalesced(t *testing.T) {
	for _, name := range uncoalescableHeaders {
		h := http.Header{}
		h.Set(name, "v") // canonical key, as real requests carry
		assertNotCoalesced(t, h, h)
	}
}

func TestEventStreamNotCoalesced(t *testing.T) {
	h := http.Header{"Accept": {"text/event-stream"}}
	assertNotCoalesced(t, h, h)
}

func TestLeaderErrorPropagatesToFollowers(t *testing.T) {
	var calls atomic.Int32
	gate := make(chan struct{})
	boom := errors.New("boom")
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		<-gate
		return nil, boom
	}))
	errs := make(chan error, 2)
	run := func() {
		_, err := get(t, tr, context.Background(), "GET", "http://a.test/x")
		errs <- err
	}
	go run()
	for calls.Load() < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	go run()
	waitFollowers(t, tr, 1)
	close(gate)
	for i := 0; i < 2; i++ {
		if err := <-errs; err == nil {
			t.Fatalf("caller %d got no error", i)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("base calls = %d, want 1", n)
	}
}

func TestEventStreamsDoNotTakeSlots(t *testing.T) {
	var started atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(release) }) }
	defer open()
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		if isEventStream(r) {
			started.Add(1)
			<-release
		}
		return resp(r, 200, "x", nil), nil
	}))
	const streams = 9 // more than the per-host cap
	var wg sync.WaitGroup
	for i := 0; i < streams; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rp, err := getH(t, tr, context.Background(), "GET", "http://a.test/s"+string(rune('a'+i)),
				http.Header{"Accept": {"text/event-stream"}})
			if err != nil {
				t.Error(err)
				return
			}
			rp.Body.Close()
		}(i)
	}
	deadline := time.Now().Add(2 * time.Second)
	for started.Load() < streams {
		if time.Now().After(deadline) {
			t.Fatalf("only %d streams started", started.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	// A normal request to the same host still gets a slot.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rp, err := get(t, tr, ctx, "GET", "http://a.test/normal")
	if err != nil {
		t.Fatalf("normal GET blocked behind streams: %v", err)
	}
	rp.Body.Close()
	open()
	wg.Wait()
}

func TestCoalescedHEADKeepsContentLength(t *testing.T) {
	var calls atomic.Int32
	gate := make(chan struct{})
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		<-gate
		rp := resp(r, 200, "", nil)
		rp.ContentLength = 1234
		return rp, nil
	}))
	lengths := make(chan int64, 2)
	run := func() {
		rp, err := get(t, tr, context.Background(), "HEAD", "http://a.test/x")
		if err != nil {
			t.Error(err)
			lengths <- -1
			return
		}
		rp.Body.Close()
		lengths <- rp.ContentLength
	}
	go run()
	for calls.Load() < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	go run()
	waitFollowers(t, tr, 1)
	close(gate)
	for i := 0; i < 2; i++ {
		if n := <-lengths; n != 1234 {
			t.Fatalf("ContentLength = %d, want 1234", n)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("base calls = %d, want 1", n)
	}
}

func TestCooldownWaitDoesNotHoldSlot(t *testing.T) {
	var calls atomic.Int32
	tr := NewTransport(cooldownBase(http.Header{"Retry-After": {"1"}}, &calls))
	tr.perHost = 1
	doClose(t, tr, "http://a.test/1") // 429: a.test cools down for ~1s

	done := make(chan error, 1)
	go func() {
		rp, err := get(t, tr, context.Background(), "GET", "http://a.test/2")
		if err == nil {
			rp.Body.Close()
		}
		done <- err
	}()
	time.Sleep(150 * time.Millisecond) // the request is now waiting out the cooldown

	tr.mu.Lock()
	held := len(tr.hosts["a.test"].sem)
	tr.mu.Unlock()
	if held != 0 {
		t.Fatalf("waiting request holds %d slot(s)", held)
	}
	select {
	case err := <-done:
		t.Fatalf("request finished during cooldown: %v", err)
	default:
	}

	// Another host proceeds meanwhile.
	start := time.Now()
	doClose(t, tr, "http://b.test/1")
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("other host waited %v", d)
	}

	// After the cooldown expires the waiting request proceeds.
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("waiting request did not proceed after cooldown")
	}
}

// rwBody is an upgraded connection's body: readable and writable.
type rwBody struct{ io.Reader }

func (rwBody) Write(p []byte) (int, error) { return len(p), nil }
func (rwBody) Close() error                { return nil }

func TestUpgradeResponseBodyNotWrapped(t *testing.T) {
	raw := rwBody{Reader: strings.NewReader("")}
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusSwitchingProtocols,
			Status:     http.StatusText(http.StatusSwitchingProtocols),
			Header:     http.Header{},
			Body:       raw,
			Request:    r,
		}, nil
	}))
	req, err := http.NewRequest(http.MethodGet, "http://example.com/socket", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	res, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	// A WebSocket client needs the body as an io.ReadWriteCloser; the
	// slot wrapper would hide the Write method.
	if _, ok := res.Body.(io.ReadWriteCloser); !ok {
		t.Fatalf("101 body wrapped as %T, want the raw ReadWriteCloser", res.Body)
	}
}

func TestFailedUpgradeResponseBodyWrapped(t *testing.T) {
	// An upgrade request answered with an ordinary status is a normal
	// response and keeps the slot-releasing wrapper.
	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		return resp(r, http.StatusUpgradeRequired, "nope", nil), nil
	}))
	req, err := http.NewRequest(http.MethodGet, "http://example.com/socket", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Upgrade", "websocket")
	res, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if _, ok := res.Body.(*slotBody); !ok {
		t.Fatalf("426 body is %T, want *slotBody", res.Body)
	}
}

func TestNilBaseAndNewClient(t *testing.T) {
	if NewTransport(nil).base != http.DefaultTransport {
		t.Fatal("nil base should be http.DefaultTransport")
	}
	if _, ok := NewClient().Transport.(*Transport); !ok {
		t.Fatal("NewClient transport is not *Transport")
	}
}

func TestRoundTripRecordsTimingCounters(t *testing.T) {
	rec := loadprofile.New()
	loadprofile.SetActive(rec)
	defer loadprofile.SetActive(nil)

	tr := NewTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		return resp(r, 200, "ok", nil), nil
	}))
	r, err := get(t, tr, context.Background(), "GET", "http://example.invalid/x")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if n := rec.Count("net.roundTrips"); n != 1 {
		t.Errorf("net.roundTrips = %d, want 1", n)
	}
	if ms := rec.Count("net.roundTripMs"); ms < 0 {
		t.Errorf("net.roundTripMs = %d, want >= 0", ms)
	}
}
