// Package config loads init's user preferences.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"init/internal/detect"
)

// Picker controls the horizontal single-choice widget's decoration.
type Picker struct {
	Brackets  *bool  `json:"brackets"`  // nil means on; false draws no brackets
	Open      string `json:"open"`      // e.g. "[", "(", "⟨"
	Close     string `json:"close"`     // e.g. "]", ")", "⟩"
	Separator string `json:"separator"` // e.g. " / ", " - ", " | ", " // "
}

// UseBrackets reports whether the picker is wrapped.
func (p Picker) UseBrackets() bool { return p.Brackets == nil || *p.Brackets }

// List controls the scrollable list.
type List struct {
	MaxVisible int  `json:"max_visible"` // hard ceiling, 15 in the design
	Fade       bool `json:"fade"`        // fade the edges when more rows exist
}

// Config is the on-disk configuration.
type Config struct {
	Mode       string `json:"mode"`  // auto, tui, cli
	Theme      string `json:"theme"` // auto, dark, light
	Picker     Picker `json:"picker"`
	List       List   `json:"list"`
	InstallDir string `json:"install_dir"` // third-party binaries
	LogFile    string `json:"log_file"`    // empty uses the default state path
	// Banks are optional extra content banks, in increasing precedence, above
	// the official bank and below the user's own catalog directory.
	Banks []BankRef `json:"banks,omitempty"`
}

// Default returns the configuration used when no file exists.
func Default() Config {
	return Config{
		Mode:  "auto",
		Theme: "auto",
		Picker: Picker{
			Open:      "[",
			Close:     "]",
			Separator: " / ",
		},
		List: List{
			MaxVisible: 15,
			Fade:       true,
		},
		InstallDir: "~/.local/bin",
	}
}

// Path is the default configuration file location.
func Path() string {
	home := detect.Home()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "init", "config.json")
}

// LogPath is the default install log location.
func LogPath() string {
	home := detect.Home()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "state", "init", "init.log")
}

// Load reads a config file, filling in defaults for anything absent.
// A missing file is not an error. An unreadable or malformed file is.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Default(), err
	}
	cfg.normalize()
	return cfg, nil
}

func (c *Config) normalize() {
	if c.Mode != "tui" && c.Mode != "cli" && c.Mode != "auto" {
		c.Mode = "auto"
	}
	if c.Theme != "dark" && c.Theme != "light" && c.Theme != "auto" {
		c.Theme = "auto"
	}
	if c.Picker.Open == "" {
		c.Picker.Open = "["
	}
	if c.Picker.Close == "" {
		c.Picker.Close = "]"
	}
	if c.Picker.Separator == "" {
		c.Picker.Separator = " / "
	}
	if c.List.MaxVisible <= 0 || c.List.MaxVisible > 15 {
		c.List.MaxVisible = 15
	}
	if c.InstallDir == "" {
		c.InstallDir = "~/.local/bin"
	}
}

// Minimal reports whether init should draw the CLI variant.
func (c Config) Minimal() bool { return c.Mode == "cli" }
