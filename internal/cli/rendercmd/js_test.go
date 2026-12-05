//go:build asagao_js

package rendercmd

import (
	"bytes"
	"strings"
	"testing"
)

const (
	originalText  = "ORIGINALTEXT"
	rewrittenText = "REWRITTENTEXT"
)

// renderWith runs the command on a page in a temp dir and returns what it
// printed to stdout.
func renderWith(t *testing.T, format string, files map[string]string, input string, extra ...string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		writeHTML(t, dir, name, body)
	}
	args := append([]string{"-format", format, "-o", "-", "-settle", "150ms", "-timeout", "5s"}, extra...)
	args = append(args, dir+"/"+input)
	var out, errb bytes.Buffer
	if err := run(args, &out, &errb); err != nil {
		t.Fatalf("run %v: %v\n%s", args, err, errb.String())
	}
	if !strings.Contains(errb.String(), "JS: enabled") {
		t.Errorf("stderr does not report JS enabled: %q", errb.String())
	}
	return out.String()
}

const inlinePage = `<html><body><p id="t">` + originalText + `</p>
<script>document.getElementById('t').textContent = '` + rewrittenText + `';</script>
</body></html>`

func TestInlineScriptRewritesTextDOM(t *testing.T) {
	got := renderWith(t, "dom", map[string]string{"page.html": inlinePage}, "page.html")
	if !strings.Contains(got, rewrittenText) {
		t.Errorf("DOM lacks the rewritten text:\n%s", got)
	}
	if strings.Contains(got, originalText) {
		t.Errorf("DOM still has the original text:\n%s", got)
	}
}

func TestInlineScriptRewritesTextDump(t *testing.T) {
	skipWithoutFonts(t)
	got := renderWith(t, "text", map[string]string{"page.html": inlinePage}, "page.html")
	if !strings.Contains(got, rewrittenText) {
		t.Errorf("text dump lacks the rewritten text:\n%s", got)
	}
	if strings.Contains(got, originalText) {
		t.Errorf("text dump still has the original text:\n%s", got)
	}
	js := renderWith(t, "json", map[string]string{"page.html": inlinePage}, "page.html")
	if !strings.Contains(js, rewrittenText) || strings.Contains(js, originalText) {
		t.Errorf("JSON dump has the wrong text:\n%s", js)
	}
}

func TestExternalScriptRewritesText(t *testing.T) {
	files := map[string]string{
		"page.html": `<html><body><p id="t">` + originalText + `</p><script src="app.js"></script></body></html>`,
		"app.js":    `document.getElementById('t').textContent = '` + rewrittenText + `';`,
	}
	got := renderWith(t, "dom", files, "page.html")
	if !strings.Contains(got, rewrittenText) || strings.Contains(got, originalText) {
		t.Errorf("external script did not rewrite the DOM:\n%s", got)
	}
}

func TestExternalModuleInitializesPage(t *testing.T) {
	files := map[string]string{
		"page.html": `<p id="status" hidden></p><script type="module" src="app.js"></script>
<script nomodule>window.fallback = true;</script><script>window.ready = true;</script>`,
		"app.js": `var privateModuleValue = 1;
if (window.ready && !window.fallback && this === undefined && document.currentScript === null) {
  const status = document.getElementById("status");
  status.hidden = false;
  const fragment = document.createDocumentFragment();
  fragment.append("READY", document.createElement("b"));
  status.replaceChildren(fragment);
  const marker = status.querySelector(":scope > b");
  if (!marker || marker.closest("#status") !== status ||
      !status.contains(marker) || fragment.childNodes.length !== 0 ||
      !matchMedia("(min-width: 800px)").matches) throw Error("initialization failed");
  const range = document.createRange();
  range.selectNodeContents(status);
  range.collapse(false);
  getSelection().addRange(range);
  if (getSelection().getRangeAt(0).startOffset !== 2) throw Error("wrong range");
  import("./optional.js").catch(() => status.append("OPTIONAL UNAVAILABLE"));
}`,
	}
	got := renderWith(t, "dom", files, "page.html", "-script",
		`if ("privateModuleValue" in window) throw Error("module binding leaked");`)
	if !strings.Contains(got, `<p id="status">READY<b></b>OPTIONAL UNAVAILABLE</p>`) {
		t.Errorf("module did not initialize the page:\n%s", got)
	}
}

// A timer that fires within the settle window must be waited for.
func TestTimerRewritesTextWithinSettle(t *testing.T) {
	page := `<html><body><p id="t">` + originalText + `</p>
<script>setTimeout(function () { document.getElementById('t').textContent = '` + rewrittenText + `'; }, 100);</script>
</body></html>`
	got := renderWith(t, "dom", map[string]string{"page.html": page}, "page.html")
	if !strings.Contains(got, rewrittenText) || strings.Contains(got, originalText) {
		t.Errorf("timer did not rewrite the DOM before output:\n%s", got)
	}
}

func TestScriptRewriteAppearsInSVG(t *testing.T) {
	skipWithoutFonts(t)
	got := renderWith(t, "svg", map[string]string{"page.html": inlinePage}, "page.html")
	if !strings.Contains(got, rewrittenText) || strings.Contains(got, originalText) {
		t.Errorf("SVG has the wrong text:\n%s", got)
	}
}
