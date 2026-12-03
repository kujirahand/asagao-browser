//go:build asagao_js

package giobackend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScriptMeasuresCurrentLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geometry.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
<div id="outer" style="width:400px">
  <div id="box" style="width:50%;height:20px;padding:5px;border:2px solid;position:relative;left:10px"></div>
</div>
<script>
const box = document.getElementById("box");
const before = box.getBoundingClientRect();
const client = box.clientWidth;
box.style.width = "100px";
const after = box.getBoundingClientRect();
box.style.display = "none";
document.title = [before.width, before.height, client, after.width, box.clientWidth, box.getBoundingClientRect().width].join(",");
</script>`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	got, _, err := p.Session.Eval("document.title", "geometry test")
	if err != nil || got != "214,34,210,114,0,0" {
		t.Fatalf("measurements = %q, %v", got, err)
	}
}
