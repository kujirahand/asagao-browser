package netload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeCSS(t *testing.T) {
	cases := []struct {
		name, ct string
		raw      []byte
		want     string
	}{
		{"at-charset utf8", "text/css", []byte("@charset \"UTF-8\";a{content:\"・\"}"), "@charset \"UTF-8\";a{content:\"・\"}"},
		{"no charset utf8", "text/css", []byte("a{content:\"・\"}"), "a{content:\"・\"}"},
		{"bom", "text/css", []byte("\xEF\xBB\xBFa{content:\"・\"}"), "a{content:\"・\"}"},
		{"header sjis", "text/css; charset=Shift_JIS", []byte("a{content:\"\x81\x45\"}"), "a{content:\"・\"}"},
		{"at-charset sjis", "text/css", []byte("@charset \"Shift_JIS\";a{content:\"\x81\x45\"}"), "@charset \"Shift_JIS\";a{content:\"・\"}"},
		{"header wins over at-charset", "text/css; charset=UTF-8", []byte("@charset \"Shift_JIS\";a{content:\"・\"}"), "@charset \"Shift_JIS\";a{content:\"・\"}"},
		{"at-charset utf-16 means utf-8", "text/css", []byte("@charset \"UTF-16\";a{content:\"・\"}"), "@charset \"UTF-16\";a{content:\"・\"}"},
	}
	for _, c := range cases {
		if got := string(decodeCSS(c.raw, c.ct)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// The Yahoo! JAPAN garbling happened on a large stylesheet whose first
// non-ASCII bytes sit past the 1024-byte preview the HTML sniffing
// reads: @charset must decide the decoding through the fetch path, not
// the preview.
func TestFetchTextCSSAtCharsetBeyondPreview(t *testing.T) {
	body := "@charset \"UTF-8\";\n/*" + strings.Repeat("x", 2048) + "*/a{content:\"・\"}"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Write([]byte(body))
	}))
	defer srv.Close()
	got, _, _, err := fetchText(context.Background(), srv.Client(), srv.URL+"/style.css", CacheDefault, "", "", maxResBytes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "content:\"・\"") {
		t.Errorf("fetched CSS garbled: tail = %q", got[len(got)-32:])
	}
}
