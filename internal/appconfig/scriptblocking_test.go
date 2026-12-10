package appconfig

import (
	"path/filepath"
	"testing"
)

func TestReadScriptBlocking(t *testing.T) {
	path := writeConfig(t, "[browser]\nblock_tracking_scripts = true\nblocked_script_domains = [\"tracker.example.com\", \"ads.example.net\"]\n")
	got, err := ReadScriptBlocking(path)
	if err != nil {
		t.Fatal(err)
	}
	if !got.BlockTracking {
		t.Error("BlockTracking = false, want true")
	}
	if len(got.Domains) != 2 || got.Domains[0] != "tracker.example.com" || got.Domains[1] != "ads.example.net" {
		t.Errorf("Domains = %v, want the two configured domains", got.Domains)
	}
}

func TestReadScriptBlockingDefaultsOff(t *testing.T) {
	for _, body := range []string{"", "[browser]\nuser_agent = \"x\"\n"} {
		got, err := ReadScriptBlocking(writeConfig(t, body))
		if err != nil {
			t.Fatal(err)
		}
		if got.BlockTracking || len(got.Domains) != 0 {
			t.Errorf("body %q: got %+v, want zero value (blocking off)", body, got)
		}
	}
	got, err := ReadScriptBlocking(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if got.BlockTracking || len(got.Domains) != 0 {
		t.Errorf("missing file: got %+v, want zero value", got)
	}
}

func TestReadScriptBlockingInvalid(t *testing.T) {
	if _, err := ReadScriptBlocking(writeConfig(t, "[browser\n")); err == nil {
		t.Error("invalid TOML must be an error")
	}
}
