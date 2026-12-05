package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func findNative(t *testing.T, cat Catalog, id string) NativeApp {
	t.Helper()
	for _, a := range cat.Native {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("native app %q not found", id)
	return NativeApp{}
}

func TestLoadEmbeddedCatalogs(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatalf("embedded catalog does not validate: %v", err)
	}
	if len(cat.Native) < 10 {
		t.Fatalf("expected a useful native list, got %d", len(cat.Native))
	}
	if len(cat.ThirdParty) < 8 {
		t.Fatalf("expected a useful third-party list, got %d", len(cat.ThirdParty))
	}
	if _, ok := cat.Repository("rpmfusion-free"); !ok {
		t.Fatal("rpmfusion-free repo missing")
	}
	if got := findNative(t, cat, "steam").PackageFor("dnf"); got == "" {
		t.Fatal("steam should map to a dnf package")
	}
}

func TestReposForFamilyFiltering(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	steam := findNative(t, cat, "steam")

	ids := func(family string) []string {
		var out []string
		for _, r := range cat.ReposFor([]NativeApp{steam}, family) {
			out = append(out, r.ID)
		}
		return out
	}
	if got := ids("fedora"); len(got) != 1 || got[0] != "rpmfusion-nonfree" {
		t.Fatalf("fedora: %v", got)
	}
	if got := ids("arch"); len(got) != 1 || got[0] != "arch-multilib" {
		t.Fatalf("arch: %v", got)
	}
	if got := ids("debian"); len(got) != 1 || got[0] != "debian-multiverse" {
		t.Fatalf("debian: %v", got)
	}
	if got := ids("suse"); got != nil {
		t.Fatalf("steam should need no suse repo, got %v", got)
	}
}

func TestReposForDedupesInFirstUseOrder(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	ffmpeg := findNative(t, cat, "ffmpeg")
	vlc := findNative(t, cat, "vlc")
	var ids []string
	for _, r := range cat.ReposFor([]NativeApp{ffmpeg, vlc}, "fedora") {
		ids = append(ids, r.ID)
	}
	// Both apps need rpmfusion-free, only one entry may appear.
	if len(ids) != 1 || ids[0] != "rpmfusion-free" {
		t.Fatalf("got %v", ids)
	}
}

func TestMethodOverrideWinsPerManager(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range cat.ThirdParty {
		if a.ID != "downgrade" {
			continue
		}
		if !a.Available("pacman") {
			t.Fatal("downgrade should be available on pacman")
		}
		m := a.Method("pacman")
		if m == nil || m.Type != "aur" || m.AURPackage != "downgrade" {
			t.Fatalf("pacman method: %+v", m)
		}
		if a.Available("apt") || a.Method("apt") != nil {
			t.Fatal("downgrade should not be available on apt")
		}
		return
	}
	t.Fatal("downgrade missing")
}

func TestUserCatalogMergesAndValidates(t *testing.T) {
	dir := t.TempDir()
	extra := `{"apps":[{"id":"mytool","name":"mytool","packages":{"apt":"mytool"},"repos":["debian-multiverse"]}]}`
	if err := os.WriteFile(filepath.Join(dir, "native.json"), []byte(extra), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cat.Native[len(cat.Native)-1].ID != "mytool" {
		t.Fatal("user native entry was not appended")
	}

	// A duplicate id must fail validation instead of silently shadowing.
	dup := `{"apps":[{"id":"git","name":"git again","packages":{"apt":"git"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "native.json"), []byte(dup), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("duplicate native id should fail validation")
	}
}

func TestUserCatalogMergeErrorsAreReported(t *testing.T) {
	// A missing extra directory is not an error; a malformed file is.
	if _, err := Load(filepath.Join(t.TempDir(), "absent")); err != nil {
		t.Fatalf("missing user catalog dir should be ignored: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "thirdparty.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("malformed user catalog should be reported")
	}
}

func TestValidateRejectsIncompleteEntries(t *testing.T) {
	cat := Catalog{
		Repos: map[string]Repo{"r": {ID: "r", Commands: []string{"true"}}},
		Native: []NativeApp{
			{ID: "a", Name: "a"},
			{ID: "b", Name: "b", Packages: map[string]string{"apt": "b"}, Repos: []string{"missing"}},
		},
		ThirdParty: []ThirdParty{
			{ID: "c", Name: "c"},
			{ID: "d", Name: "d", Install: &Install{Type: "release", Repo: "o/r"}},
		},
	}
	err := cat.Validate()
	if err == nil {
		t.Fatal("expected validation problems")
	}
	msg := err.Error()
	for _, want := range []string{"no packages", "unknown repo missing", "no install method", "asset pattern"} {
		if !contains(msg, want) {
			t.Fatalf("validation %q missing %q", msg, want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
