// Package reqguard provides a shared request safety valve as an
// http.RoundTripper wrapper: identical in-flight GET/HEAD requests are
// coalesced, a 429 response puts its host in a cooldown, and the number
// of concurrent network requests per host is capped.
package reqguard

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

const (
	// maxPerHost is the default cap of in-flight network requests per host.
	maxPerHost = 8
	// maxShareBytes is the largest body buffered for coalesced followers.
	maxShareBytes = 32 << 20

	defaultCooldown = 5 * time.Second
	minCooldown     = time.Second
	maxCooldown     = 5 * time.Minute
)

// call is one in-flight coalescable request.
type call struct {
	done      chan struct{}
	followers int // guarded by Transport.mu

	// Set before done is closed. shared is false when the leader failed
	// or its body was too large to buffer; followers then fetch on
	// their own.
	shared bool
	// err is the leader's network error. Followers return it instead of
	// fetching again, unless it is a context error (the leader's own
	// cancellation says nothing about the followers' requests).
	err    error
	status string
	code   int
	proto  string
	major  int
	minor  int
	header http.Header
	body   []byte

	contentLength int64
	trailer       http.Header
}

type hostState struct {
	sem           chan struct{}
	cooldownUntil time.Time
}

// Transport wraps a base RoundTripper with in-flight coalescing of
// identical GET/HEAD requests, a per-host cooldown after 429 responses,
// and a per-host concurrency cap. Create it with NewTransport.
type Transport struct {
	base http.RoundTripper

	perHost         int
	defaultCooldown time.Duration
	minCooldown     time.Duration
	maxCooldown     time.Duration
	shareLimit      int64

	mu    sync.Mutex
	calls map[string]*call
	hosts map[string]*hostState
}

// NewTransport returns a guarded transport over base. A nil base means
// http.DefaultTransport.
func NewTransport(base http.RoundTripper) *Transport {
	if base == nil {
		base = http.DefaultTransport
	}
	return &Transport{
		base:            base,
		perHost:         maxPerHost,
		defaultCooldown: defaultCooldown,
		minCooldown:     minCooldown,
		maxCooldown:     maxCooldown,
		shareLimit:      maxShareBytes,
		calls:           map[string]*call{},
		hosts:           map[string]*hostState{},
	}
}

// NewClient returns an http.Client using a guarded default transport.
func NewClient() *http.Client {
	return &http.Client{Transport: NewTransport(http.DefaultTransport)}
}

// ParseRetryAfter parses a Retry-After value (delta-seconds or
// HTTP-date) into a delay. ok is false if v is missing or invalid.
// Dates in the past give a zero delay.
func ParseRetryAfter(v string, now time.Time) (d time.Duration, ok bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if isDigits(v) {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n > int64(maxCooldown/time.Second) {
			// Out of int64 range is certainly beyond the cap.
			return maxCooldown, true
		}
		return time.Duration(n) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		if d = t.Sub(now); d < 0 {
			d = 0
		}
		return d, true
	}
	return 0, false
}

// isDigits reports whether s is a non-empty run of ASCII digits.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// RetryDelay returns the Retry-After delay of a 429 response header,
// clamped to [1s, 5min]. ok is false if the header is missing or invalid.
func RetryDelay(h http.Header, now time.Time) (time.Duration, bool) {
	d, ok := ParseRetryAfter(h.Get("Retry-After"), now)
	if !ok {
		return 0, false
	}
	return clamp(d, minCooldown, maxCooldown), true
}

func clamp(d, lo, hi time.Duration) time.Duration {
	if d < lo {
		return lo
	}
	if d > hi {
		return hi
	}
	return d
}

// RoundTrip implements http.RoundTripper.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	defer func() {
		loadprofile.Count("net.roundTrips")
		loadprofile.AddCount("net.roundTripMs", time.Since(start).Milliseconds())
	}()
	if !coalescable(req) {
		return t.network(req)
	}
	key := req.Method + "\n" + req.URL.String() +
		"\nAccept: " + req.Header.Get("Accept") +
		"\nAccept-Language: " + req.Header.Get("Accept-Language")

	t.mu.Lock()
	if c, ok := t.calls[key]; ok {
		c.followers++
		t.mu.Unlock()
		select {
		case <-c.done:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		if c.shared {
			return c.response(req), nil
		}
		if c.err != nil && !errors.Is(c.err, context.Canceled) && !errors.Is(c.err, context.DeadlineExceeded) {
			return nil, c.err
		}
		return t.network(req)
	}
	c := &call{done: make(chan struct{})}
	t.calls[key] = c
	t.mu.Unlock()

	resp, err := t.network(req)

	t.mu.Lock()
	delete(t.calls, key) // later requests start a new call
	n := c.followers
	t.mu.Unlock()

	if err != nil || n == 0 {
		c.err = err
		close(c.done) // c.shared is false: no follower will use it
		return resp, err
	}

	// Followers are waiting: buffer the body for everyone.
	data, rest, err := readLimited(resp.Body, t.shareLimit)
	if err != nil {
		resp.Body.Close()
		c.err = err
		close(c.done)
		return nil, err
	}
	if rest != nil {
		// Too large to share: followers fetch on their own.
		resp.Body = &joinedBody{Reader: io.MultiReader(bytes.NewReader(data), rest), closer: resp.Body}
		close(c.done)
		return resp, nil
	}
	resp.Body.Close()
	c.status, c.code = resp.Status, resp.StatusCode
	c.proto, c.major, c.minor = resp.Proto, resp.ProtoMajor, resp.ProtoMinor
	c.header = resp.Header.Clone()
	c.body = data
	c.contentLength = resp.ContentLength
	c.trailer = resp.Trailer.Clone()
	c.shared = true
	close(c.done)
	return c.response(req), nil
}

// uncoalescableHeaders are request headers that make a response specific
// to one request (conditional, ranged or credentialed), so it must not be
// handed to another caller.
var uncoalescableHeaders = []string{
	"Range", "Authorization", "Cookie",
	"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since",
	"If-Range", "Last-Event-ID",
}

func coalescable(req *http.Request) bool {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}
	if req.Body != nil && req.Body != http.NoBody {
		return false
	}
	if isEventStream(req) {
		return false
	}
	// A WebSocket handshake hands over the connection itself, so its
	// response can never be buffered and shared.
	if req.Header.Get("Upgrade") != "" {
		return false
	}
	for _, h := range uncoalescableHeaders {
		if req.Header.Get(h) != "" {
			return false
		}
	}
	return true
}

// isEventStream reports whether req asks for a Server-Sent Events stream.
func isEventStream(req *http.Request) bool {
	return strings.Contains(strings.ToLower(req.Header.Get("Accept")), "text/event-stream")
}

// response builds a fresh response from the buffered result.
func (c *call) response(req *http.Request) *http.Response {
	return &http.Response{
		Status:        c.status,
		StatusCode:    c.code,
		Proto:         c.proto,
		ProtoMajor:    c.major,
		ProtoMinor:    c.minor,
		Header:        c.header.Clone(),
		Body:          io.NopCloser(bytes.NewReader(c.body)),
		ContentLength: c.contentLength,
		Trailer:       c.trailer.Clone(),
		Request:       req,
	}
}

// readLimited reads up to limit bytes. If more remain, rest is the
// reader for the remainder (the bytes already read are in data).
func readLimited(r io.Reader, limit int64) (data []byte, rest io.Reader, err error) {
	data, err = io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(data)) > limit {
		return data, r, nil
	}
	return data, nil, nil
}

type joinedBody struct {
	io.Reader
	closer io.Closer
}

func (b *joinedBody) Close() error { return b.closer.Close() }

func (t *Transport) host(key string) *hostState {
	h := t.hosts[key]
	if h == nil {
		h = &hostState{sem: make(chan struct{}, t.perHost)}
		t.hosts[key] = h
	}
	return h
}

// network performs the real request under the host's cooldown and
// concurrency cap. Event streams are long-lived, so they observe the
// cooldown but never take a concurrency slot.
func (t *Transport) network(req *http.Request) (*http.Response, error) {
	ctx := req.Context()

	t.mu.Lock()
	h := t.host(req.URL.Host)
	t.mu.Unlock()

	// Wait out any cooldown (it may be extended while waiting) before
	// taking a slot, so waiting requests do not hold slots.
	for {
		t.mu.Lock()
		wait := time.Until(h.cooldownUntil)
		t.mu.Unlock()
		if wait <= 0 {
			break
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		}
	}

	release := func() {}
	if !isEventStream(req) {
		select {
		case h.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		var once sync.Once
		release = func() { once.Do(func() { <-h.sem }) }
	}

	resp, err := t.base.RoundTrip(req)
	if err != nil {
		release()
		return nil, err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		d, ok := ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
		if !ok {
			d = t.defaultCooldown
		}
		d = clamp(d, t.minCooldown, t.maxCooldown)
		until := time.Now().Add(d)
		t.mu.Lock()
		if until.After(h.cooldownUntil) {
			h.cooldownUntil = until
		}
		t.mu.Unlock()
	}
	if resp.StatusCode == http.StatusSwitchingProtocols && req.Header.Get("Upgrade") != "" {
		// A protocol upgrade (WebSocket) hands the raw connection to
		// the caller: the body is an io.ReadWriteCloser, and wrapping
		// it would hide that. The connection is long-lived, so release
		// the host slot now instead of when the body closes.
		release()
		return resp, nil
	}
	resp.Body = &slotBody{ReadCloser: resp.Body, release: release}
	return resp, nil
}

// slotBody releases the host slot when the body is closed.
type slotBody struct {
	io.ReadCloser
	release func()
}

func (b *slotBody) Close() error {
	err := b.ReadCloser.Close()
	b.release()
	return err
}
