package scripting

import (
	"net/url"
	"testing"
)

func TestLocationParts(t *testing.T) {
	mustParse := func(s string) *url.URL {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	tests := []struct {
		in   *url.URL
		want locationParts
	}{
		{mustParse("https://Example.com:443/a/b?x=1#top"), locationParts{
			Href: "https://example.com/a/b?x=1#top", Protocol: "https:", Host: "example.com",
			Hostname: "example.com", Port: "", Pathname: "/a/b", Search: "?x=1", Hash: "#top",
			Origin: "https://example.com"}},
		{mustParse("http://localhost:8080"), locationParts{
			Href: "http://localhost:8080/", Protocol: "http:", Host: "localhost:8080",
			Hostname: "localhost", Port: "8080", Pathname: "/", Origin: "http://localhost:8080"}},
		{mustParse("http://[::1]:3000/p"), locationParts{
			Href: "http://[::1]:3000/p", Protocol: "http:", Host: "[::1]:3000",
			Hostname: "[::1]", Port: "3000", Pathname: "/p", Origin: "http://[::1]:3000"}},
		{&url.URL{Scheme: "file", Path: "/tmp/a b.html"}, locationParts{
			Href: "file:///tmp/a%20b.html", Protocol: "file:", Pathname: "/tmp/a%20b.html", Origin: "null"}},
		{nil, locationParts{Href: "about:blank", Protocol: "about:", Pathname: "blank", Origin: "null"}},
	}
	for _, tt := range tests {
		if got := newLocationParts(tt.in); got != tt.want {
			t.Errorf("newLocationParts(%v)\n got %+v\nwant %+v", tt.in, got, tt.want)
		}
	}
}
