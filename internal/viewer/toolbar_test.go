//go:build browser

package viewer

import "testing"

func TestNormalizeLocation(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"https://example.com/a", "https://example.com/a", true},
		{"http://127.0.0.1:8944/", "http://127.0.0.1:8944/", true},
		{"/tmp/page.html", "/tmp/page.html", true},
		{"./rel.html", "./rel.html", true},
		{"../up.html", "../up.html", true},
		{"example.com", "https://example.com", true},
		{"example.com/path?q=1", "https://example.com/path?q=1", true},
		{"page.html", "page.html", true}, // no dot-less host: taken as a path
		{"  example.com  ", "https://example.com", true},
	}
	for _, c := range cases {
		got, ok := normalizeLocation(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("normalizeLocation(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
