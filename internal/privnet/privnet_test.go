package privnet

import (
	"context"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestPolicyCheck(t *testing.T) {
	lookup := fakeLookup(map[string][]net.IP{
		"example.com":      {net.ParseIP("93.184.216.34")},
		"rebind.test":      {net.ParseIP("93.184.216.34"), net.ParseIP("192.168.1.44")},
		"public.test":      {net.ParseIP("93.184.216.34")},
		"printer.local":    {net.ParseIP("192.168.1.50")},
		"private-doc.test": {net.ParseIP("192.168.1.20")},
		"mixed-doc.test":   {net.ParseIP("93.184.216.34"), net.ParseIP("192.168.1.20")},
	})

	tests := []struct {
		name   string
		doc    string
		target string
		allow  []string
		block  bool
	}{
		{
			name:   "loopback blocked",
			doc:    "https://example.com",
			target: "http://127.0.0.1:8080",
			block:  true,
		},
		{
			name:   "rfc1918 192 blocked",
			doc:    "https://example.com",
			target: "http://192.168.1.1",
			block:  true,
		},
		{
			name:   "rfc1918 10 blocked",
			doc:    "https://example.com",
			target: "http://10.0.0.5",
			block:  true,
		},
		{
			name:   "ipv6 loopback blocked",
			doc:    "https://example.com",
			target: "http://[::1]/",
			block:  true,
		},
		{
			name:   "link local blocked",
			doc:    "https://example.com",
			target: "http://169.254.1.1",
			block:  true,
		},
		{
			name:   "dns rebinding blocked",
			doc:    "https://example.com",
			target: "http://rebind.test",
			block:  true,
		},
		{
			name:   "public resolved hostname allowed",
			doc:    "https://example.com",
			target: "http://public.test",
		},
		{
			name:   "private document allowed",
			doc:    "http://192.168.1.20",
			target: "http://127.0.0.1",
		},
		{
			name:   "mixed resolved document is not local",
			doc:    "http://mixed-doc.test",
			target: "http://127.0.0.1",
			block:  true,
		},
		{
			name:   "file document allowed",
			doc:    "file:///tmp/page.html",
			target: "http://127.0.0.1",
		},
		{
			name:   "allow exact port",
			doc:    "https://example.com",
			target: "http://127.0.0.1:8080",
			allow:  []string{"127.0.0.1:8080"},
		},
		{
			name:   "allow exact port rejects other port",
			doc:    "https://example.com",
			target: "http://127.0.0.1:9090",
			allow:  []string{"127.0.0.1:8080"},
			block:  true,
		},
		{
			name:   "allow cidr",
			doc:    "https://example.com",
			target: "http://192.168.1.9",
			allow:  []string{"192.168.1.0/24"},
		},
		{
			name:   "cidr rejects outside network",
			doc:    "https://example.com",
			target: "http://192.168.2.9",
			allow:  []string{"192.168.1.0/24"},
			block:  true,
		},
		{
			name:   "allow hostname",
			doc:    "https://example.com",
			target: "http://printer.local",
			allow:  []string{"printer.local"},
		},
		{
			name:   "public target allowed",
			doc:    "https://example.com",
			target: "http://93.184.216.34",
		},
		{
			name:   "ftp out of scope",
			doc:    "https://example.com",
			target: "ftp://127.0.0.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := mustURL(t, tt.doc)
			target := mustURL(t, tt.target)
			policy := &Policy{Allow: tt.allow, Lookup: lookup}

			err := policy.Check(doc, target)
			if tt.block && err == nil {
				t.Fatal("Check() allowed a request that should be blocked")
			}
			if !tt.block && err != nil {
				t.Fatalf("Check() blocked an allowed request: %v", err)
			}
		})
	}
}

func TestPolicyCheckNilDocument(t *testing.T) {
	// A nil document is fail-closed (Issue #251): only public
	// destinations are permitted.
	policy := &Policy{Lookup: fakeLookup(map[string][]net.IP{
		"example.com": {net.ParseIP("93.184.216.34")},
	})}
	if err := policy.Check(nil, mustURL(t, "http://127.0.0.1:8080")); err == nil {
		t.Fatal("Check(nil, loopback) allowed a request that should be blocked")
	}
	if err := policy.Check(nil, mustURL(t, "http://example.com")); err != nil {
		t.Fatalf("Check(nil, public) blocked an allowed request: %v", err)
	}
}

func TestLoadAllowListInvalidEntry(t *testing.T) {
	// One unparsable entry invalidates the whole list, as documented,
	// so a broken setting never widens access by accident.
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := "[security]\nallow_private_network = [\"127.0.0.1:8080\", \"http://not-a-host\"]\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAllowList(path); err == nil {
		t.Fatal("LoadAllowList() accepted an invalid entry")
	}

	valid := "[security]\nallow_private_network = [\"[::1]:8080\", \"::1\", \"printer.local\", \"localhost:3000\"]\n"
	if err := os.WriteFile(path, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	allow, err := LoadAllowList(path)
	if err != nil {
		t.Fatalf("LoadAllowList(valid) = %v", err)
	}
	if len(allow) != 4 {
		t.Fatalf("LoadAllowList(valid) = %#v, want 4 entries", allow)
	}
}

func TestLoadAllowList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := "[security]\nallow_private_network = [\"127.0.0.1:8080\", \"192.168.1.0/24\"]\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	allow, err := LoadAllowList(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(allow) != 2 || allow[0] != "127.0.0.1:8080" || allow[1] != "192.168.1.0/24" {
		t.Fatalf("LoadAllowList() = %#v", allow)
	}

	missing, err := LoadAllowList(filepath.Join(dir, "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("LoadAllowList(missing) = %#v, want empty", missing)
	}
}

func TestIsPrivateIP(t *testing.T) {
	tests := []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.0.1", true},
		{"169.254.1.1", true},
		{"::1", true},
		{"fe80::1", true},
		{"0.0.0.0", true},
		{"93.184.216.34", false},
	}

	for _, tt := range tests {
		if got := IsPrivateIP(net.ParseIP(tt.ip)); got != tt.want {
			t.Errorf("IsPrivateIP(%q) = %v, want %v", tt.ip, got, tt.want)
		}
	}
}

func fakeLookup(values map[string][]net.IP) LookupFunc {
	return func(_ context.Context, host string) ([]net.IP, error) {
		return values[host], nil
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()

	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", raw, err)
	}
	return u
}
