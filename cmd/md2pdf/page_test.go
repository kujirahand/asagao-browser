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

func TestReorderMarginSides(t *testing.T) {
	got := reorderArgs([]string{"input.md", "-margin", "36", "-margin-left", "72"})
	want := []string{"-margin", "36", "-margin-left", "72", "--", "input.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q; want %q", got, want)
	}
}

func TestMarkdownPageSizeAndMargins(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "md2pdf")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "in.md")
	if err := os.WriteFile(in, []byte("Hello\n"), 0o644); err != nil {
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
	box := mediaBoxOf(t, run(t, "-page-size", "B5"))
	if math.Abs(box[0]-515.91) > 0.02 || math.Abs(box[1]-728.50) > 0.02 {
		t.Fatalf("B5 MediaBox = %v", box)
	}
	x0, y0 := mdTextPos(t, run(t))
	x1, y1 := mdTextPos(t, run(t, "-margin", "36", "-margin-left", "72"))
	if math.Abs((x1-x0)-72) > 0.05 || math.Abs((y0-y1)-36) > 0.05 {
		t.Fatalf("margin delta = %v, %v; want 72, 36", x1-x0, y0-y1)
	}

	page := filepath.Join(dir, "page.md")
	src := "<style>@page { size: A5; margin: 20mm; @top-center { content: \"a; b\"; } }</style>\n\nHello\n"
	if err := os.WriteFile(page, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "page.pdf")
	if b, err := exec.Command(bin, "-o", out, page).CombinedOutput(); err != nil {
		t.Fatalf("@page: %v\n%s", err, b)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got := mediaBoxOf(t, pdf)
	if math.Abs(got[0]-419.53) > 0.02 || math.Abs(got[1]-595.28) > 0.02 {
		t.Fatalf("@page MediaBox = %v, want A5", got)
	}
	forced := filepath.Join(dir, "forced.pdf")
	if b, err := exec.Command(bin, "-page-size", "A4", "-o", forced, page).CombinedOutput(); err != nil {
		t.Fatalf("explicit A4: %v\n%s", err, b)
	}
	pdf, err = os.ReadFile(forced)
	if err != nil {
		t.Fatal(err)
	}
	got = mediaBoxOf(t, pdf)
	if math.Abs(got[0]-595.28) > 0.02 || math.Abs(got[1]-841.89) > 0.02 {
		t.Fatalf("explicit A4 MediaBox = %v", got)
	}
}

var mdMediaBox = regexp.MustCompile(`/MediaBox\s*\[\s*0\s+0\s+([0-9.]+)\s+([0-9.]+)\s*\]`)

func mediaBoxOf(t *testing.T, pdf []byte) [2]float64 {
	t.Helper()
	m := mdMediaBox.FindSubmatch(pdf)
	if m == nil {
		t.Fatal("MediaBox not found")
	}
	w, _ := strconv.ParseFloat(string(m[1]), 64)
	h, _ := strconv.ParseFloat(string(m[2]), 64)
	return [2]float64{w, h}
}

func mdTextPos(t *testing.T, pdf []byte) (float64, float64) {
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
