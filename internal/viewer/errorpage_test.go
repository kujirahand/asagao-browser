//go:build browser

package viewer

import (
	"os"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/netload"
)

func TestErrorPageHTMLShowsStatus(t *testing.T) {
	err := &netload.StatusError{Status: "403 Forbidden", StatusCode: 403, URL: "https://example.jp/secret"}
	page := errorPageHTML("https://example.jp/secret", err)
	for _, want := range []string{"403 Forbidden", "http status 403 Forbidden", "https://example.jp/secret"} {
		if !strings.Contains(page, want) {
			t.Errorf("error page lacks %q:\n%s", want, page)
		}
	}
}

func TestErrorPageHTMLEscapesURL(t *testing.T) {
	page := errorPageHTML("https://example.jp/<script>", &netload.StatusError{Status: "404 Not Found", StatusCode: 404})
	if strings.Contains(page, "<script>") {
		t.Errorf("URL was not escaped:\n%s", page)
	}
	if !strings.Contains(page, "&lt;script&gt;") {
		t.Errorf("escaped URL missing:\n%s", page)
	}
}

func TestPrepareErrorPageWritesFile(t *testing.T) {
	path, pageURL, cleanup, err := prepareErrorPage("https://example.jp/x",
		&netload.StatusError{Status: "500 Internal Server Error", StatusCode: 500})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "500 Internal Server Error") {
		t.Errorf("written page lacks the status:\n%s", data)
	}
	if pageURL == nil || pageURL.Scheme != "asagao" {
		t.Errorf("pageURL = %v, want asagao: URL", pageURL)
	}
}
