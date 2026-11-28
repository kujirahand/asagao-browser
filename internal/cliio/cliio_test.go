package cliio

import (
	"path/filepath"
	"testing"
)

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
