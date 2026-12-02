package httpcache

import (
	"net/http"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func hdr(kv ...string) http.Header {
	h := http.Header{}
	for i := 0; i < len(kv); i += 2 {
		h.Add(kv[i], kv[i+1])
	}
	return h
}

func date(t time.Time) string { return t.UTC().Format(http.TimeFormat) }

func TestStorable(t *testing.T) {
	tests := []struct {
		name   string
		method string
		req    http.Header
		resp   http.Header
		status int
		want   bool
	}{
		{"plain GET", "GET", nil, nil, 200, true},
		{"POST", "POST", nil, nil, 200, false},
		{"HEAD", "HEAD", nil, nil, 200, false},
		{"Authorization", "GET", hdr("Authorization", "Bearer x"), nil, 200, false},
		{"request no-store", "GET", hdr("Cache-Control", "no-store"), nil, 200, false},
		{"response no-store", "GET", nil, hdr("Cache-Control", "max-age=60, no-store"), 200, false},
		{"response No-Store mixed case", "GET", nil, hdr("Cache-Control", "No-Store"), 200, false},
		{"no-cache is storable", "GET", nil, hdr("Cache-Control", "no-cache"), 200, true},
		{"must-revalidate is storable", "GET", nil, hdr("Cache-Control", "max-age=60, must-revalidate"), 200, true},
		{"Vary star", "GET", nil, hdr("Vary", "*"), 200, false},
		{"Vary list with star", "GET", nil, hdr("Vary", "Accept, *"), 200, false},
		{"Vary header names", "GET", nil, hdr("Vary", "Accept-Encoding"), 200, true},
		{"partial content", "GET", nil, nil, 206, false},
		{"not modified", "GET", nil, nil, 304, false},
		{"404", "GET", nil, hdr("Cache-Control", "max-age=60"), 404, true},
	}
	for _, tt := range tests {
		if got := Storable(tt.method, tt.req, tt.resp, tt.status); got != tt.want {
			t.Errorf("%s: Storable = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestLifetime(t *testing.T) {
	tests := []struct {
		name string
		resp http.Header
		want time.Duration
		ok   bool
	}{
		{"none", nil, 0, false},
		{"max-age", hdr("Cache-Control", "max-age=60"), 60 * time.Second, true},
		{"max-age with others", hdr("Cache-Control", `public, Max-Age="90", must-revalidate`), 90 * time.Second, true},
		{"max-age zero", hdr("Cache-Control", "max-age=0"), 0, true},
		{"max-age invalid", hdr("Cache-Control", "max-age=abc"), 0, true},
		{"max-age beats Expires", hdr("Cache-Control", "max-age=10", "Date", date(t0), "Expires", date(t0.Add(time.Hour))), 10 * time.Second, true},
		{"Expires minus Date", hdr("Date", date(t0), "Expires", date(t0.Add(5*time.Minute))), 5 * time.Minute, true},
		{"Expires before Date", hdr("Date", date(t0), "Expires", date(t0.Add(-time.Minute))), 0, true},
		{"Expires invalid", hdr("Date", date(t0), "Expires", "0"), 0, true},
		{"Expires without Date", hdr("Expires", date(t0)), 0, false},
	}
	for _, tt := range tests {
		got, ok := Lifetime(tt.resp)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: Lifetime = %v, %v; want %v, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestFresh(t *testing.T) {
	sec := time.Second
	tests := []struct {
		name     string
		resp     http.Header
		storedAt time.Time
		now      time.Time
		want     bool
	}{
		{"within max-age", hdr("Cache-Control", "max-age=60"), t0, t0.Add(59 * sec), true},
		{"boundary is stale", hdr("Cache-Control", "max-age=60"), t0, t0.Add(60 * sec), false},
		{"past max-age", hdr("Cache-Control", "max-age=60"), t0, t0.Add(61 * sec), false},
		{"max-age zero", hdr("Cache-Control", "max-age=0"), t0, t0, false},
		{"no lifetime", nil, t0, t0, false},
		{"Expires fresh", hdr("Date", date(t0), "Expires", date(t0.Add(60*sec))), t0, t0.Add(59 * sec), true},
		{"Expires boundary", hdr("Date", date(t0), "Expires", date(t0.Add(60*sec))), t0, t0.Add(60 * sec), false},
		{"Age header counts", hdr("Cache-Control", "max-age=60", "Age", "30"), t0, t0.Add(29 * sec), true},
		{"Age header boundary", hdr("Cache-Control", "max-age=60", "Age", "30"), t0, t0.Add(30 * sec), false},
		{"Age already too old", hdr("Cache-Control", "max-age=60", "Age", "60"), t0, t0, false},
		{"Age invalid ignored", hdr("Cache-Control", "max-age=60", "Age", "x"), t0, t0.Add(59 * sec), true},
		{"apparent age from Date", hdr("Cache-Control", "max-age=60", "Date", date(t0.Add(-40*sec))), t0, t0.Add(19 * sec), true},
		{"apparent age boundary", hdr("Cache-Control", "max-age=60", "Date", date(t0.Add(-40*sec))), t0, t0.Add(20 * sec), false},
		{"larger of apparent and Age", hdr("Cache-Control", "max-age=60", "Date", date(t0.Add(-40*sec)), "Age", "10"), t0, t0.Add(20 * sec), false},
		{"Date in future gives zero apparent age", hdr("Cache-Control", "max-age=60", "Date", date(t0.Add(time.Hour))), t0, t0.Add(59 * sec), true},
		{"no-cache", hdr("Cache-Control", "max-age=60, no-cache"), t0, t0, false},
		{"must-revalidate still fresh", hdr("Cache-Control", "max-age=60, must-revalidate"), t0, t0.Add(10 * sec), true},
		{"clock went back", hdr("Cache-Control", "max-age=60"), t0, t0.Add(-time.Hour), true},
	}
	for _, tt := range tests {
		if got := Fresh(tt.resp, tt.storedAt, tt.now); got != tt.want {
			t.Errorf("%s: Fresh = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestLifetimeQuotedPairEscape(t *testing.T) {
	// The comma sits inside a quoted extension value (with an escaped
	// quote), so it must not split off a real max-age directive.
	h := make(http.Header)
	h.Set("Cache-Control", `extension="x\", max-age=60"`)
	if d, ok := Lifetime(h); ok || d != 0 {
		t.Errorf("Lifetime = %v, %v; want 0, false", d, ok)
	}
	// A real directive after the quoted value still parses.
	h.Set("Cache-Control", `extension="x\", y", max-age=30`)
	if d, ok := Lifetime(h); !ok || d != 30*time.Second {
		t.Errorf("Lifetime = %v, %v; want 30s, true", d, ok)
	}
}
