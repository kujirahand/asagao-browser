package scripting

import (
	"net/url"
	"testing"
	"time"
)

func TestJSCookieStorePure(t *testing.T) {
	u, _ := url.Parse("https://sub.example.com/a/b/page")
	now := time.Unix(1000, 0).UTC()
	cs := newJSCookieStore()

	if _, _, ok := cs.setFromHeader(u, "k1=v1; Path=/a", now, nil); !ok {
		t.Fatal("failed to set k1")
	}
	if _, _, ok := cs.setFromHeader(u, "k2=v2; Domain=example.com; Path=/", now, nil); !ok {
		t.Fatal("failed to set k2")
	}
	// Cross-domain cookie must be rejected
	if _, _, ok := cs.setFromHeader(u, "evil=1; Domain=other.com", now, nil); ok {
		t.Fatal("cross-domain cookie should be rejected")
	}
	// HttpOnly must be rejected by JS
	if _, _, ok := cs.setFromHeader(u, "ho=1; HttpOnly", now, nil); ok {
		t.Fatal("HttpOnly cookie should be ignored")
	}

	got := cs.cookieHeader(u, now)
	if got != "k1=v1; k2=v2" {
		t.Fatalf("cookieHeader = %q, want %q", got, "k1=v1; k2=v2")
	}
}

func TestIDBKeyOrderAndRange(t *testing.T) {
	t1 := time.Unix(100, 0)
	t2 := time.Unix(200, 0)
	keys := []any{
		float64(-5),
		float64(0),
		float64(10),
		t1,
		t2,
		"a",
		"b",
		[]byte{1, 2},
		[]byte{1, 3},
		[]any{float64(1), "a"},
		[]any{float64(1), "b"},
	}
	for i := 0; i < len(keys)-1; i++ {
		if c := idbCompareKeys(keys[i], keys[i+1]); c != -1 {
			t.Errorf("compare(%v, %v) = %d, want -1", keys[i], keys[i+1], c)
		}
		if c := idbCompareKeys(keys[i+1], keys[i]); c != 1 {
			t.Errorf("compare(%v, %v) = %d, want 1", keys[i+1], keys[i], c)
		}
		if c := idbCompareKeys(keys[i], keys[i]); c != 0 {
			t.Errorf("compare(%v, %v) = %d, want 0", keys[i], keys[i], c)
		}
	}

	r := &idbKeyRange{lower: float64(10), upper: float64(20), hasLower: true, hasUpper: true, lowerOpen: true, upperOpen: false}
	if r.includes(float64(10)) {
		t.Error("open lower bound should exclude 10")
	}
	if !r.includes(float64(15)) || !r.includes(float64(20)) {
		t.Error("range should include 15 and 20")
	}
	if r.includes(float64(21)) {
		t.Error("range should exclude 21")
	}
}

func TestJSCookieStorePublicSuffixAndSecure(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	cs := newJSCookieStore()
	attacker, _ := url.Parse("https://attacker.com/")
	// A cookie for a public suffix must be rejected: it would
	// otherwise be sent to every origin under the suffix.
	if _, _, ok := cs.setFromHeader(attacker, "leak=1; Domain=com; Path=/", now, nil); ok {
		t.Fatal("public-suffix cookie should be rejected")
	}
	victim, _ := url.Parse("https://victim.com/")
	if got := cs.cookieHeader(victim, now); got != "" {
		t.Fatalf("cookieHeader for victim = %q, want empty", got)
	}
	// A Secure cookie must not be set from an http: page.
	httpPage, _ := url.Parse("http://example.com/")
	if _, _, ok := cs.setFromHeader(httpPage, "sec=1; Secure; Path=/", now, nil); ok {
		t.Fatal("Secure cookie from http should be rejected")
	}
	httpsPage, _ := url.Parse("https://example.com/")
	if _, _, ok := cs.setFromHeader(httpsPage, "sec=1; Secure; Path=/", now, nil); !ok {
		t.Fatal("Secure cookie from https should be accepted")
	}
	if got := cs.cookieHeader(httpsPage, now); got != "sec=1" {
		t.Fatalf("cookieHeader = %q, want sec=1", got)
	}
	if got := cs.cookieHeader(httpPage, now); got != "" {
		t.Fatalf("Secure cookie must not be sent over http, got %q", got)
	}
}
