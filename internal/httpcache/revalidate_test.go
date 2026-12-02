package httpcache

import (
	"net/http"
	"testing"
	"time"
)

func TestMergeNotModified(t *testing.T) {
	stored := hdr("Etag", `"a"`, "Content-Type", "text/css", "Content-Length", "10",
		"Date", date(t0), "Cache-Control", "max-age=10", "Last-Modified", date(t0.Add(-time.Hour)))
	nm := hdr("Etag", `"b"`, "Content-Type", "x/y", "Content-Length", "0", "Content-Encoding", "br",
		"Last-Modified", date(t0), "Set-Cookie", "a=b", "Date", date(t0.Add(time.Minute)),
		"Cache-Control", "max-age=99", "Expires", date(t0.Add(time.Hour)))
	got := MergeNotModified(stored, nm)
	want := map[string]string{
		"Etag": `"a"`, "Content-Type": "text/css", "Content-Length": "10",
		"Date": date(t0.Add(time.Minute)), "Cache-Control": "max-age=99", "Expires": date(t0.Add(time.Hour)),
		"Last-Modified": date(t0.Add(-time.Hour)),
	}
	for k, w := range want {
		if got.Get(k) != w {
			t.Errorf("%s = %q, want %q", k, got.Get(k), w)
		}
	}
	if got.Get("Set-Cookie") != "" || got.Get("Content-Encoding") != "" {
		t.Errorf("skipped headers leaked: %v", got)
	}
	if stored.Get("Cache-Control") != "max-age=10" {
		t.Error("stored header modified")
	}
	older := MergeNotModified(stored, hdr("Date", date(t0.Add(-time.Minute))))
	if older.Get("Date") != date(t0) {
		t.Errorf("older Date replaced newer: %q", older.Get("Date"))
	}
}

func TestVaryStorable(t *testing.T) {
	tests := []struct {
		vary []string
		want bool
	}{
		{nil, true},
		{[]string{"Accept-Encoding"}, true},
		{[]string{"accept-encoding, Accept-Encoding"}, true},
		{[]string{"Accept-Language"}, false},
		{[]string{"Accept-Encoding, Accept-Language"}, false},
		{[]string{"Accept-Encoding", "Cookie"}, false},
		{[]string{"*"}, false},
	}
	for _, tt := range tests {
		h := http.Header{}
		for _, v := range tt.vary {
			h.Add("Vary", v)
		}
		if got := VaryStorable(h); got != tt.want {
			t.Errorf("VaryStorable(%v) = %v, want %v", tt.vary, got, tt.want)
		}
	}
}

func TestParseRequestControl(t *testing.T) {
	tests := []struct {
		name string
		h    http.Header
		want RequestControl
	}{
		{"none", nil, RequestControl{}},
		{"no-cache", hdr("Cache-Control", "no-cache"), RequestControl{Revalidate: true}},
		{"max-age=0", hdr("Cache-Control", "max-age=0"), RequestControl{Revalidate: true}},
		{"max-age=5", hdr("Cache-Control", "max-age=5"), RequestControl{}},
		{"no-store", hdr("Cache-Control", "No-Store"), RequestControl{NoStore: true}},
		{"pragma", hdr("Pragma", "no-cache"), RequestControl{Revalidate: true}},
		{"pragma ignored with CC", hdr("Pragma", "no-cache", "Cache-Control", "max-age=5"), RequestControl{}},
		{"max-stale any", hdr("Cache-Control", "max-stale"), RequestControl{MaxStaleAny: true}},
		{"max-stale n", hdr("Cache-Control", "max-stale=30"), RequestControl{MaxStale: 30 * time.Second}},
	}
	for _, tt := range tests {
		if got := ParseRequestControl(tt.h); got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
