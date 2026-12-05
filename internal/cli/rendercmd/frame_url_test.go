package rendercmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A page served over http with a relative iframe (e.g. src="play.php?...")
// must render; the frame used to be read as a local file and failed the
// whole page with "layout: read frame".
func TestRenderURLWithRelativeIframe(t *testing.T) {
	skipWithoutFonts(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/bbs/post.php", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><body><p>framehost</p><iframe src="play.php?mml_id=1"></iframe></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", "-settle", "20ms", srv.URL + "/bbs/post.php?mml_id=1"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if !strings.Contains(out.String(), "framehost") {
		t.Errorf("page text missing: %q", out.String())
	}
}
