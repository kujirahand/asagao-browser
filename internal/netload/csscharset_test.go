package netload

import (
	"context"
	"golang.org/x/text/encoding/unicode"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDecodeCSS(t *testing.T) {
	cases := []struct {
		name, ct string
		raw      []byte
		docCS    string
		want     string
	}{
		{"at-charset utf8", "text/css", []byte("@charset \"UTF-8\";a{content:\"・\"}"), "", "@charset \"UTF-8\";a{content:\"・\"}"},
		{"no charset utf8", "text/css", []byte("a{content:\"・\"}"), "", "a{content:\"・\"}"},
		{"bom", "text/css", []byte("\xEF\xBB\xBFa{content:\"・\"}"), "", "a{content:\"・\"}"},
		{"header sjis", "text/css; charset=Shift_JIS", []byte("a{content:\"\x81\x45\"}"), "", "a{content:\"・\"}"},
		{"at-charset sjis", "text/css", []byte("@charset \"Shift_JIS\";a{content:\"\x81\x45\"}"), "", "@charset \"Shift_JIS\";a{content:\"・\"}"},
		{"header wins over at-charset", "text/css; charset=UTF-8", []byte("@charset \"Shift_JIS\";a{content:\"・\"}"), "", "@charset \"Shift_JIS\";a{content:\"・\"}"},
		{"at-charset utf-16 means utf-8", "text/css", []byte("@charset \"UTF-16\";a{content:\"・\"}"), "", "@charset \"UTF-16\";a{content:\"・\"}"},
		{"doc charset sjis", "text/css", []byte("a{content:\"\x81\x45\"}"), "shift-jis", "a{content:\"・\"}"},
		{"at-charset wins over doc charset", "text/css", []byte("@charset \"UTF-8\";a{content:\"・\"}"), "shift-jis", "@charset \"UTF-8\";a{content:\"・\"}"},
		{"header wins over doc charset", "text/css; charset=UTF-8", []byte("a{content:\"・\"}"), "shift-jis", "a{content:\"・\"}"},
		{"utf8 doc charset keeps utf8", "text/css", []byte("a{content:\"・\"}"), "utf-8", "a{content:\"・\"}"},
		{"utf8 doc charset invalid body sniffs", "text/css", []byte("a{content:\"\x80\"}"), "utf-8", "a{content:\"€\"}"},
		{"guessed windows-1252 doc charset keeps utf8", "text/css", []byte("a{content:\"・\"}"), "windows-1252", "a{content:\"・\"}"},
		{"bom wins over doc charset", "text/css", []byte("\xEF\xBB\xBFa{content:\"・\"}"), "shift-jis", "a{content:\"・\"}"},
	}
	for _, c := range cases {
		if got := string(decodeCSS(c.raw, c.ct, c.docCS)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDecodeCSSUTF16AndInvalidHeader(t *testing.T) {
	want := `a{content:"・"}`
	for _, tc := range []struct {
		name  string
		order unicode.Endianness
		bom   unicode.BOMPolicy
		ct    string
	}{
		{"le bom overrides header", unicode.LittleEndian, unicode.UseBOM, "text/css; charset=shift_jis"},
		{"be bom overrides header", unicode.BigEndian, unicode.UseBOM, "text/css; charset=shift_jis"},
		{"header utf16le", unicode.LittleEndian, unicode.IgnoreBOM, "text/css; charset=utf-16le"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := unicode.UTF16(tc.order, tc.bom).NewEncoder().Bytes([]byte(want))
			if err != nil {
				t.Fatal(err)
			}
			if got := string(decodeCSS(raw, tc.ct, "")); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
	raw := []byte("@charset \"Shift_JIS\";a{content:\"\x81\x45\"}")
	if got := string(decodeCSS(raw, "text/css; charset=unknown-encoding", "")); !strings.Contains(got, "・") {
		t.Fatalf("invalid header should fall back to @charset: %q", got)
	}
}

func TestFetchCSSDecodedSizeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=windows-1252")
		w.Write([]byte{0x80, 0x80, 0x80, 0x80})
	}))
	defer srv.Close()
	_, _, _, err := fetchText(context.Background(), srv.Client(), srv.URL, CacheDefault, "", "", "", 5)
	if err == nil || !strings.Contains(err.Error(), "body exceeds") {
		t.Fatalf("expected decoded size error, got %v", err)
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
	got, _, _, err := fetchText(context.Background(), srv.Client(), srv.URL+"/style.css", CacheDefault, "", "", "", maxResBytes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "content:\"・\"") {
		t.Errorf("fetched CSS garbled: tail = %q", got[len(got)-32:])
	}
}

// A stylesheet with no BOM, header charset or @charset takes the
// encoding of the document that references it, whatever its
// Content-Type says (Issue #722).
func TestLoadCSSInheritsDocCharset(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=Shift_JIS")
		w.Write([]byte("<link rel=\"stylesheet\" href=\"/s.css\"><p>\x82\xa0</p>"))
	})
	mux.HandleFunc("/s.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("a::before{content:\"\x81\x45\"}"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
	b, _ := os.ReadFile(doc.Path)
	if !strings.Contains(string(b), "content:\"・\"") {
		t.Errorf("stylesheet garbled: %s", b)
	}
	if !strings.Contains(string(b), "<p>あ</p>") {
		t.Errorf("document body garbled: %s", b)
	}
}

// A document with no declared encoding leaves the loader with the
// guessed "windows-1252" as its charset. That guess must not be
// inherited by a UTF-8 stylesheet (regression guard for Issue #722).
func TestLoadCSSUTF8WithGuessedDocCharset(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<link rel=\"stylesheet\" href=\"/s.css\"><p>x</p>"))
	})
	mux.HandleFunc("/s.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Write([]byte("a::before{content:\"・\"}"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	b, _ := os.ReadFile(doc.Path)
	if !strings.Contains(string(b), "content:\"・\"") {
		t.Errorf("stylesheet garbled by guessed doc charset: %s", b)
	}
}
