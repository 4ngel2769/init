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

func TestArchOnlyPackagesAreGated(t *testing.T) {
	cat, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cat.ExtraCount() == 0 {
		t.Fatal("no Arch-only packages loaded")
	}
	arch := Target{PM: "pacman", Distro: "arch", Family: "arch"}
	deb := Target{PM: "apt", Distro: "debian", Family: "debian"}

	onArch := cat.ThirdPartyFor(arch)
	onDeb := cat.ThirdPartyFor(deb)
	if len(onArch) != len(onDeb)+cat.ExtraCount() {
		t.Fatalf("arch %d, debian %d, extras %d: extras are not exactly what Arch adds",
			len(onArch), len(onDeb), cat.ExtraCount())
	}
	for _, a := range onArch {
		if a.Install == nil && len(a.ByDistro) == 0 && len(a.ByPM) == 0 {
			t.Errorf("%s has no install method", a.ID)
		}
	}
	// No id appears twice on Arch: a main entry wins over its extra copy.
	seen := map[string]bool{}
	for _, a := range onArch {
		if seen[a.ID] {
			t.Errorf("duplicate row for %s", a.ID)
		}
		seen[a.ID] = true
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
		arch := Target{PM: "pacman", Family: "arch"}
		if !a.Available(arch) {
			t.Fatal("downgrade should be available on pacman")
		}
		m := a.Method(arch)
		if m == nil || m.Type != "aur" || m.Package != "downgrade" {
			t.Fatalf("pacman method: %+v", m)
		}
		deb := Target{PM: "apt", Family: "debian"}
		if a.Available(deb) || a.Method(deb) != nil {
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

	// A user entry replaces the embedded one with the same id: banks and user
	// directories are overlays, and the last writer wins.
	override := `{"apps":[{"id":"git","name":"git again","packages":{"apt":"git"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "native.json"), []byte(override), 0o644); err != nil {
		t.Fatal(err)
	}
	merged, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, a := range merged.Native {
		if a.ID != "git" {
			continue
		}
		count++
		if a.Name != "git again" {
			t.Fatalf("user override did not win: %q", a.Name)
		}
	}
	if count != 1 {
		t.Fatalf("override should leave one git entry, got %d", count)
	}

	// A duplicate inside a single file collapses the same way: the last entry
	// wins, so a catalog never contains two rows with one id.
	dup := `{"apps":[{"id":"twice","name":"a","packages":{"apt":"a"}},{"id":"twice","name":"b","packages":{"apt":"b"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "native.json"), []byte(dup), 0o644); err != nil {
		t.Fatal(err)
	}
	collapsed, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	count = 0
	for _, a := range collapsed.Native {
		if a.ID == "twice" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("duplicate ids should collapse to one row, got %d", count)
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
