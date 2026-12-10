// Package detect identifies the machine init is running on: the distribution,
// its package manager family, and which command-line dependencies are missing.
package detect

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Distro is what init believes it is running on. Family groups distributions
// that share a package manager and repository conventions.
type Distro struct {
	ID      string // os-release ID, e.g. "fedora"
	Name    string // os-release NAME, e.g. "Fedora Linux"
	Version string // os-release VERSION_ID, e.g. "41"
	Family  string // fedora, debian, arch, suse, alpine, void, unknown
}

// Pretty returns the distribution name with its version when known.
func (d Distro) Pretty() string {
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = d.ID
	}
	if name == "" {
		name = "unknown"
	}
	v := strings.TrimSpace(d.Version)
	if v == "" || strings.Contains(name, v) {
		return name
	}
	return name + " " + v
}

// PackageManager is the package manager init will use for native packages.
type PackageManager struct {
	ID   string // dnf, apt, pacman, zypper, apk, xbps
	Name string // human label
}

// Info is the result of detection.
type Info struct {
	Distro   Distro
	PM       PackageManager
	Platform string // server, desktop, laptop
}

// Known families and their label.
var familyNames = map[string]string{
	"fedora":  "Fedora / RHEL",
	"debian":  "Debian / Ubuntu",
	"arch":    "Arch / Manjaro",
	"suse":    "openSUSE",
	"alpine":  "Alpine",
	"void":    "Void",
	"unknown": "Other",
}

// FamilyName returns a human label for a family.
func FamilyName(family string) string {
	if n, ok := familyNames[family]; ok {
		return n
	}
	return family
}

// Distro option used by the manual fallback picker.
type DistroOption struct {
	Distro Distro
	PM     PackageManager
}

// Options is the manual fallback list, ordered by how common the choice is.
var Options = []DistroOption{
	{Distro{ID: "fedora", Name: "Fedora", Family: "fedora"}, PackageManager{ID: "dnf", Name: "DNF"}},
	{Distro{ID: "ubuntu", Name: "Ubuntu", Family: "debian"}, PackageManager{ID: "apt", Name: "APT"}},
	{Distro{ID: "debian", Name: "Debian", Family: "debian"}, PackageManager{ID: "apt", Name: "APT"}},
	{Distro{ID: "arch", Name: "Arch Linux", Family: "arch"}, PackageManager{ID: "pacman", Name: "pacman"}},
	{Distro{ID: "opensuse-tumbleweed", Name: "openSUSE Tumbleweed", Family: "suse"}, PackageManager{ID: "zypper", Name: "Zypper"}},
	{Distro{ID: "opensuse-leap", Name: "openSUSE Leap", Family: "suse"}, PackageManager{ID: "zypper", Name: "Zypper"}},
	{Distro{ID: "alpine", Name: "Alpine Linux", Family: "alpine"}, PackageManager{ID: "apk", Name: "apk"}},
	{Distro{ID: "void", Name: "Void Linux", Family: "void"}, PackageManager{ID: "xbps", Name: "XBPS"}},
}

// Package managers init can drive, with their labels.
var managers = map[string]string{
	"dnf":    "DNF",
	"apt":    "APT",
	"pacman": "pacman",
	"zypper": "Zypper",
	"apk":    "apk",
	"xbps":   "XBPS",
}

// MetricFamily maps an os-release id or id_like token to a family.
func FamilyFor(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	switch id {
	case "fedora", "rhel", "centos", "rocky", "almalinux", "ol", "amzn":
		return "fedora"
	case "debian", "ubuntu", "linuxmint", "pop", "elementary", "kali", "raspbian", "zorin", "neon", "mx":
		return "debian"
	case "arch", "manjaro", "endeavouros", "garuda", "artix", "cachyos":
		return "arch"
	case "opensuse", "opensuse-tumbleweed", "opensuse-leap", "suse", "sled", "opensuse-microos":
		return "suse"
	case "alpine":
		return "alpine"
	case "void":
		return "void"
	}
	return ""
}

// ParseOSRelease parses os-release formatted text.
func ParseOSRelease(text string) map[string]string {
	out := make(map[string]string)
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out
}

// FromOSRelease builds a Distro from parsed os-release values.
func FromOSRelease(kv map[string]string) Distro {
	d := Distro{
		ID:      strings.ToLower(kv["ID"]),
		Name:    kv["NAME"],
		Version: kv["VERSION_ID"],
	}
	if d.Name == "" {
		d.Name = kv["PRETTY_NAME"]
	}
	for _, token := range append([]string{d.ID}, strings.Fields(kv["ID_LIKE"])...) {
		if f := FamilyFor(token); f != "" {
			d.Family = f
			break
		}
	}
	if d.Family == "" {
		d.Family = "unknown"
	}
	return d
}

// finder is a seam so tests do not depend on the host's PATH.
var lookPath = exec.LookPath

// readFile is a seam for tests.
var readFile = os.ReadFile

// Detect inspects the running system. It never fails: unknown values are
// returned so the caller can ask the user instead.
func Detect() Info {
	info := Info{
		Distro:   Distro{ID: "unknown", Name: runtime.GOOS, Family: "unknown"},
		PM:       PackageManager{ID: "", Name: "unknown"},
		Platform: DetectPlatform(),
	}
	if runtime.GOOS != "linux" {
		return info
	}
	for _, path := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		b, err := readFile(path)
		if err != nil {
			continue
		}
		info.Distro = FromOSRelease(ParseOSRelease(string(b)))
		break
	}
	info.PM = DetectPM(info.Distro.Family)
	if info.PM.ID == "" {
		info.Distro.Family = "unknown"
	}
	return info
}

// DetectPlatform separates servers from machines with a desktop session. A
// battery means laptop; a graphical session or an installed display manager
// means desktop; anything else is treated as a server.
func DetectPlatform() string {
	if matches, _ := filepath.Glob("/sys/class/power_supply/BAT*"); len(matches) > 0 {
		return "laptop"
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != "" {
		return "desktop"
	}
	for _, dir := range []string{"/usr/share/xsessions", "/usr/share/wayland-sessions"} {
		if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
			return "desktop"
		}
	}
	for _, dm := range []string{"gdm", "gdm3", "sddm", "lightdm"} {
		if _, err := lookPath(dm); err == nil {
			return "desktop"
		}
	}
	return "server"
}

// candidates lists package manager binaries in preference order per family.
func candidates(family string) []string {
	switch family {
	case "fedora":
		return []string{"dnf", "yum", "microdnf"}
	case "debian":
		return []string{"apt", "apt-get"}
	case "arch":
		return []string{"pacman"}
	case "suse":
		return []string{"zypper"}
	case "alpine":
		return []string{"apk"}
	case "void":
		return []string{"xbps-install"}
	}
	return []string{"dnf", "apt", "pacman", "zypper", "apk", "xbps-install"}
}

// DetectPM finds the package manager binary for a family, falling back to
// probing every supported manager when the family is unknown.
func DetectPM(family string) PackageManager {
	for _, bin := range candidates(family) {
		if _, err := lookPath(bin); err == nil {
			id := bin
			if bin == "apt-get" {
				id = "apt"
			}
			if bin == "yum" || bin == "microdnf" {
				id = "dnf"
			}
			if bin == "xbps-install" {
				id = "xbps"
			}
			name := managers[id]
			if name == "" {
				name = id
			}
			return PackageManager{ID: id, Name: name}
		}
	}
	return PackageManager{}
}

// ManagerForFamily returns the conventional manager for a family, used when the
// user picks a distribution manually.
func ManagerForFamily(family string) PackageManager {
	switch family {
	case "fedora":
		return PackageManager{ID: "dnf", Name: "DNF"}
	case "debian":
		return PackageManager{ID: "apt", Name: "APT"}
	case "arch":
		return PackageManager{ID: "pacman", Name: "pacman"}
	case "suse":
		return PackageManager{ID: "zypper", Name: "Zypper"}
	case "alpine":
		return PackageManager{ID: "apk", Name: "apk"}
	case "void":
		return PackageManager{ID: "xbps", Name: "XBPS"}
	}
	return PackageManager{}
}

// Dep is a command init needs but does not assume is present.
type Dep struct {
	Command string // binary to look for
	Package string // package name that provides it
	// Either groups alternative commands; at least one of the group must exist.
	Either []string
}

// DefaultDeps are the tools the installer itself relies on.
var DefaultDeps = []Dep{
	{Command: "curl", Package: "curl", Either: []string{"curl", "wget"}},
	{Command: "git", Package: "git"},
	{Command: "tar", Package: "tar"},
	{Command: "unzip", Package: "unzip"},
}

// MissingDep is one unmet dependency.
type MissingDep struct {
	Dep
	// Alternatives lists the binaries that could satisfy an Either dependency.
	Alternatives []string
}

// CheckDeps returns the dependencies that are not currently satisfied.
func CheckDeps(deps []Dep) []MissingDep {
	var missing []MissingDep
	for _, d := range deps {
		if len(d.Either) > 0 {
			found := false
			for _, e := range d.Either {
				if _, err := lookPath(e); err == nil {
					found = true
					break
				}
			}
			if !found {
				missing = append(missing, MissingDep{Dep: d, Alternatives: d.Either})
			}
			continue
		}
		if _, err := lookPath(d.Command); err != nil {
			missing = append(missing, MissingDep{Dep: d})
		}
	}
	return missing
}

// PackageFor returns the package name used to install a dependency on a
// manager. A few distributions name things differently.
func PackageFor(pm string, d Dep) string {
	name := d.Package
	switch pm {
	case "apk":
		if name == "unzip" {
			return "unzip"
		}
		if name == "tar" {
			return "tar"
		}
	case "xbps":
		if name == "unzip" {
			return "unzip"
		}
	}
	return name
}

// HasSudo reports whether sudo is available and the user is not root.
func HasSudo() bool {
	if isRoot() {
		return false
	}
	_, err := lookPath("sudo")
	return err == nil
}

// IsRoot reports whether init is running as root.
func IsRoot() bool { return isRoot() }

// Home returns the current user's home directory, or "" when unavailable.
func Home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// ExpandPath expands a leading ~ to the user's home directory.
func ExpandPath(path string) string {
	if path == "" {
		return ""
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home := Home()
		if home == "" {
			return path
		}
		if path == "~" {
			return home
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

// SortedKeys returns map keys sorted, for deterministic output.
func SortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
