// Package session describes desktop environments, window managers and display
// managers, and how to install them on each distribution family.
//
// Session setup is opt-in and only offered on desktop and laptop machines. A
// server never gets a graphical stack by accident.
package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Session is a desktop environment or window manager.
type Session struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	Type      string            `json:"type"` // de or wm
	DefaultDM string            `json:"default_dm"`
	Dotfiles  string            `json:"dotfiles,omitempty"`
	Packages  map[string]string `json:"packages,omitempty"`
	Note      string            `json:"note,omitempty"`
}

// Manager is a display manager.
type Manager struct {
	ID       string            `json:"id"`
	Label    string            `json:"label"`
	Packages map[string]string `json:"packages,omitempty"`
}

// Set is the session data for one run.
type Set struct {
	Sessions []Session `json:"sessions"`
	Managers []Manager `json:"managers"`
}

// Session returns a session by id.
func (s Set) Session(id string) (Session, bool) {
	for _, v := range s.Sessions {
		if v.ID == id {
			return v, true
		}
	}
	return Session{}, false
}

// Manager returns a display manager by id.
func (s Set) Manager(id string) (Manager, bool) {
	for _, v := range s.Managers {
		if v.ID == id {
			return v, true
		}
	}
	return Manager{}, false
}

// Default is the data used when no bank ships session data.
func Default() Set {
	return Set{
		Sessions: []Session{
			{
				ID: "gnome", Label: "GNOME", Type: "de", DefaultDM: "gdm", Dotfiles: "gnome",
				Packages: map[string]string{
					"ubuntu": "ubuntu-desktop", "debian": "gnome", "fedora": "gnome-shell",
					"arch": "gnome", "suse": "patterns-gnome-gnome", "apt": "gnome", "dnf": "gnome-shell", "pacman": "gnome",
				},
			},
			{
				ID: "kde", Label: "KDE Plasma", Type: "de", DefaultDM: "sddm", Dotfiles: "kde",
				Packages: map[string]string{
					"ubuntu": "kubuntu-desktop", "debian": "kde-plasma-desktop", "fedora": "kde-desktop",
					"arch": "plasma-meta", "suse": "patterns-kde-kde", "apt": "kde-plasma-desktop", "dnf": "kde-desktop", "pacman": "plasma-meta",
				},
			},
			{
				ID: "hyprland", Label: "Hyprland", Type: "wm", DefaultDM: "sddm", Dotfiles: "hyprland",
				Packages: map[string]string{
					"arch": "hyprland", "fedora": "hyprland", "suse": "hyprland", "pacman": "hyprland", "dnf": "hyprland", "zypper": "hyprland",
				},
				Note: "not packaged on Debian or Ubuntu; build it from source or pick another session",
			},
			{
				ID: "i3", Label: "i3", Type: "wm", DefaultDM: "lightdm", Dotfiles: "i3",
				Packages: map[string]string{
					"arch": "i3-wm", "debian": "i3", "ubuntu": "i3", "fedora": "i3", "suse": "i3",
					"pacman": "i3-wm", "apt": "i3", "dnf": "i3", "zypper": "i3",
				},
			},
		},
		Managers: []Manager{
			{ID: "gdm", Label: "GDM", Packages: map[string]string{
				"arch": "gdm", "debian": "gdm3", "ubuntu": "gdm3", "fedora": "gdm", "suse": "gdm",
				"pacman": "gdm", "apt": "gdm3", "dnf": "gdm", "zypper": "gdm",
			}},
			{ID: "sddm", Label: "SDDM", Packages: map[string]string{
				"arch": "sddm", "debian": "sddm", "ubuntu": "sddm", "fedora": "sddm", "suse": "sddm",
				"pacman": "sddm", "apt": "sddm", "dnf": "sddm", "zypper": "sddm",
			}},
			{ID: "lightdm", Label: "LightDM", Packages: map[string]string{
				"arch": "lightdm", "debian": "lightdm", "ubuntu": "lightdm", "fedora": "lightdm", "suse": "lightdm",
				"pacman": "lightdm", "apt": "lightdm", "dnf": "lightdm", "zypper": "lightdm", "apk": "lightdm",
			}},
		},
	}
}

// Load reads session data from a bank directory. It accepts split files
// (de-wm.json plus display-managers.json) and one session.json, and starts from
// the built-in set so a bank can add a session without repeating the rest.
func Load(dir string) (Set, error) {
	set := Default()
	if dir == "" {
		return set, nil
	}
	var extra Set
	if err := mergeFile(filepath.Join(dir, "session.json"), &extra); err != nil {
		return set, err
	}
	// Merge rather than replace: a bank file that lists one session must not
	// drop the built-in display managers.
	for _, s := range extra.Sessions {
		set = upsertSession(set, s)
	}
	for _, m := range extra.Managers {
		set.Managers = upsertManager(set.Managers, m)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "de-wm.json")); err == nil {
		// The first banks used a map keyed by id; a list is also accepted.
		var byName map[string]struct {
			Label     string `json:"label"`
			Type      string `json:"type"`
			DefaultDM string `json:"default_dm"`
			Dotfiles  string `json:"dotfiles_pkg"`
		}
		if json.Unmarshal(raw, &byName) == nil && len(byName) > 0 {
			for id, v := range byName {
				set = upsertSession(set, Session{ID: id, Label: v.Label, Type: v.Type, DefaultDM: v.DefaultDM, Dotfiles: v.Dotfiles})
			}
		} else {
			var list struct {
				Sessions []struct {
					ID        string `json:"id"`
					Label     string `json:"label"`
					Type      string `json:"type"`
					DefaultDM string `json:"default_dm"`
					Dotfiles  string `json:"dotfiles_pkg"`
				} `json:"sessions"`
			}
			if err := json.Unmarshal(raw, &list); err != nil {
				return set, fmt.Errorf("de-wm.json: %w", err)
			}
			for _, s := range list.Sessions {
				set = upsertSession(set, Session{ID: s.ID, Label: s.Label, Type: s.Type, DefaultDM: s.DefaultDM, Dotfiles: s.Dotfiles})
			}
		}
	} else if !os.IsNotExist(err) {
		return set, err
	}
	var managers map[string]struct {
		Label string `json:"label"`
	}
	if err := mergeFile(filepath.Join(dir, "display-managers.json"), &managers); err != nil {
		return set, err
	}
	for id, v := range managers {
		set.Managers = upsertManager(set.Managers, Manager{ID: id, Label: v.Label})
	}
	return set, Validate(set)
}

// Validate catches incomplete data early.
func Validate(set Set) error {
	var problems []string
	managers := map[string]bool{}
	for _, m := range set.Managers {
		if m.ID == "" || m.Label == "" {
			problems = append(problems, "display manager: id and label are required")
		}
		if managers[m.ID] {
			problems = append(problems, "duplicate display manager id "+m.ID)
		}
		managers[m.ID] = true
	}
	seen := map[string]bool{}
	for i, s := range set.Sessions {
		if s.ID == "" || s.Label == "" {
			problems = append(problems, fmt.Sprintf("session[%d]: id and label are required", i))
		}
		if seen[s.ID] {
			problems = append(problems, "duplicate session id "+s.ID)
		}
		seen[s.ID] = true
		if s.Type != "de" && s.Type != "wm" && s.Type != "" {
			problems = append(problems, "session "+s.ID+": type must be de or wm")
		}
		// A default display manager that does not exist would install
		// nothing and leave the machine without a login screen.
		if s.DefaultDM != "" && s.DefaultDM != "none" && !managers[s.DefaultDM] {
			problems = append(problems, "session "+s.ID+": unknown display manager "+s.DefaultDM)
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

func upsertSession(set Set, s Session) Set {
	for i := range set.Sessions {
		if set.Sessions[i].ID == s.ID {
			// Keep packages and note from the built-in entry when the bank
			// only restyles the label.
			if len(s.Packages) == 0 {
				s.Packages = set.Sessions[i].Packages
			}
			set.Sessions[i] = s
			return set
		}
	}
	set.Sessions = append(set.Sessions, s)
	return set
}

func upsertManager(list []Manager, m Manager) []Manager {
	for i := range list {
		if list[i].ID == m.ID {
			if len(m.Packages) == 0 {
				m.Packages = list[i].Packages
			}
			list[i] = m
			return list
		}
	}
	return append(list, m)
}

func mergeFile(path string, into any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return json.Unmarshal(b, into)
}

// PackageFor picks the package for a machine. Distro id wins over family, and
// family over the package manager, so Ubuntu can differ from Debian.
func PackageFor(packages map[string]string, distro, family, pm string) string {
	for _, key := range []string{distro, family, pm} {
		if key == "" {
			continue
		}
		if pkg, ok := packages[key]; ok && pkg != "" {
			return pkg
		}
	}
	return ""
}

// PackageFor is the package for this session.
func (s Session) PackageFor(distro, family, pm string) string {
	return PackageFor(s.Packages, distro, family, pm)
}
