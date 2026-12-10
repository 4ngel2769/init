// Package dotfiles deploys layered configuration files by symlink.
//
// A machine is not one bundle. Layers are applied from base to specific and a
// later layer wins, so shared git settings, a shell profile, a desktop
// session's configuration and a machine-specific overlay can be maintained
// separately without duplicating files.
package dotfiles

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Layer is one directory of home-relative files.
type Layer struct {
	Name string // label used in messages
	Dir  string // absolute source directory
}

// Selection says which layers belong on this machine. Every field is optional;
// a missing directory is skipped, not an error.
type Selection struct {
	Shell    string
	Prompt   string
	Session  string
	Platform string
	Extra    []string
}

// Deployer writes symlinks into a home directory.
type Deployer struct {
	Root       string // directory that contains the layer directories
	Home       string
	BackupRoot string
	DryRun     bool
	Logf       func(format string, args ...any)
	Now        time.Time
}

// Link is one deployed file.
type Link struct {
	Source string
	Target string
	Backup string // non-empty when an existing file was moved aside
}

// Result is what one deploy did.
type Result struct {
	BackupDir string
	Links     []Link
	Warnings  []string
}

// Layers returns the directories selected, from lowest to highest precedence.
// Both the canonical layout (shell/<shell>/<prompt>) and the older os-configs
// layout (shells/<shell>/<prompt>) are understood so a bank can move gradually.
func (d Deployer) Layers(sel Selection) []Layer {
	var layers []Layer
	add := func(name string, parts ...string) {
		dir := filepath.Join(append([]string{d.Root}, parts...)...)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			layers = append(layers, Layer{Name: name, Dir: dir})
		}
	}
	add("shared", "shared")
	if sel.Shell != "" {
		add("shell "+sel.Shell, "shell", sel.Shell)
		add("shell "+sel.Shell, "shells", sel.Shell)
		if sel.Prompt != "" {
			add(sel.Prompt, "shell", sel.Shell, sel.Prompt)
			add(sel.Prompt, "shells", sel.Shell, sel.Prompt)
			add(sel.Prompt, "shells", sel.Prompt)
		}
	}
	if sel.Session != "" && sel.Session != "none" {
		add("session "+sel.Session, "session", sel.Session)
		// Legacy banks kept the session bundle at the top level.
		add("session "+sel.Session, sel.Session)
	}
	if sel.Platform != "" {
		add("platform "+sel.Platform, "platform", sel.Platform)
	}
	for _, name := range sel.Extra {
		if name == "" {
			continue
		}
		add(name, "extra", name)
		add(name, name)
	}
	return layers
}

// Deploy links every file of every selected layer. An existing file is moved
// into a timestamped backup first; a link that already points at the source is
// left alone, which makes a re-run a no-op.
func (d Deployer) Deploy(sel Selection) (Result, error) {
	var res Result
	logf := d.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if d.Root == "" || d.Home == "" {
		return res, fmt.Errorf("dotfiles: root and home are required")
	}
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	backupDir := ""
	ensureBackup := func() (string, error) {
		if backupDir != "" {
			return backupDir, nil
		}
		root := d.BackupRoot
		if root == "" {
			root = filepath.Join(d.Home, ".local", "state", "init", "backup")
		}
		backupDir = filepath.Join(root, now.Format("20060102-150405"))
		if d.DryRun {
			return backupDir, nil
		}
		return backupDir, os.MkdirAll(backupDir, 0o755)
	}

	for _, layer := range d.Layers(sel) {
		info, err := os.Stat(layer.Dir)
		if err != nil || !info.IsDir() {
			continue
		}
		err = filepath.Walk(layer.Dir, func(path string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if fi.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(layer.Dir, path)
			if err != nil {
				return err
			}
			if strings.HasPrefix(rel, "..") {
				return nil
			}
			target := filepath.Join(d.Home, rel)
			if link, ok := alreadyLinked(path, target); ok {
				_ = link
				return nil
			}
			if d.DryRun {
				logf("[dry-run] link %s -> %s", target, path)
				res.Links = append(res.Links, Link{Source: path, Target: target})
				return nil
			}
			if _, err := os.Lstat(target); err == nil {
				dir, err := ensureBackup()
				if err != nil {
					return err
				}
				dest := filepath.Join(dir, rel)
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
					return err
				}
				if err := os.Rename(target, dest); err != nil {
					return fmt.Errorf("backing up %s: %w", target, err)
				}
				res.BackupDir = backupDir
				logf("backed up %s", target)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(path, target); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("could not link %s: %v", target, err))
				return nil
			}
			res.Links = append(res.Links, Link{Source: path, Target: target, Backup: backupDir})
			logf("linked %s", target)
			return nil
		})
		if err != nil {
			return res, err
		}
	}
	return res, nil
}

// alreadyLinked reports whether target already points at source. A copied file
// with identical content is not a link and is replaced.
func alreadyLinked(source, target string) (string, bool) {
	fi, err := os.Lstat(target)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	dest, err := os.Readlink(target)
	if err != nil {
		return "", false
	}
	if !filepath.IsAbs(dest) {
		dest = filepath.Join(filepath.Dir(target), dest)
	}
	if filepath.Clean(dest) == filepath.Clean(source) {
		return dest, true
	}
	return "", false
}

// Copy is a small helper used by tests and by the bank writer.
func Copy(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// List returns every file below a directory, sorted, for reporting.
func List(dir string) []string {
	var out []string
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err == nil {
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out
}
