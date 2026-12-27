// Package installer turns catalog entries into real changes on the system.
//
// Every command goes through one place so dry-run mode, sudo, logging and
// error reporting behave the same for repositories, native packages and
// third-party releases.
package installer

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"

	"init/internal/catalog"
	"init/internal/detect"
)

// Engine installs packages and applications.
type Engine struct {
	PM     detect.PackageManager
	Distro detect.Distro
	Family string
	DryRun bool
	Sudo   bool
	Out    io.Writer // receives command output; nil discards it
	HTTP   *http.Client
	// APIBase is the GitHub API root; tests point it at a local server.
	APIBase string

	mu     sync.Mutex
	last   string
	logBuf []string
}

// New builds an engine for a distribution.
func New(pm detect.PackageManager, distro detect.Distro) *Engine {
	family := distro.Family
	if family == "" {
		family = catalog.FamilyOfPM(pm.ID)
	}
	return &Engine{
		PM:      pm,
		Distro:  distro,
		Family:  family,
		Sudo:    detect.HasSudo(),
		HTTP:    &http.Client{Timeout: 90 * time.Second},
		APIBase: "https://api.github.com",
	}
}

// Target is the machine the engine installs for, used to pick a method from
// the catalog.
func (e *Engine) Target() catalog.Target {
	return catalog.Target{PM: e.PM.ID, Distro: e.Distro.ID, Family: e.Family}
}

// KeepAlive refreshes the sudo timestamp while a run is in progress. init asks
// for the password once, at review time; every later privileged command finds a
// valid timestamp instead of prompting again.
func (e *Engine) KeepAlive(ctx context.Context) {
	if !e.Sudo || detect.IsRoot() || ctx == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = exec.Command("sudo", "-n", "-v").Run()
			}
		}
	}()
}

// LastOutput returns the most recent line a command printed, for the UI.
func (e *Engine) LastOutput() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.last
}

// Output returns the tail of everything this engine printed.
func (e *Engine) Output(limit int) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if limit <= 0 || limit > len(e.logBuf) {
		limit = len(e.logBuf)
	}
	out := make([]string, limit)
	copy(out, e.logBuf[len(e.logBuf)-limit:])
	return out
}

type lineWriter struct{ e *Engine }

func (w lineWriter) Write(p []byte) (int, error) {
	// Command output often carries colour codes, carriage-return progress
	// updates and other control bytes. The log gets plain text; the in-memory
	// buffer only ever holds clean single lines that are safe to draw in the
	// TUI.
	text := ansi.Strip(string(p))
	if w.e.Out != nil {
		if logged := cleanLogText(text); logged != "" {
			_, _ = io.WriteString(w.e.Out, logged)
		}
	}
	w.e.mu.Lock()
	defer w.e.mu.Unlock()
	for _, raw := range strings.Split(text, "\n") {
		// Carriage returns redraw a progress line in place; keep its last
		// non-empty segment.
		line := ""
		for _, segment := range strings.Split(raw, "\r") {
			if cleaned := cleanOutputLine(segment); cleaned != "" {
				line = cleaned
			}
		}
		if line == "" {
			continue
		}
		w.e.last = line
		w.e.logBuf = append(w.e.logBuf, line)
		if len(w.e.logBuf) > 500 {
			w.e.logBuf = w.e.logBuf[len(w.e.logBuf)-500:]
		}
	}
	return len(p), nil
}

// cleanLogText keeps newlines and tabs for the log file but drops other
// control bytes and carriage-return progress rewrites.
func cleanLogText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r < 0x20 || r == 0x7f:
			return -1
		default:
			return r
		}
	}, s)
}

// cleanOutputLine removes control characters and caps a line so a runaway
// progress bar or binary blob cannot distort the task list.
func cleanOutputLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f:
			return -1
		default:
			return r
		}
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 512 {
		s = string(r[:512])
	}
	return s
}

// InstallArgs returns the package manager command for a set of packages.
func (e *Engine) InstallArgs(pkgs ...string) (string, []string) {
	switch e.PM.ID {
	case "dnf":
		return "dnf", append([]string{"install", "-y"}, pkgs...)
	case "apt":
		return "apt-get", append([]string{"install", "-y"}, pkgs...)
	case "pacman":
		return "pacman", append([]string{"-S", "--needed", "--noconfirm"}, pkgs...)
	case "zypper":
		return "zypper", append([]string{"--non-interactive", "install"}, pkgs...)
	case "apk":
		return "apk", append([]string{"add"}, pkgs...)
	case "xbps":
		return "xbps-install", append([]string{"-Sy"}, pkgs...)
	}
	return "", nil
}

// UpdateSystem refreshes package metadata before the first install.
func (e *Engine) UpdateSystem(ctx context.Context) error {
	switch e.PM.ID {
	case "dnf":
		return e.Shell(ctx, "dnf makecache -q", true)
	case "apt":
		return e.Shell(ctx, "apt-get update -q", true)
	case "pacman":
		return e.Shell(ctx, "pacman -Sy --noconfirm", true)
	case "zypper":
		return e.Shell(ctx, "zypper --non-interactive refresh", true)
	case "apk":
		return e.Shell(ctx, "apk update", true)
	case "xbps":
		return e.Shell(ctx, "xbps-install -S", true)
	}
	return fmt.Errorf("no update command for %q", e.PM.ID)
}

// InstallPackages installs native packages.
func (e *Engine) InstallPackages(ctx context.Context, pkgs ...string) error {
	if e.PM.ID == "" {
		return errors.New("no package manager selected")
	}
	name, args := e.InstallArgs(pkgs...)
	if name == "" {
		return fmt.Errorf("no install command for %q", e.PM.ID)
	}
	return e.Run(ctx, name, args, true)
}

// EnsureRepo configures a repository when it is not already present.
func (e *Engine) EnsureRepo(ctx context.Context, r catalog.Repo) error {
	if r.Check != "" {
		if e.DryRun {
			e.printf("[dry-run] check repository %s", r.ID)
		} else if err := e.shellQuiet(ctx, r.Check); err == nil {
			e.printf("%s already configured", r.Name)
			return nil
		}
	}
	for _, cmd := range r.Commands {
		if err := e.Shell(ctx, cmd, true); err != nil {
			return fmt.Errorf("enabling %s: %w", r.Name, err)
		}
	}
	return nil
}

// Run executes a command with optional sudo.
func (e *Engine) Run(ctx context.Context, name string, args []string, sudo bool) error {
	display := strings.Join(append([]string{name}, args...), " ")
	if e.DryRun {
		e.printf("[dry-run] %s", display)
		return nil
	}
	e.refreshPath()
	full, fullArgs := e.wrap(name, args, sudo)
	return e.execCommand(ctx, display, full, fullArgs)
}

// Shell runs a command line through sh.
func (e *Engine) Shell(ctx context.Context, line string, sudo bool) error {
	if e.DryRun {
		e.printf("[dry-run] %s", line)
		return nil
	}
	e.refreshPath()
	full, args := e.shellWrap(line, sudo)
	return e.execCommand(ctx, line, full, args)
}

// execCommand runs a child with its output captured into the engine, never
// attached to the terminal.
func (e *Engine) execCommand(ctx context.Context, display, name string, args []string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = lineWriter{e}
	cmd.Stderr = lineWriter{e}
	e.printf("$ %s", display)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w%s", display, err, e.tail())
	}
	return nil
}

// shellQuiet runs a check command without recording it as an action.
func (e *Engine) shellQuiet(ctx context.Context, line string) error {
	e.refreshPath()
	cmd := exec.CommandContext(ctx, "sh", "-c", line)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run()
}

// refreshPath puts the directories installers commonly write binaries to at
// the front of PATH. A fresh machine starts init before ~/.local/bin, nvm,
// cargo or bun exist, so later tasks would otherwise miss tools installed by
// earlier ones.
func (e *Engine) refreshPath() {
	merged := mergeUserBins(detect.Home(), filepath.SplitList(os.Getenv("PATH")))
	if len(merged) > 0 {
		_ = os.Setenv("PATH", strings.Join(merged, string(os.PathListSeparator)))
	}
}

// mergeUserBins returns the user-level bin directories that exist, newest
// first, followed by the existing PATH entries not already listed.
func mergeUserBins(home string, existing []string) []string {
	var add []string
	if home != "" {
		seen := map[string]bool{}
		addDir := func(dir string) {
			if dir == "" || seen[dir] {
				return
			}
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				seen[dir] = true
				add = append(add, dir)
			}
		}
		for _, rel := range []string{
			".local/bin",
			"bin",
			".cargo/bin",
			".bun/bin",
			".local/share/bun/bin",
			".deno/bin",
			".opencode/bin",
			".local/share/pnpm",
			"go/bin",
		} {
			addDir(filepath.Join(home, filepath.FromSlash(rel)))
		}
		nodeRoot := filepath.Join(home, ".nvm", "versions", "node")
		if entries, err := os.ReadDir(nodeRoot); err == nil {
			names := make([]string, 0, len(entries))
			for _, entry := range entries {
				if entry.IsDir() {
					names = append(names, entry.Name())
				}
			}
			sort.Slice(names, func(i, j int) bool {
				return compareVersions(names[i], names[j]) > 0
			})
			for _, name := range names {
				addDir(filepath.Join(nodeRoot, name, "bin"))
			}
		}
	}
	merged := make([]string, 0, len(add)+len(existing))
	used := map[string]bool{}
	for _, dir := range add {
		merged = append(merged, dir)
		used[dir] = true
	}
	for _, dir := range existing {
		if dir == "" || used[dir] {
			continue
		}
		used[dir] = true
		merged = append(merged, dir)
	}
	return merged
}

// compareVersions orders directory names like v20.11.1; non-numeric parts are
// compared as strings so odd names still sort deterministically.
func compareVersions(a, b string) int {
	a = strings.TrimPrefix(a, "v")
	b = strings.TrimPrefix(b, "v")
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var ap, bp string
		if i < len(as) {
			ap = as[i]
		}
		if i < len(bs) {
			bp = bs[i]
		}
		an, aerr := strconv.Atoi(ap)
		bn, berr := strconv.Atoi(bp)
		switch {
		case aerr == nil && berr == nil:
			if an != bn {
				if an > bn {
					return 1
				}
				return -1
			}
		default:
			if ap != bp {
				if ap > bp {
					return 1
				}
				return -1
			}
		}
	}
	return 0
}

func (e *Engine) wrap(name string, args []string, sudo bool) (string, []string) {
	if sudo && e.Sudo && !detect.IsRoot() {
		return "sudo", append([]string{name}, args...)
	}
	return name, args
}

func (e *Engine) shellWrap(line string, sudo bool) (string, []string) {
	if sudo && e.Sudo && !detect.IsRoot() {
		return "sudo", []string{"sh", "-c", line}
	}
	return "sh", []string{"-c", line}
}

func (e *Engine) printf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = lineWriter{e}.Write([]byte(msg + "\n"))
}

func (e *Engine) tail() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.logBuf) == 0 {
		return ""
	}
	n := 3
	if n > len(e.logBuf) {
		n = len(e.logBuf)
	}
	lines := e.logBuf[len(e.logBuf)-n:]
	return " (" + strings.Join(lines, " | ") + ")"
}

// InstallThirdParty installs an application using its declared method.
func (e *Engine) InstallThirdParty(ctx context.Context, app catalog.ThirdParty) error {
	e.refreshPath()
	m := app.Method(e.Target())
	if m == nil {
		return fmt.Errorf("%s is not available for %s", app.Name, e.PM.Name)
	}
	switch m.Type {
	case "script":
		return e.InstallScript(ctx, app.Name, m.URL, m.Args, m.Binary)
	case "release":
		return e.installRelease(ctx, app, *m)
	case "binary", "appimage":
		return e.installFile(ctx, app, *m)
	case "pm":
		return e.InstallPackages(ctx, m.Package)
	case "flatpak":
		return e.installFlatpak(ctx, app, *m)
	case "package":
		return e.installPackage(ctx, app, *m)
	case "command":
		return e.installCommands(ctx, app, *m)
	case "aur":
		return e.installAUR(ctx, app, *m)
	case "git":
		return e.installGit(ctx, app, *m)
	}
	return fmt.Errorf("%s: unsupported install type %q", app.Name, m.Type)
}

// InstallScript downloads an upstream installer script and runs it with the
// interpreter its shebang names. Piping curl into a fixed shell breaks scripts
// that reject that shell (starship refuses a non-POSIX bash) and hides curl's
// own failure behind the pipe.
func (e *Engine) InstallScript(ctx context.Context, name, url string, args []string, binary string) error {
	if url == "" {
		return fmt.Errorf("%s: missing installer url", name)
	}
	if e.DryRun {
		e.printf("[dry-run] install %s from %s", name, url)
		return nil
	}
	e.refreshPath()
	tmp, err := os.MkdirTemp("", "init-script-*")
	if err != nil {
		return fmt.Errorf("installing %s: %w", name, err)
	}
	defer os.RemoveAll(tmp)
	script := filepath.Join(tmp, "install.sh")
	if err := e.download(ctx, url, script); err != nil {
		return fmt.Errorf("installing %s: %w", name, err)
	}
	interp := scriptInterpreter(script)
	runArgs := []string{script}
	displayArgs := []string{interp, url}
	for _, a := range args {
		expanded := detect.ExpandPath(a)
		runArgs = append(runArgs, expanded)
		displayArgs = append(displayArgs, expanded)
	}
	display := strings.Join(displayArgs, " ")
	if err := e.execCommand(ctx, display, interp, runArgs); err != nil {
		return fmt.Errorf("installing %s: %w", name, err)
	}
	if binary != "" {
		if _, err := exec.LookPath(binary); err != nil {
			if _, ok := findInUserBins(binary); !ok {
				e.printf("note: %s was not found on PATH after install", binary)
			}
		}
	}
	return nil
}

// LookupBinary returns the path of a command, refreshing PATH and checking
// user-level bin directories first. Scripts that install without root can put
// shells into ~/.local/bin, which sudo's secure_path would otherwise hide.
func (e *Engine) LookupBinary(name string) string {
	e.refreshPath()
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if p, ok := findInUserBins(name); ok {
		return p
	}
	return ""
}

// findInUserBins looks for a binary in the user-level directories refreshPath
// adds, for when exec.LookPath still misses it.
func findInUserBins(name string) (string, bool) {
	for _, dir := range mergeUserBins(detect.Home(), nil) {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode().Perm()&0o111 != 0 {
			return path, true
		}
	}
	return "", false
}

// scriptInterpreter picks the shell named by a script's shebang, falling back
// to sh and then bash. Only shells init knows how to launch directly are used.
func scriptInterpreter(path string) string {
	f, err := os.Open(path)
	if err == nil {
		defer f.Close()
		line := make([]byte, 256)
		n, _ := f.Read(line)
		if name := shebangInterpreter(string(line[:n])); name != "" {
			if _, err := exec.LookPath(name); err == nil {
				return name
			}
		}
	}
	if _, err := exec.LookPath("sh"); err == nil {
		return "sh"
	}
	return "bash"
}

func shebangInterpreter(script string) string {
	line := script
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
	if !strings.HasPrefix(line, "#!") {
		return ""
	}
	fields := strings.Fields(strings.TrimSpace(line[2:]))
	if len(fields) == 0 {
		return ""
	}
	name := filepath.Base(fields[0])
	if name == "env" {
		name = ""
		for _, field := range fields[1:] {
			if strings.HasPrefix(field, "-") || strings.Contains(field, "=") {
				continue
			}
			name = filepath.Base(field)
			break
		}
	}
	switch name {
	case "sh", "dash", "ash", "bash", "zsh", "ksh", "mksh":
		return name
	}
	return ""
}

func (e *Engine) installCommands(ctx context.Context, app catalog.ThirdParty, m catalog.Install) error {
	for _, line := range m.Commands {
		if err := e.Shell(ctx, line, false); err != nil {
			return fmt.Errorf("installing %s: %w", app.Name, err)
		}
	}
	return nil
}

// installFlatpak delegates a desktop app to Flathub. flatpak is installed with
// the distribution's manager first so a fresh machine has it.
func (e *Engine) installFlatpak(ctx context.Context, app catalog.ThirdParty, m catalog.Install) error {
	if _, err := exec.LookPath("flatpak"); err != nil {
		if e.PM.ID == "" {
			return fmt.Errorf("%s needs flatpak, which is not installed", app.Name)
		}
		pkg := "flatpak"
		if err := e.InstallPackages(ctx, pkg); err != nil {
			return fmt.Errorf("%s: installing flatpak: %w", app.Name, err)
		}
	}
	if err := e.Shell(ctx, "flatpak remote-add --if-not-exists flathub https://flathub.org/repo/flathub.flatpakrepo", false); err != nil {
		return fmt.Errorf("%s: adding flathub: %w", app.Name, err)
	}
	return e.Run(ctx, "flatpak", []string{"install", "-y", "flathub", m.Package}, false)
}

func (e *Engine) installRelease(ctx context.Context, app catalog.ThirdParty, m catalog.Install) error {
	pattern := m.Asset
	if runtime.GOARCH == "arm64" && m.ARM64 != "" {
		pattern = m.ARM64
	} else if runtime.GOARCH != "arm64" && m.AMD64 != "" {
		pattern = m.AMD64
	}
	pattern = strings.ReplaceAll(pattern, "{{arch}}", runtime.GOARCH)
	if pattern == "" {
		return fmt.Errorf("%s: no release asset for %s", app.Name, runtime.GOARCH)
	}
	if e.DryRun {
		e.printf("[dry-run] install %s from %s release matching %q", app.Name, m.Repo, pattern)
		return nil
	}

	asset, err := e.latestAsset(ctx, m.Repo, pattern)
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	tmp, err := os.MkdirTemp("", "init-"+app.ID+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	archive := filepath.Join(tmp, asset.Name)
	if err := e.download(ctx, asset.URL, archive); err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	src, err := extract(archive, filepath.Join(tmp, "x"), m.Binary)
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	if src == "" {
		src = archive
	}
	dest, err := e.installBinaryAs(src, m.Dest, m.Binary)
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	e.printf("%s installed to %s", m.Binary, dest)
	return nil
}

func (e *Engine) installFile(ctx context.Context, app catalog.ThirdParty, m catalog.Install) error {
	url := m.FileURL(runtime.GOARCH)
	if url == "" {
		return fmt.Errorf("%s: no download for %s", app.Name, runtime.GOARCH)
	}
	if e.DryRun {
		e.printf("[dry-run] download %s from %s", app.Name, url)
		return nil
	}
	tmp, err := os.MkdirTemp("", "init-"+app.ID+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, filepath.Base(url))
	if err := e.download(ctx, url, file); err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	dest, err := e.installBinaryAs(file, m.Dest, m.Binary)
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	e.printf("%s installed to %s", m.Binary, dest)
	return nil
}

// installPackage handles distro package files (.deb, .rpm, .apk) and archives
// that carry an application. It is what the desktop app entries use, since
// upstream ships them as packages rather than standalone binaries.
func (e *Engine) installPackage(ctx context.Context, app catalog.ThirdParty, m catalog.Install) error {
	url := m.FileURL(runtime.GOARCH)
	if url == "" {
		return fmt.Errorf("%s: no download for %s", app.Name, runtime.GOARCH)
	}
	if e.DryRun {
		e.printf("[dry-run] install %s from %s", app.Name, url)
		return nil
	}
	tmp, err := os.MkdirTemp("", "init-"+app.ID+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	name := filepath.Base(url)
	file := filepath.Join(tmp, name)
	if err := e.download(ctx, url, file); err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	format := strings.ToLower(m.Format)
	lower := strings.ToLower(name)
	if format == "" {
		switch {
		case strings.HasSuffix(lower, ".deb"):
			format = "deb"
		case strings.HasSuffix(lower, ".rpm"):
			format = "rpm"
		case strings.HasSuffix(lower, ".apk"):
			format = "apk"
		case strings.HasSuffix(lower, ".appimage"):
			format = "appimage"
		}
	}
	if format == "deb" || format == "rpm" || format == "apk" {
		// Package managers expect the matching suffix even when the download
		// URL has none.
		if !strings.HasSuffix(strings.ToLower(file), "."+format) {
			renamed := file + "." + format
			if err := os.Rename(file, renamed); err != nil {
				return err
			}
			file = renamed
		}
	}
	switch format {
	case "deb":
		if e.PM.ID != "apt" {
			return fmt.Errorf("%s: .deb packages need apt, not %s", app.Name, e.PM.Name)
		}
		return e.Run(ctx, "apt-get", []string{"install", "-y", file}, true)
	case "rpm":
		switch e.PM.ID {
		case "dnf":
			return e.Run(ctx, "dnf", []string{"install", "-y", file}, true)
		case "zypper":
			return e.Run(ctx, "zypper", []string{"--non-interactive", "install", file}, true)
		}
		return fmt.Errorf("%s: .rpm packages need dnf or zypper, not %s", app.Name, e.PM.Name)
	case "apk":
		if e.PM.ID != "apk" {
			return fmt.Errorf("%s: .apk packages need apk", app.Name)
		}
		return e.Run(ctx, "apk", []string{"add", "--allow-untrusted", file}, true)
	case "appimage", "binary":
		dest, err := e.installBinaryAs(file, m.Dest, m.Binary)
		if err != nil {
			return fmt.Errorf("%s: %w", app.Name, err)
		}
		e.printf("%s installed to %s", m.Binary, dest)
		return nil
	}
	src, err := extract(file, filepath.Join(tmp, "x"), m.Binary)
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	if src == "" {
		src = file
	}
	dest, err := e.installBinaryAs(src, m.Dest, m.Binary)
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	e.printf("%s installed to %s", m.Binary, dest)
	return nil
}

func (e *Engine) installAUR(ctx context.Context, app catalog.ThirdParty, m catalog.Install) error {
	if e.Family != "arch" {
		return fmt.Errorf("AUR packages require Arch Linux")
	}
	if e.DryRun {
		e.printf("[dry-run] AUR install %s", m.Package)
		return nil
	}
	for _, helper := range []string{"yay", "paru"} {
		if _, err := exec.LookPath(helper); err == nil {
			return e.Run(ctx, helper, []string{"-S", "--noconfirm", m.Package}, false)
		}
	}
	return fmt.Errorf("AUR needs yay or paru; install one and re-run init")
}

func (e *Engine) installGit(ctx context.Context, app catalog.ThirdParty, m catalog.Install) error {
	url := m.URL
	if url == "" {
		url = "https://github.com/" + m.Repo
	}
	if e.DryRun {
		e.printf("[dry-run] clone %s and build %s", url, app.Name)
		return nil
	}
	tmp, err := os.MkdirTemp("", "init-"+app.ID+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := e.Run(ctx, "git", []string{"clone", "--depth", "1", url, tmp}, false); err != nil {
		return err
	}
	for _, b := range m.Build {
		cmd := exec.CommandContext(ctx, "sh", "-c", b)
		cmd.Dir = tmp
		cmd.Stdout = lineWriter{e}
		cmd.Stderr = lineWriter{e}
		e.printf("$ %s", b)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w%s", b, err, e.tail())
		}
	}
	e.refreshPath()
	src := filepath.Join(tmp, m.Binary)
	if _, err := os.Stat(src); err != nil {
		found, _ := findBinary(tmp, m.Binary)
		src = found
	}
	dest, err := e.installBinaryAs(src, m.Dest, m.Binary)
	if err != nil {
		return err
	}
	e.printf("%s installed to %s", m.Binary, dest)
	return nil
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

func (e *Engine) latestAsset(ctx context.Context, repo, pattern string) (asset, error) {
	if repo == "" {
		return asset{}, errors.New("missing repository")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.APIBase+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return asset{}, err
	}
	req.Header.Set("User-Agent", "init-setup")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := e.HTTP.Do(req)
	if err != nil {
		return asset{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return asset{}, fmt.Errorf("release lookup for %s: %s", repo, resp.Status)
	}
	var rel struct {
		Tag    string  `json:"tag_name"`
		Assets []asset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return asset{}, err
	}
	lower := strings.ToLower(pattern)
	var fallback *asset
	for i := range rel.Assets {
		a := rel.Assets[i]
		name := strings.ToLower(a.Name)
		if !strings.Contains(name, lower) {
			continue
		}
		// Checksums and signatures often contain the archive name; only use
		// them when nothing installable matches.
		if strings.Contains(name, "sha256") || strings.Contains(name, "checksums") ||
			strings.HasSuffix(name, ".sig") || strings.HasSuffix(name, ".asc") {
			if fallback == nil {
				fallback = &a
			}
			continue
		}
		e.printf("release %s: %s", rel.Tag, a.Name)
		return a, nil
	}
	if fallback != nil {
		e.printf("release %s: %s", rel.Tag, fallback.Name)
		return *fallback, nil
	}
	return asset{}, fmt.Errorf("no asset matching %q in %s", pattern, rel.Tag)
}

// Download fetches a URL into a file, for callers that need a raw asset.
func (e *Engine) Download(ctx context.Context, url, path string) error {
	return e.download(ctx, url, path)
}

// download fetches url into path.
func (e *Engine) download(ctx context.Context, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "init-setup")
	resp, err := e.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	e.printf("downloading %s (%s)", filepath.Base(path), humanBytes(resp.ContentLength))
	if _, err := io.Copy(f, resp.Body); err != nil {
		return err
	}
	return nil
}

func humanBytes(n int64) string {
	if n <= 0 {
		return "unknown size"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n/div >= unit && exp < 3 {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

// extract unpacks an archive and returns the path to the named binary. An
// empty name means the archive itself is the artifact.
func extract(archive, dir, binary string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := strings.ToLower(filepath.Base(archive))
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		if err := untarGz(archive, dir); err != nil {
			return "", err
		}
	case strings.HasSuffix(name, ".zip"):
		if err := unzip(archive, dir); err != nil {
			return "", err
		}
	case strings.HasSuffix(name, ".tar.bz2"), strings.HasSuffix(name, ".tbz"), strings.HasSuffix(name, ".tbz2"):
		out, err := exec.Command("tar", "-xjf", archive, "-C", dir).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("extract %s: %w (%s)", name, err, strings.TrimSpace(string(out)))
		}
	default:
		return archive, nil
	}
	if binary == "" {
		return "", nil
	}
	return findBinary(dir, binary)
}

func untarGz(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		target, err := safeJoin(dir, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
		}
	}
	return nil
}

func unzip(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		target, err := safeJoin(dir, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode()&0o777)
		if err != nil {
			rc.Close()
			return err
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			rc.Close()
			return err
		}
		out.Close()
		rc.Close()
	}
	return nil
}

func findBinary(dir, name string) (string, error) {
	var exact, prefixed, executable []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		base := strings.ToLower(d.Name())
		want := strings.ToLower(name)
		if d.Name() == name {
			exact = append(exact, path)
		} else if want != "" && strings.HasPrefix(base, want) {
			prefixed = append(prefixed, path)
			if info, err := d.Info(); err == nil && info.Mode().Perm()&0o111 != 0 {
				executable = append(executable, path)
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	// Upstream archives often name the file after the platform, e.g.
	// netwatch-linux-x86_64, while the installed command is netwatch.
	switch {
	case len(exact) > 0:
		return shortest(exact), nil
	case len(executable) > 0:
		return shortest(executable), nil
	case len(prefixed) > 0:
		return shortest(prefixed), nil
	}
	return "", fmt.Errorf("binary %q not found in archive", name)
}

func shortest(paths []string) string {
	sort.Slice(paths, func(i, j int) bool {
		return len(paths[i]) < len(paths[j]) || (len(paths[i]) == len(paths[j]) && paths[i] < paths[j])
	})
	return paths[0]
}

func (e *Engine) installBinary(src, destDir string) (string, error) {
	return e.installBinaryAs(src, destDir, filepath.Base(src))
}

// installBinaryAs copies src into destDir under name, preserving the archive
// name when name is empty.
func (e *Engine) installBinaryAs(src, destDir, name string) (string, error) {
	if destDir == "" {
		destDir = "~/.local/bin"
	}
	if name == "" {
		name = filepath.Base(src)
	}
	destDir = detect.ExpandPath(destDir)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, name)
	if e.DryRun {
		e.printf("[dry-run] install %s to %s", src, dest)
		return dest, nil
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(dest, 0o755); err != nil {
		return "", err
	}
	return dest, nil
}

// safeJoin prevents archive entries from escaping the extraction directory.
// Archive names use "/", but reject backslashes too: a tar entry with "..\"
// is harmless on Linux yet would escape on Windows, and vice versa.
func safeJoin(dir, name string) (string, error) {
	if strings.Contains(name, `..\`) || strings.Contains(name, `../`) {
		return "", fmt.Errorf("archive entry escapes destination: %s", name)
	}
	target := filepath.Join(dir, filepath.FromSlash(name))
	cleanDir := filepath.Clean(dir) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDir) {
		return "", fmt.Errorf("archive entry escapes destination: %s", name)
	}
	return target, nil
}

// ScanLines is a small helper for callers that stream command output.
func ScanLines(r io.Reader, fn func(string)) error {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fn(sc.Text())
	}
	return sc.Err()
}
