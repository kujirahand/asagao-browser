package netload

import "testing"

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
	}
	for _, c := range cases {
		if got := string(decodeCSS(c.raw, c.ct)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
