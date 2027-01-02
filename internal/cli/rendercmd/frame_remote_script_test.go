//go:build asagao_js

package rendercmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A remote iframe document that builds its content with a script (the
// widget.php pattern) is drawn after the script ran in the frame's context
// (Issue #817).
func TestRenderURLWithRemoteIframeScript(t *testing.T) {
	skipWithoutFonts(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/host.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// Wide enough for the scripted line not to wrap in any font: a
		// wrapped second line falls outside the frame and is not drawn.
		io.WriteString(w, `<html><body><p>framehost</p><iframe src="/widget/child.html?id=1" width="600" height="100"></iframe></body></html>`)
	})
	mux.HandleFunc("/widget/child.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><p id="t">staticchildtext</p><script src="build.js"></script></body></html>`)
	})
	mux.HandleFunc("/widget/build.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		io.WriteString(w, `var p = document.createElement('p');
p.textContent = 'scriptedchildtext ' + location.pathname;
document.body.appendChild(p);`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", "-settle", "150ms", "-timeout", "5s", srv.URL + "/host.html"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	got := out.String()
	for _, want := range []string{"framehost", "staticchildtext", "scriptedchildtext", "/widget/child.html"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q: %q", want, got)
		}
	}
}

// A value a frame script sets through the value property (not an
// attribute) must still be drawn: the executed frame tree is serialized
// for layout, so the live form state has to be folded back into it.
func TestRenderURLWithRemoteIframeFormValue(t *testing.T) {
	skipWithoutFonts(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/host.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><iframe src="/child.html" width="300" height="100"></iframe></body></html>`)
	})
	mux.HandleFunc("/child.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><textarea id="t"></textarea><script>
document.getElementById('t').value = 'framesetvalue';
</script></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", "-settle", "150ms", "-timeout", "5s", srv.URL + "/host.html"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if !strings.Contains(out.String(), "framesetvalue") {
		t.Errorf("output missing frame textarea value: %q", out.String())
	}
}

// A srcdoc frame keeps the stage-1 behavior: its scripts do not run
// automatically, only its static content is drawn.
func TestRenderURLWithSrcdocIframeScriptNotRun(t *testing.T) {
	skipWithoutFonts(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/host.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><iframe width="300" height="100" srcdoc="&lt;p&gt;srcdocstatic&lt;/p&gt;&lt;script&gt;var p=document.createElement('p');p.textContent='srcdocscripted';document.body.appendChild(p);&lt;/script&gt;"></iframe></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", "-settle", "150ms", "-timeout", "5s", srv.URL + "/host.html"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	got := out.String()
	if !strings.Contains(got, "srcdocstatic") {
		t.Errorf("srcdoc static text missing: %q", got)
	}
	if strings.Contains(got, "srcdocscripted") {
		t.Errorf("srcdoc script ran, but stage-1 behavior keeps it unrun: %q", got)
	}
}
