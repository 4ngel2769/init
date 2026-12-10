package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"init/internal/detect"
)

// Dir returns a path below the user's home, honouring the XDG variable when it
// is set. An empty home yields an empty path.
func Dir(xdgEnv, fallback string) string {
	if v := os.Getenv(xdgEnv); v != "" {
		return v
	}
	home := detect.Home()
	if home == "" {
		return ""
	}
	return filepath.Join(home, fallback)
}

// ConfigDir is where user configuration and banks live.
func ConfigDir() string { return Dir("XDG_CONFIG_HOME", ".config") }

// CacheDir is where downloaded banks are kept.
func CacheDir() string { return Dir("XDG_CACHE_HOME", ".cache") }

// StateDir is where logs, backups and the machine profile live.
func StateDir() string { return Dir("XDG_STATE_HOME", ".local/state") }

// BankCacheDir is the bank download cache root.
func BankCacheDir() string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "init", "bank")
}

// LogDir is the directory that keeps the last runs.
func LogDir() string {
	dir := StateDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "init", "logs")
}

// BackupDir is the root for timestamped backups.
func BackupDir() string {
	dir := StateDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "init", "backup")
}

// BankStatePath is the bank pin file.
func BankStatePath() string {
	dir := ConfigDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "init", "bank.json")
}

// Profile is what init knows about this machine and the last choices made.
// Detection is authoritative; the file only saves the user's decisions so a
// re-run starts where the last one ended.
type Profile struct {
	Distro   string `json:"distro,omitempty"`
	Family   string `json:"family,omitempty"`
	PM       string `json:"pm,omitempty"`
	Platform string `json:"platform,omitempty"`
	GPU      string `json:"gpu,omitempty"`
	Preset   string `json:"preset,omitempty"`
	Shell    string `json:"shell,omitempty"`
	Prompt   string `json:"prompt,omitempty"`
	Session  string `json:"session,omitempty"`
	Updated  string `json:"updated,omitempty"`
}

// ProfilePath is ~/.config/init/profile.json.
func ProfilePath() string {
	dir := ConfigDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "init", "profile.json")
}

// LoadProfile reads the saved profile. A missing file is empty, not an error.
func LoadProfile() Profile {
	var p Profile
	path := ProfilePath()
	if path == "" {
		return p
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	_ = json.Unmarshal(b, &p)
	return p
}

// Save writes the profile, creating the directory if needed.
func (p Profile) Save() error {
	path := ProfilePath()
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	p.Updated = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}

// BankRef is one configured non-official bank.
type BankRef struct {
	Name   string `json:"name"`
	URL    string `json:"url,omitempty"`
	Dir    string `json:"dir,omitempty"`
	Ref    string `json:"ref,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// BankState remembers the official bank pin so a machine keeps using the same
// content until the user changes it.
type BankState struct {
	OfficialRef    string    `json:"official_ref,omitempty"`
	OfficialSHA256 string    `json:"official_sha256,omitempty"`
	Banks          []BankRef `json:"banks,omitempty"`
	Updated        string    `json:"updated,omitempty"`
}

// LoadBankState reads the pin file. A missing file is empty.
func LoadBankState() BankState {
	var s BankState
	path := BankStatePath()
	if path == "" {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = json.Unmarshal(b, &s)
	return s
}

// Save writes the pin file.
func (s BankState) Save() error {
	path := BankStatePath()
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	s.Updated = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}

// RunLogPath returns the path for this run, inside the logs directory.
func RunLogPath(now time.Time) string {
	dir := LogDir()
	if dir == "" {
		return LogPath()
	}
	return filepath.Join(dir, "init-"+now.Format("20060102-150405")+".log")
}

// PruneLogs keeps the newest keep run logs and removes the rest.
func PruneLogs(keep int) {
	dir := LogDir()
	if dir == "" || keep <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var logs []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), "init-") && strings.HasSuffix(e.Name(), ".log") {
			logs = append(logs, e.Name())
		}
	}
	if len(logs) <= keep {
		return
	}
	sort.Strings(logs)
	for _, name := range logs[:len(logs)-keep] {
		_ = os.Remove(filepath.Join(dir, name))
	}
}
