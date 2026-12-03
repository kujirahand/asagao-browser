//go:build asagao_js

package querycmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Issue #173 acceptance: an element added by a script through
// insertAdjacentHTML is found by asagao query and carries a layout
// box.
func TestQuerySeesInsertAdjacentHTML(t *testing.T) {
	page := `<html><body><div id="host"><p id="a">A</p></div>
<script>document.getElementById('host').insertAdjacentHTML('beforeend', '<p id="ins">INSERTED</p>');</script>
</body></html>`
	p := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(p, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := Run([]string{"#ins", "-settle", "150ms", "-timeout", "5s", p}, &out, &errb)
	var rep report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("output is not JSON: %v\n%s\n%s", err, out.String(), errb.String())
	}
	if code != exitOK || rep.Count != 1 {
		t.Fatalf("exit = %d, rep = %+v", code, rep)
	}
	m := rep.Matches[0]
	if m.Text != "INSERTED" {
		t.Errorf("text = %q, want INSERTED", m.Text)
	}
	if m.Box == nil {
		t.Error("inserted element has no layout box")
	}
}
