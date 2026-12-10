package rendercmd

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

func TestParseArgsProfileFlag(t *testing.T) {
	c, err := parseArgs([]string{"page.html"}, new(bytes.Buffer))
	if err != nil {
		t.Fatal(err)
	}
	if c.profile {
		t.Error("-profile defaults to on, want off")
	}
	c, err = parseArgs([]string{"-profile", "page.html"}, new(bytes.Buffer))
	if err != nil {
		t.Fatal(err)
	}
	if !c.profile {
		t.Error("-profile was not parsed")
	}
}

func TestRunProfilePrintsBreakdown(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html",
		`<html><head><style>p { color: #333; }</style></head><body><p>Hello profile</p><p>Second paragraph</p></body></html>`)
	var out, errb bytes.Buffer
	if err := run([]string{"-profile", "-format", "text", "-o", "-", "-settle", "20ms", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	got := errb.String()
	for _, want := range []string{
		"load-breakdown total=",
		"HTMLパース (parse):",
		"CSS (css):",
		"レイアウト (layout):",
		"描画 (paint):",
		"うち テキスト計測 (text):",
		"その他 (other):",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("profile output lacks %q:\n%s", want, got)
		}
	}
	if r := loadprofile.Active(); r != nil {
		t.Errorf("loadprofile.Active() = %p after run, want nil (recorder must be uninstalled)", r)
	}
}

func TestRunCPUProfileWritesFile(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<html><body><p>Hello cpu profile</p></body></html>`)
	prof := dir + "/cpu.prof"
	var out, errb bytes.Buffer
	if err := run([]string{"-cpuprofile", prof, "-format", "text", "-o", "-", "-settle", "20ms", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	fi, err := os.Stat(prof)
	if err != nil {
		t.Fatalf("cpuprofile file: %v", err)
	}
	if fi.Size() == 0 {
		t.Error("cpuprofile file is empty, want a pprof profile")
	}
}

func TestRunWithoutProfilePrintsNoBreakdown(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	in := writeHTML(t, dir, "page.html", `<html><body><p>Hello plain</p></body></html>`)
	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", "-settle", "20ms", in}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if strings.Contains(errb.String(), "load-breakdown") {
		t.Errorf("breakdown printed without -profile:\n%s", errb.String())
	}
	if r := loadprofile.Active(); r != nil {
		t.Errorf("loadprofile.Active() = %p after unprofiled run, want nil", r)
	}
}
