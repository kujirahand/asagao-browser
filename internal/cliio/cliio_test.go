package cliio

import (
	"path/filepath"
	"testing"
)

func TestCheckPNGOutputs(t *testing.T) {
	out := func(outputs ...string) []Job {
		var jobs []Job
		for _, o := range outputs {
			jobs = append(jobs, Job{Output: o})
		}
		return jobs
	}
	for _, tc := range []struct {
		name string
		jobs []Job
		bad  bool
	}{
		{name: "numbered after plain", jobs: out("a.pdf", "a-1.pdf"), bad: true},
		{name: "plain after numbered", jobs: out("a-1.pdf", "a.pdf"), bad: true},
		{name: "high page number", jobs: out("a.pdf", "a-2.pdf"), bad: true},
		{name: "same directory", jobs: out("dir/a.pdf", "dir/a-1.pdf"), bad: true},
		{name: "distinct names", jobs: out("a.pdf", "b.pdf")},
		{name: "non-numeric suffix", jobs: out("a.pdf", "a-b.pdf")},
		{name: "numbered siblings", jobs: out("a-1.pdf", "a-2.pdf")},
		{name: "different directories", jobs: out("x/a.pdf", "y/a-1.pdf")},
		{name: "input a.png", jobs: []Job{{Input: "a.png", Output: "a.pdf"}, {Input: "b.html", Output: "b.pdf"}}, bad: true},
		{name: "input a-3.png", jobs: []Job{{Input: "a.html", Output: "a.pdf"}, {Input: "a-3.png", Output: "c.pdf"}}, bad: true},
		{name: "input png elsewhere", jobs: []Job{{Input: "z.png", Output: "a.pdf"}}},
		{name: "stdout skipped", jobs: out("-", "-")},
		{name: "stdout beside file", jobs: out("-", "a.pdf")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := CheckPNGOutputs(tc.jobs); (err != nil) != tc.bad {
				t.Fatalf("error = %v, want error %v", err, tc.bad)
			}
		})
	}
}

func TestCheckPageOutputsSVG(t *testing.T) {
	// The .svg variant guards .svg inputs the way the .png one guards .png.
	jobs := []Job{{Input: "diagram.svg", Output: "diagram.pdf"}}
	if err := CheckPageOutputs(jobs, ".svg", "SVG"); err == nil {
		t.Fatal("expected an overwrite error for a .svg input")
	}
	if err := CheckPageOutputs(jobs, ".png", "PNG"); err != nil {
		t.Fatalf("png check must ignore a .svg input: %v", err)
	}
	jobs = []Job{{Input: "a.html", Output: "a.pdf"}, {Input: "b.html", Output: "a-1.pdf"}}
	if err := CheckPageOutputs(jobs, ".svg", "SVG"); err == nil {
		t.Fatal("expected a collision error for numbered svg outputs")
	}
}

func TestPlan(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name   string
		inline bool
		args   []string
		out    string
		pipe   bool
		want   []Job
		bad    bool
	}{
		{name: "missing", bad: true},
		{name: "implicit stdin", pipe: true, want: []Job{{BaseDir: ".", Output: "output.pdf", Stdin: true}}},
		{name: "explicit stdin", args: []string{"-"}, out: "-", want: []Job{{Input: "-", BaseDir: ".", Output: "-", Stdin: true}}},
		{name: "inline ignores pipe", inline: true, pipe: true, out: dir, want: []Job{{BaseDir: ".", Output: filepath.Join(dir, "output.pdf"), Inline: true}}},
		{name: "file ignores pipe", args: []string{"sub/a.html"}, pipe: true, want: []Job{{Input: "sub/a.html", BaseDir: "sub", Output: "sub/a.pdf"}}},
		{name: "directory", args: []string{"sub/a.html", "b.md"}, out: dir, want: []Job{{Input: "sub/a.html", BaseDir: "sub", Output: filepath.Join(dir, "a.pdf")}, {Input: "b.md", BaseDir: ".", Output: filepath.Join(dir, "b.pdf")}}},
		{name: "inline file", inline: true, args: []string{"a"}, bad: true},
		{name: "inline stdin", inline: true, args: []string{"-"}, bad: true},
		{name: "file stdin", args: []string{"a", "-"}, bad: true},
		{name: "batch file output", args: []string{"a", "b"}, out: "out.pdf", bad: true},
		{name: "batch stdout", args: []string{"a", "b"}, out: "-", bad: true},
		{name: "same derived output", args: []string{"a.html", "a.xhtml"}, bad: true},
		{name: "output equals later input", args: []string{"a.html", "a.pdf"}, bad: true},
		{name: "output equals own input", args: []string{"input.pdf"}, bad: true},
		{name: "batch default outputs", args: []string{"a.html", "b.html"}, want: []Job{{Input: "a.html", BaseDir: ".", Output: "a.pdf"}, {Input: "b.html", BaseDir: ".", Output: "b.pdf"}}},
		{name: "directory distinct names", args: []string{"x/a.html", "y/b.html"}, out: dir, want: []Job{{Input: "x/a.html", BaseDir: "x", Output: filepath.Join(dir, "a.pdf")}, {Input: "y/b.html", BaseDir: "y", Output: filepath.Join(dir, "b.pdf")}}},
		{name: "URL page", args: []string{"https://example.com/docs/page.html"}, want: []Job{{Input: "https://example.com/docs/page.html", BaseDir: ".", Output: "page.pdf"}}},
		{name: "URL root", args: []string{"https://example.com/"}, want: []Job{{Input: "https://example.com/", BaseDir: ".", Output: "index.pdf"}}},
		{name: "URL no trailing slash", args: []string{"https://example.com"}, want: []Job{{Input: "https://example.com", BaseDir: ".", Output: "index.pdf"}}},
		{name: "URL query and fragment ignored", args: []string{"https://example.com/a/report.html?x=1#top"}, want: []Job{{Input: "https://example.com/a/report.html?x=1#top", BaseDir: ".", Output: "report.pdf"}}},
		{name: "URL explicit output", args: []string{"https://example.com/page.html"}, out: "out.pdf", want: []Job{{Input: "https://example.com/page.html", BaseDir: ".", Output: "out.pdf"}}},
		{name: "URL directory output", args: []string{"https://example.com/page.html"}, out: dir, want: []Job{{Input: "https://example.com/page.html", BaseDir: ".", Output: filepath.Join(dir, "page.pdf")}}},
		{name: "URL output named like URL input is not an overwrite", args: []string{"https://example.com/a.png"}, out: "a.pdf", want: []Job{{Input: "https://example.com/a.png", BaseDir: ".", Output: "a.pdf"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Plan(tc.inline, tc.args, tc.out, tc.pipe)
			if (err != nil) != tc.bad {
				t.Fatalf("error = %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("jobs = %#v", got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("job = %#v, want %#v", got[i], tc.want[i])
				}
			}
		})
	}
}
