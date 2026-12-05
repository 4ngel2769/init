package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultIsUsable(t *testing.T) {
	c := Default()
	if c.Mode != "auto" || c.Theme != "auto" {
		t.Fatalf("defaults: %+v", c)
	}
	if !c.Picker.UseBrackets() {
		t.Fatal("brackets should default on")
	}
	if c.Picker.Open != "[" || c.Picker.Close != "]" || c.Picker.Separator != " / " {
		t.Fatalf("picker: %+v", c.Picker)
	}
	if c.List.MaxVisible != 15 || !c.List.Fade {
		t.Fatalf("list: %+v", c.List)
	}
	if c.Minimal() {
		t.Fatal("auto mode is not the CLI variant")
	}
}

func TestLoadMissingFileKeepsDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Picker.Separator != " / " {
		t.Fatalf("got %+v", c)
	}
}

func TestLoadNormalizesInvalidValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	body := `{
		"mode": "graphical",
		"theme": "neon",
		"picker": {"brackets": false, "separator": ""},
		"list": {"max_visible": 99},
		"install_dir": ""
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "auto" || c.Theme != "auto" {
		t.Fatalf("mode/theme: %+v", c)
	}
	if c.Picker.UseBrackets() {
		t.Fatal("brackets=false must survive normalization")
	}
	if c.Picker.Separator != " / " {
		t.Fatalf("separator: %q", c.Picker.Separator)
	}
	if c.List.MaxVisible != 15 {
		t.Fatalf("max_visible: %d", c.List.MaxVisible)
	}
	if c.InstallDir != "~/.local/bin" {
		t.Fatalf("install_dir: %q", c.InstallDir)
	}
	if c.Mode == "cli" {
		t.Fatal("normalized mode should not be cli")
	}
}

func TestLoadMalformedFileFallsBackToDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err == nil {
		t.Fatal("malformed config should report an error")
	}
	if c.List.MaxVisible != 15 {
		t.Fatalf("fallback should be defaults, got %+v", c)
	}
}

func TestMinimalReflectsMode(t *testing.T) {
	c := Default()
	c.Mode = "cli"
	if !c.Minimal() {
		t.Fatal("cli mode should be minimal")
	}
	c.Mode = "tui"
	if c.Minimal() {
		t.Fatal("tui mode should not be minimal")
	}
}
