package detect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseOSRelease(t *testing.T) {
	text := `# comment
NAME="Fedora Linux"
ID=fedora
VERSION_ID=41
ID_LIKE="rhel centos"
PRETTY_NAME='Fedora Linux 41 (Workstation Edition)'
`
	kv := ParseOSRelease(text)
	if kv["NAME"] != "Fedora Linux" {
		t.Fatalf("NAME: %q", kv["NAME"])
	}
	if kv["ID"] != "fedora" || kv["VERSION_ID"] != "41" {
		t.Fatalf("ID/VERSION: %q %q", kv["ID"], kv["VERSION_ID"])
	}
	if kv["PRETTY_NAME"] != "Fedora Linux 41 (Workstation Edition)" {
		t.Fatalf("PRETTY_NAME: %q", kv["PRETTY_NAME"])
	}
}

func TestFromOSReleaseFamilies(t *testing.T) {
	cases := []struct {
		kv     map[string]string
		family string
	}{
		{map[string]string{"ID": "fedora", "NAME": "Fedora"}, "fedora"},
		{map[string]string{"ID": "ubuntu", "NAME": "Ubuntu"}, "debian"},
		{map[string]string{"ID": "linuxmint", "ID_LIKE": "ubuntu debian"}, "debian"},
		{map[string]string{"ID": "manjaro", "ID_LIKE": "arch"}, "arch"},
		{map[string]string{"ID": "opensuse-tumbleweed", "NAME": "openSUSE"}, "suse"},
		{map[string]string{"ID": "alpine"}, "alpine"},
		{map[string]string{"ID": "void"}, "void"},
		{map[string]string{"ID": "gentoo"}, "unknown"},
	}
	for _, c := range cases {
		d := FromOSRelease(c.kv)
		if d.Family != c.family {
			t.Fatalf("%v: got %s, want %s", c.kv, d.Family, c.family)
		}
	}
}

func TestDistroPretty(t *testing.T) {
	d := Distro{ID: "fedora", Name: "Fedora Linux", Version: "41"}
	if got := d.Pretty(); got != "Fedora Linux 41" {
		t.Fatalf("got %q", got)
	}
	// Avoid repeating a version already present in the name.
	d = Distro{ID: "ubuntu", Name: "Ubuntu 24.04", Version: "24.04"}
	if got := d.Pretty(); got != "Ubuntu 24.04" {
		t.Fatalf("got %q", got)
	}
	if got := (Distro{}).Pretty(); got != "unknown" {
		t.Fatalf("empty distro: got %q", got)
	}
}

func TestCheckDepsUsesEitherGroup(t *testing.T) {
	old := lookPath
	defer func() { lookPath = old }()

	installed := map[string]bool{"wget": true, "git": true}
	lookPath = func(name string) (string, error) {
		if installed[name] {
			return "/usr/bin/" + name, nil
		}
		return "", os.ErrNotExist
	}
	missing := CheckDeps([]Dep{
		{Command: "curl", Package: "curl", Either: []string{"curl", "wget"}},
		{Command: "unzip", Package: "unzip"},
	})
	if len(missing) != 1 || missing[0].Dep.Command != "unzip" {
		t.Fatalf("unexpected missing set: %+v", missing)
	}
}

func TestDetectPMFallsBackToProbe(t *testing.T) {
	old := lookPath
	defer func() { lookPath = old }()
	lookPath = func(name string) (string, error) {
		if name == "pacman" {
			return "/usr/bin/pacman", nil
		}
		return "", os.ErrNotExist
	}
	pm := DetectPM("unknown")
	if pm.ID != "pacman" || pm.Name != "pacman" {
		t.Fatalf("got %+v", pm)
	}
	if got := DetectPM("fedora"); got.ID != "" {
		t.Fatalf("fedora should not fall back to pacman: %+v", got)
	}
}

func TestPackageForAndManagerForFamily(t *testing.T) {
	if got := PackageFor("apk", Dep{Command: "curl", Package: "curl"}); got != "curl" {
		t.Fatalf("got %q", got)
	}
	if got := ManagerForFamily("suse"); got.ID != "zypper" {
		t.Fatalf("got %+v", got)
	}
	if got := ManagerForFamily("haiku"); got.ID != "" {
		t.Fatalf("unknown family should have no manager: %+v", got)
	}
}

func TestExpandPath(t *testing.T) {
	home := Home()
	if home == "" {
		t.Skip("no home directory")
	}
	if got := ExpandPath("~"); got != home {
		t.Fatalf("~: got %q, want %q", got, home)
	}
	if got := ExpandPath("~/.local/bin"); got != filepath.Join(home, ".local", "bin") {
		t.Fatalf("~/ path: got %q", got)
	}
	if got := ExpandPath("/opt/init"); got != "/opt/init" {
		t.Fatalf("absolute path changed: %q", got)
	}
}
