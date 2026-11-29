package main

import (
	"bytes"
	"compress/zlib"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"testing"
)

// buildCLI compiles the CLI into a temp dir and returns the binary path.
func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "html2pdf")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

var mediaBoxRe = regexp.MustCompile(`/MediaBox\s*\[\s*0\s+0\s+([0-9.]+)\s+([0-9.]+)\s*\]`)

func TestPageWidthHeightFlags(t *testing.T) {
	bin := buildCLI(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.html")
	out := filepath.Join(dir, "out.pdf")
	if err := os.WriteFile(in, []byte("<p>card</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := exec.Command(bin, "-page-width", "91", "-page-height", "55", "-o", out, in).CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, b)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	m := mediaBoxRe.FindSubmatch(pdf)
	if m == nil {
		t.Fatal("MediaBox not found")
	}
	w, _ := strconv.ParseFloat(string(m[1]), 64)
	h, _ := strconv.ParseFloat(string(m[2]), 64)
	t.Logf("MediaBox: %v x %v", w, h)
	if math.Abs(w-257.95) > 1 || math.Abs(h-155.91) > 1 {
		t.Errorf("MediaBox = %v x %v, want about 257.95 x 155.91", w, h)
	}
}

func TestNegativePageWidthFails(t *testing.T) {
	bin := buildCLI(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.html")
	if err := os.WriteFile(in, []byte("<p>x</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := exec.Command(bin, "-page-width", "-5", "-o", filepath.Join(dir, "o.pdf"), in).Run()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 2 {
		t.Fatalf("want exit 2, got %v", err)
	}
}

func TestReorderHeaderFooter(t *testing.T) {
	got := reorderArgs([]string{"input.html", "-header", "{title}", "-footer", "{page} / {pages}"})
	want := []string{"-header", "{title}", "-footer", "{page} / {pages}", "--", "input.html"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q; want %q", got, want)
	}
}

func TestReorderMarginSides(t *testing.T) {
	got := reorderArgs([]string{"input.html", "-margin", "36", "-margin-left", "72"})
	want := []string{"-margin", "36", "-margin-left", "72", "--", "input.html"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q; want %q", got, want)
	}
}

func TestPageSizeB5AndMargins(t *testing.T) {
	bin := buildCLI(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.html")
	body := `<style>body,p{margin:0;padding:0}</style><p>X</p>`
	if err := os.WriteFile(in, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, args ...string) []byte {
		t.Helper()
		out := filepath.Join(t.TempDir(), "out.pdf")
		cmd := append(append([]string{}, args...), "-o", out, in)
		if b, err := exec.Command(bin, cmd...).CombinedOutput(); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, b)
		}
		pdf, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return pdf
	}
	box := func(t *testing.T, pdf []byte) (float64, float64) {
		t.Helper()
		m := mediaBoxRe.FindSubmatch(pdf)
		if m == nil {
			t.Fatal("MediaBox not found")
		}
		w, _ := strconv.ParseFloat(string(m[1]), 64)
		h, _ := strconv.ParseFloat(string(m[2]), 64)
		return w, h
	}
	b5 := run(t, "-page-size", "B5")
	w, h := box(t, b5)
	if math.Abs(w-515.91) > 0.02 || math.Abs(h-728.50) > 0.02 {
		t.Fatalf("B5 MediaBox = %v x %v", w, h)
	}
	err := exec.Command(bin, "-page-size", "B9", "-o", filepath.Join(dir, "bad.pdf"), in).Run()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() == 0 {
		t.Fatalf("unknown page size exit = %v", err)
	}

	zero := run(t)
	sided := run(t, "-margin", "36", "-margin-left", "72")
	x0, y0 := cliTextPos(t, zero)
	x1, y1 := cliTextPos(t, sided)
	if math.Abs((x1-x0)-72) > 0.05 || math.Abs((y0-y1)-36) > 0.05 {
		t.Fatalf("margin delta = %v, %v; want 72, 36", x1-x0, y0-y1)
	}

	pageHTML := `<style>
body, p { margin: 0; padding: 0 }
@page { size: A5; margin: 20mm; @top-center { content: "a; b"; } @bottom-left { content: "x" } }
@page :left { size: A3 }
</style><p>X</p>`
	pageFile := filepath.Join(dir, "page.html")
	if err := os.WriteFile(pageFile, []byte(pageHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	pageOut := filepath.Join(dir, "page.pdf")
	if b, err := exec.Command(bin, "-o", pageOut, pageFile).CombinedOutput(); err != nil {
		t.Fatalf("@page: %v\n%s", err, b)
	}
	pdf, err := os.ReadFile(pageOut)
	if err != nil {
		t.Fatal(err)
	}
	w, h = box(t, pdf)
	if math.Abs(w-419.53) > 0.02 || math.Abs(h-595.28) > 0.02 {
		t.Fatalf("@page MediaBox = %v x %v, want A5", w, h)
	}
	forced := filepath.Join(dir, "forced.pdf")
	if b, err := exec.Command(bin, "-page-size", "A4", "-o", forced, pageFile).CombinedOutput(); err != nil {
		t.Fatalf("explicit A4: %v\n%s", err, b)
	}
	pdf, err = os.ReadFile(forced)
	if err != nil {
		t.Fatal(err)
	}
	w, h = box(t, pdf)
	if math.Abs(w-595.28) > 0.02 || math.Abs(h-841.89) > 0.02 {
		t.Fatalf("explicit -page-size A4 MediaBox = %v x %v", w, h)
	}
}

func cliTextPos(t *testing.T, pdf []byte) (float64, float64) {
	t.Helper()
	re := regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`)
	loc := regexp.MustCompile(`/Filter /FlateDecode /Length (\d+) >>\nstream\n`)
	rest := pdf
	for {
		m := loc.FindSubmatchIndex(rest)
		if m == nil {
			break
		}
		n, _ := strconv.Atoi(string(rest[m[2]:m[3]]))
		start := m[1]
		zr, err := zlib.NewReader(bytes.NewReader(rest[start : start+n]))
		rest = rest[start+n:]
		if err != nil {
			continue
		}
		data, err := io.ReadAll(zr)
		zr.Close()
		if err != nil || !bytes.Contains(data, []byte("Tj")) {
			continue
		}
		tm := re.FindSubmatch(data)
		if tm == nil {
			t.Fatalf("text stream has no Tm: %s", data)
		}
		x, _ := strconv.ParseFloat(string(tm[1]), 64)
		y, _ := strconv.ParseFloat(string(tm[2]), 64)
		return x, y
	}
	t.Fatal("text position not found")
	return 0, 0
}
