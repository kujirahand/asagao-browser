package lint

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigApply(t *testing.T) {
	fs := []Finding{
		{Code: "css-property", Severity: SeverityWarning, Message: "a"},
		{Code: "svg-text", Severity: SeverityWarning, Message: "b"},
		{Code: "svg-render", Severity: SeverityError, Message: "c"},
		{Code: "load", Severity: SeverityError, Message: "d"},
	}
	cfg := Config{Rules: map[string]string{
		"css-property": "off",
		"svg-text":     SeverityError,
		"svg-render":   SeverityWarning,
	}}
	got := cfg.Apply(fs)
	if len(got) != 3 {
		t.Fatalf("want 3 findings after off, got %+v", got)
	}
	if got[0].Code != "svg-text" || got[0].Severity != SeverityError {
		t.Errorf("upgrade: %+v", got[0])
	}
	if got[1].Code != "svg-render" || got[1].Severity != SeverityWarning {
		t.Errorf("downgrade: %+v", got[1])
	}
	if got[2].Code != "load" || got[2].Severity != SeverityError {
		t.Errorf("untouched: %+v", got[2])
	}
	if fs[1].Severity != SeverityWarning {
		t.Errorf("input was modified: %+v", fs[1])
	}
	if out := (Config{}).Apply(fs); len(out) != len(fs) {
		t.Errorf("empty config changed the findings: %+v", out)
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`{"strict": true, "rules": {"css-property": "off"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(good)
	if err != nil || !cfg.Strict || cfg.Rules["css-property"] != "off" {
		t.Fatalf("good: %+v, %v", cfg, err)
	}
	for name, text := range map[string]string{
		"bad json":      `{`,
		"bad severity":  `{"rules": {"css-property": "fatal"}}`,
		"unknown rule":  `{"rules": {"css-proprety": "off"}}`,
		"unknown field": `{"strcit": true}`,
	} {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadConfig(p); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := LoadConfig(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("missing file: want an error")
	}
}
