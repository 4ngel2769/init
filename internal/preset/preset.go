// Package preset describes whole-machine choices: which applications, shell,
// desktop session and dotfiles belong together.
//
// A preset is data. It names catalog ids and never contains commands, so the
// same preset works on Arch, Debian and Fedora as long as the catalog can
// resolve each id for that machine.
package preset

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Preset is one named machine setup.
type Preset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc"`

	// Platforms and Families narrow where a preset applies. Empty means
	// everywhere. Families use detect family ids such as arch or debian.
	Platforms []string `json:"platforms,omitempty"`
	Families  []string `json:"families,omitempty"`

	Shell  string `json:"shell,omitempty"`
	Prompt string `json:"prompt,omitempty"`
	Theme  string `json:"theme,omitempty"`

	// Session is a desktop environment or window manager id such as gnome.
	Session string `json:"session,omitempty"`
	// Dotfiles lists extra dotfile bundles to deploy on top of the layers the
	// deployer already selects.
	Dotfiles []string `json:"dotfiles,omitempty"`

	Native     []string `json:"native,omitempty"`
	ThirdParty []string `json:"thirdparty,omitempty"`
	// Arco names extra packages from the Arch-only catalog. They are ignored
	// on other families, which is why presets list them separately.
	Arco []string `json:"arco,omitempty"`
}

type file struct {
	Presets []Preset `json:"presets"`
}

//go:embed presets.json
var embedded []byte

// Load returns the embedded presets plus any preset files in extraDir.
// Files in extraDir win on id, so a bank can restyle a preset without forking
// the binary.
func Load(extraDirs ...string) ([]Preset, error) {
	var f file
	if err := json.Unmarshal(embedded, &f); err != nil {
		return nil, fmt.Errorf("embedded presets: %w", err)
	}
	out := append([]Preset(nil), f.Presets...)

	for _, dir := range extraDirs {
		if dir == "" {
			continue
		}
		paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err != nil {
			continue
		}
		sort.Strings(paths)
		for _, path := range paths {
			b, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			var one Preset
			if err := json.Unmarshal(b, &one); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if one.ID == "" {
				continue
			}
			out = upsert(out, one)
		}
	}
	return out, Validate(out)
}

func upsert(list []Preset, p Preset) []Preset {
	for i := range list {
		if list[i].ID == p.ID {
			list[i] = p
			return list
		}
	}
	return append(list, p)
}

// Validate catches broken presets at load time.
func Validate(list []Preset) error {
	var problems []string
	seen := map[string]bool{}
	for i, p := range list {
		if p.ID == "" || p.Name == "" {
			problems = append(problems, fmt.Sprintf("preset[%d]: id and name are required", i))
		}
		if seen[p.ID] {
			problems = append(problems, "duplicate preset id "+p.ID)
		}
		seen[p.ID] = true
		for _, platform := range p.Platforms {
			if platform != "server" && platform != "desktop" && platform != "laptop" {
				problems = append(problems, "preset "+p.ID+": unknown platform "+platform)
			}
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

// Match reports whether a preset applies here. The reason is what the picker
// shows under a dimmed preset, so it names what is missing rather than saying
// "unavailable".
func Match(p Preset, platform, family string) (bool, string) {
	if len(p.Families) > 0 && !contains(p.Families, family) {
		return false, "only for " + familyNames(p.Families)
	}
	if len(p.Platforms) > 0 && !contains(p.Platforms, platform) {
		return false, "only for " + platformNames(p.Platforms)
	}
	return true, ""
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func familyNames(list []string) string {
	names := make([]string, len(list))
	for i, f := range list {
		switch f {
		case "arch":
			names[i] = "Arch-based distros"
		case "debian":
			names[i] = "Debian-based distros"
		case "fedora":
			names[i] = "Fedora"
		case "suse":
			names[i] = "openSUSE"
		case "alpine":
			names[i] = "Alpine"
		case "void":
			names[i] = "Void"
		default:
			names[i] = f
		}
	}
	return joinWords(names)
}

func platformNames(list []string) string {
	names := make([]string, len(list))
	copy(names, list)
	return joinWords(names)
}

func joinWords(list []string) string {
	switch len(list) {
	case 0:
		return ""
	case 1:
		return list[0]
	case 2:
		return list[0] + " and " + list[1]
	}
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}
