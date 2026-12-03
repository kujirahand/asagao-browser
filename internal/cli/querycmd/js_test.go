//go:build asagao_js

package querycmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const scriptPage = `<html><body><p id="t">ORIGINALTEXT</p>
<script>document.getElementById('t').textContent = 'REWRITTENTEXT';</script>
</body></html>`

func TestQuerySeesScriptChanges(t *testing.T) {
	p := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(p, []byte(scriptPage), 0o644); err != nil {
		t.Fatal(err)
	}
	query := func(extra ...string) (report, int) {
		args := append([]string{"#t", "-settle", "150ms", "-timeout", "5s"}, extra...)
		args = append(args, p)
		var out, errb bytes.Buffer
		code := Run(args, &out, &errb)
		var rep report
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("output is not JSON: %v\n%s\n%s", err, out.String(), errb.String())
		}
		return rep, code
	}
	rep, code := query()
	if code != exitOK || rep.Count != 1 || rep.Matches[0].Text != "REWRITTENTEXT" {
		t.Errorf("with JS: exit = %d, rep = %+v", code, rep)
	}
	rep, code = query("-nojs")
	if code != exitOK || rep.Count != 1 || rep.Matches[0].Text != "ORIGINALTEXT" {
		t.Errorf("with -nojs: exit = %d, rep = %+v", code, rep)
	}
}
