package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPackageForPrecedence(t *testing.T) {
	packages := map[string]string{
		"ubuntu": "ubuntu-desktop",
		"debian": "gnome",
		"apt":    "gnome-generic",
	}
	cases := []struct {
		distro, family, pm, want string
	}{
		{"ubuntu", "debian", "apt", "ubuntu-desktop"},
		{"debian", "debian", "apt", "gnome"},
		{"mint", "debian", "apt", "gnome"}, // family beats the package manager
		{"mint", "mint", "apt", "gnome-generic"},
		{"arch", "arch", "pacman", ""},
	}
	for _, tc := range cases {
		if got := PackageFor(packages, tc.distro, tc.family, tc.pm); got != tc.want {
			t.Errorf("PackageFor(%s,%s,%s) = %q, want %q", tc.distro, tc.family, tc.pm, got, tc.want)
		}
	}
}

func TestDefaultIsValidAndComplete(t *testing.T) {
	set := Default()
	if err := Validate(set); err != nil {
		t.Fatalf("default set invalid: %v", err)
	}
	for _, s := range set.Sessions {
		if s.PackageFor("arch", "arch", "pacman") == "" && s.ID != "hyprland" {
			t.Errorf("session %s has no package for Arch", s.ID)
		}
		if _, ok := set.Manager(s.DefaultDM); !ok {
			t.Errorf("session %s names unknown display manager %s", s.ID, s.DefaultDM)
		}
	}
}

func TestLoadLegacyBankFiles(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"sway":{"label":"Sway","type":"wm","default_dm":"greetd","dotfiles_pkg":"sway"}}`
	if err := os.WriteFile(filepath.Join(dir, "de-wm.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	dms := `{"greetd":{"label":"greetd"}}`
	if err := os.WriteFile(filepath.Join(dir, "display-managers.json"), []byte(dms), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s, ok := set.Session("sway")
	if !ok || s.Label != "Sway" || s.DefaultDM != "greetd" {
		t.Fatalf("legacy session not loaded: %+v ok=%v", s, ok)
	}
	if _, ok := set.Manager("greetd"); !ok {
		t.Fatal("legacy display manager not loaded")
	}
	// The built-in sessions stay: a bank adds, it does not replace.
	if _, ok := set.Session("gnome"); !ok {
		t.Fatal("bank load dropped the built-in sessions")
	}
}

func TestLoadSessionJSON(t *testing.T) {
	dir := t.TempDir()
	body := `{"sessions":[{"id":"xfce","label":"XFCE","type":"de","default_dm":"lightdm"}],"managers":[{"id":"lxdm","label":"LXDM"}]}`
	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, ok := set.Session("xfce"); !ok {
		t.Error("xfce not loaded from session.json")
	}
	if _, ok := set.Manager("lxdm"); !ok {
		t.Error("lxdm not loaded from session.json")
	}
}

func TestValidateRejectsUnknownDefaultDM(t *testing.T) {
	set := Set{
		Sessions: []Session{{ID: "a", Label: "A", DefaultDM: "nope"}},
		Managers: []Manager{{ID: "gdm", Label: "GDM"}},
	}
	if err := Validate(set); err == nil {
		t.Fatal("want an error for an unknown display manager")
	}
}
