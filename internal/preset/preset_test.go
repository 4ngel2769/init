package preset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedPresetsLoad(t *testing.T) {
	list, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("no embedded presets")
	}
	for _, p := range list {
		if p.ID == "" || p.Name == "" {
			t.Errorf("preset without id or name: %+v", p)
		}
	}
}

func TestLoadOverridesByID(t *testing.T) {
	list, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	first := list[0]

	dir := t.TempDir()
	body := `{"id":"` + first.ID + `","name":"Restyled","desc":"from the bank"}`
	if err := os.WriteFile(filepath.Join(dir, "one.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err = Load(dir)
	if err != nil {
		t.Fatalf("Load with bank: %v", err)
	}
	found := 0
	for _, p := range list {
		if p.ID == first.ID {
			found++
			if p.Name != "Restyled" {
				t.Errorf("bank preset did not win: %q", p.Name)
			}
		}
	}
	if found != 1 {
		t.Errorf("want one preset with id %s, got %d", first.ID, found)
	}
}

func TestLoadRejectsBrokenPreset(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"name":"no id"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file without an id is ignored rather than failed, so the bank can hold
	// notes and drafts next to real presets.
	if _, err := Load(dir); err != nil {
		t.Fatalf("id-less file should be ignored: %v", err)
	}
}

func TestMatch(t *testing.T) {
	cases := []struct {
		name     string
		p        Preset
		platform string
		family   string
		want     bool
		reason   string
	}{
		{"everywhere", Preset{ID: "a"}, "server", "debian", true, ""},
		{"family hit", Preset{ID: "a", Families: []string{"arch"}}, "desktop", "arch", true, ""},
		{"family miss", Preset{ID: "a", Families: []string{"arch"}}, "desktop", "debian", false, "Arch-based distros"},
		{"platform hit", Preset{ID: "a", Platforms: []string{"desktop", "laptop"}}, "laptop", "fedora", true, ""},
		{"platform miss", Preset{ID: "a", Platforms: []string{"desktop", "laptop"}}, "server", "fedora", false, "desktop and laptop"},
		{"both miss reports family first", Preset{ID: "a", Families: []string{"arch"}, Platforms: []string{"desktop"}}, "server", "alpine", false, "Arch-based distros"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, reason := Match(tc.p, tc.platform, tc.family)
			if ok != tc.want {
				t.Fatalf("Match = %v, want %v", ok, tc.want)
			}
			if !strings.Contains(reason, tc.reason) {
				t.Errorf("reason %q does not mention %q", reason, tc.reason)
			}
		})
	}
}

func TestValidateRejectsDuplicates(t *testing.T) {
	err := Validate([]Preset{{ID: "x", Name: "X"}, {ID: "x", Name: "X again"}})
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("want duplicate error, got %v", err)
	}
}
