// Package catalog holds the installable software lists.
//
// The lists are embedded JSON so adding an application never requires a Go
// change: drop an entry in data/native.json or data/thirdparty.json, rebuild,
// and it appears in the picker. Copying either file into
// ~/.config/init/catalog/ appends user entries at runtime without a rebuild.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"init/internal/detect"
)

//go:embed data/native.json
var nativeJSON []byte

//go:embed data/thirdparty.json
var thirdPartyJSON []byte

//go:embed data/arco.json
var arcoJSON []byte

//go:embed data/repos.json
var reposJSON []byte

//go:embed data/shells.json
var shellsJSON []byte

// NativeApp is a package available from the distribution's own channels.
type NativeApp struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Desc     string            `json:"desc"`
	Category string            `json:"category"`
	Packages map[string]string `json:"packages"` // package manager, family or distro id -> package name
	Repos    []string          `json:"repos"`    // repositories to enable first
}

// PackageFor returns the package name for a target, or "".
func (a NativeApp) PackageFor(t Target) string {
	return packageFor(a.Packages, t)
}

// packageFor picks the package for a target. Distro id wins over family, and
// family over the package manager, so Debian can differ from Ubuntu while both
// keep apt as the fallback.
func packageFor(packages map[string]string, t Target) string {
	if len(packages) == 0 {
		return ""
	}
	prev := ""
	for _, key := range []string{t.Distro, t.Family, t.PM} {
		if key == "" || key == prev {
			continue
		}
		prev = key
		if pkg := packages[key]; pkg != "" {
			return pkg
		}
	}
	return ""
}

// Repo describes how to add a repository a native package needs.
type Repo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Families []string `json:"families"`
	// Check is a shell command that exits 0 when the repository is already
	// configured. Empty means "always run the commands".
	Check    string   `json:"check"`
	Commands []string `json:"commands"`
}

// Install is one way to install a third-party application.
type Install struct {
	Type string `json:"type"` // release, script, binary, appimage, package, pm, aur, git, command

	Repo     string   `json:"repo"` // owner/name for release and git
	URL      string   `json:"url"`  // script, binary, appimage, package, or clone URL
	URLAMD64 string   `json:"url_amd64"`
	URLARM64 string   `json:"url_arm64"`
	Args     []string `json:"args"`  // script installer arguments, e.g. ["-y"]
	Asset    string   `json:"asset"` // release asset match; {{arch}} is replaced
	AMD64    string   `json:"asset_amd64"`
	ARM64    string   `json:"asset_arm64"`
	Binary   string   `json:"binary"` // command name inside the archive / after install
	Dest     string   `json:"dest"`   // install directory, defaults to ~/.local/bin
	Format   string   `json:"format"` // package type: deb, rpm, apk, appimage, archive, binary
	Script   string   `json:"script"` // optional post-download command for release

	Package  string   `json:"package"`  // package name for pm and aur installs
	Build    []string `json:"build"`    // git method: commands run inside the clone
	Commands []string `json:"commands"` // command method: shell lines to run
}

// FileURL picks the architecture-specific download URL when one is set.
func (m Install) FileURL(arch string) string {
	if arch == "arm64" && m.URLARM64 != "" {
		return m.URLARM64
	}
	if arch != "arm64" && m.URLAMD64 != "" {
		return m.URLAMD64
	}
	return m.URL
}

// ThirdParty is an application installed outside the distribution channels.
type ThirdParty struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Desc        string              `json:"desc"`
	Category    string              `json:"category"`
	URL         string              `json:"url"`
	Platforms   []string            `json:"platforms,omitempty"`    // server, desktop, laptop
	RequiresGPU bool                `json:"requires_gpu,omitempty"` // needs a discrete GPU
	Note        string              `json:"note,omitempty"`         // shown in the warning colour
	Install     *Install            `json:"install"`
	ByPM        map[string]*Install `json:"by_pm"`
	ByDistro    map[string]*Install `json:"by_distro"`
}

// Target identifies the machine an install method is chosen for. Distro and
// Family are the os-release id and the package family, so a bank can be
// explicit about Ubuntu while still covering Manjaro through Arch.
type Target struct {
	PM     string
	Distro string
	Family string
}

// Method returns the install method for a target. Precedence is distro, then
// family, then package manager, then the default method.
func (a ThirdParty) Method(t Target) *Install {
	if a.ByDistro != nil {
		if m, ok := a.ByDistro[t.Distro]; ok && m != nil {
			return m
		}
		if t.Family != t.Distro {
			if m, ok := a.ByDistro[t.Family]; ok && m != nil {
				return m
			}
		}
	}
	if a.ByPM != nil {
		if m, ok := a.ByPM[t.PM]; ok && m != nil {
			return m
		}
	}
	return a.Install
}

// Available reports whether the app can be installed for a target.
func (a ThirdParty) Available(t Target) bool { return a.Method(t) != nil }

// SupportsPlatform reports whether the app belongs on this kind of machine.
// An empty list means everywhere.
func (a ThirdParty) SupportsPlatform(platform string) bool {
	if len(a.Platforms) == 0 || platform == "" {
		return true
	}
	for _, p := range a.Platforms {
		if p == platform {
			return true
		}
	}
	return false
}

// UnavailableNote explains why an app is dimmed. A note from the bank wins so
// content can give a precise reason.
func (a ThirdParty) UnavailableNote(t Target, platform string) string {
	if a.Available(t) && a.SupportsPlatform(platform) {
		return ""
	}
	if a.Note != "" {
		return a.Note
	}
	if !a.SupportsPlatform(platform) {
		return "not for " + platform + " machines"
	}
	return "not available for " + t.Family
}

// Shell is a login shell init can install and make the default.
type Shell struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Desc     string            `json:"desc"`
	Packages map[string]string `json:"packages"` // package manager, family or distro id -> package name
	Command  string            `json:"command"`  // binary name, defaults to ID
	Script   string            `json:"script"`   // fallback installer when no package exists
	Args     []string          `json:"args"`
}

// PackageFor returns the package name for a target, or "".
func (s Shell) PackageFor(t Target) string {
	return packageFor(s.Packages, t)
}

// Binary is the command that starts the shell.
func (s Shell) Binary() string {
	if s.Command != "" {
		return s.Command
	}
	return s.ID
}

// Prompt is a prompt framework installed on top of a shell, optionally with a
// preset theme.
type Prompt struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Desc      string   `json:"desc"`
	Shell     string   `json:"shell"` // required shell id, or "any"
	Script    string   `json:"script"`
	Args      []string `json:"args"`
	Commands  []string `json:"commands"` // idempotent alternative to the installer script
	Themes    []string `json:"themes"`
	ThemeURL  string   `json:"theme_url"`  // {{theme}} is replaced; downloads a theme file
	ThemeFile string   `json:"theme_file"` // rc file the theme is written into
	ThemeKey  string   `json:"theme_key"`  // e.g. ZSH_THEME
}

// SupportsShell reports whether a prompt can be installed for a shell.
func (p Prompt) SupportsShell(shell string) bool {
	return p.Shell == "" || p.Shell == "any" || p.Shell == shell
}

// Catalog is the full set of lists.
type Catalog struct {
	Native     []NativeApp
	ThirdParty []ThirdParty
	// Extra holds packages that exist only on one distribution family. They
	// are loaded but only offered when the machine matches, so a Debian user
	// never sees 600 Arch packages.
	Extra   []ThirdParty
	Repos   map[string]Repo
	Shells  []Shell
	Prompts []Prompt
}

// ThirdPartyFor returns every app that can be offered on a target, including
// the family extras when the machine is that family, grouped by category.
func (c Catalog) ThirdPartyFor(t Target) []ThirdParty {
	out := make([]ThirdParty, 0, len(c.ThirdParty)+len(c.Extra))
	out = append(out, c.ThirdParty...)
	if t.Family == "arch" {
		// An extra that repeats an id already in the main list would show as a
		// second row for the same app, so the main entry wins.
		seen := make(map[string]bool, len(c.ThirdParty))
		for _, a := range c.ThirdParty {
			seen[a.ID] = true
		}
		for _, a := range c.Extra {
			if !seen[a.ID] {
				out = append(out, a)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ci, cj := CategoryFor(out[i].Category), CategoryFor(out[j].Category)
		if ci != cj {
			return CategoryRank(ci) < CategoryRank(cj)
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// ExtraCount is how many family-only packages the bank carries.
func (c Catalog) ExtraCount() int {
	// Count only what ThirdPartyFor would actually add: an extra that repeats
	// a main id is hidden behind the main entry on Arch too.
	seen := make(map[string]bool, len(c.ThirdParty))
	for _, a := range c.ThirdParty {
		seen[a.ID] = true
	}
	n := 0
	for _, a := range c.Extra {
		if !seen[a.ID] {
			n++
		}
	}
	return n
}

// Repo returns a repository definition by id.
func (c Catalog) Repository(id string) (Repo, bool) {
	r, ok := c.Repos[id]
	return r, ok
}

// NativeFor returns the native apps installable on a target, grouped by
// category and then sorted by name.
func (c Catalog) NativeFor(t Target) []NativeApp {
	out := make([]NativeApp, 0, len(c.Native))
	for _, a := range c.Native {
		if a.PackageFor(t) != "" {
			out = append(out, a)
		}
	}
	sortNative(out)
	return out
}

// ThirdPartySorted returns the third-party apps grouped by category and sorted
// by name.
func (c Catalog) ThirdPartySorted() []ThirdParty {
	out := make([]ThirdParty, len(c.ThirdParty))
	copy(out, c.ThirdParty)
	sort.SliceStable(out, func(i, j int) bool {
		ci, cj := CategoryFor(out[i].Category), CategoryFor(out[j].Category)
		if ci != cj {
			return CategoryRank(ci) < CategoryRank(cj)
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func sortNative(apps []NativeApp) {
	sort.SliceStable(apps, func(i, j int) bool {
		ci, cj := CategoryFor(apps[i].Category), CategoryFor(apps[j].Category)
		if ci != cj {
			return CategoryRank(ci) < CategoryRank(cj)
		}
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})
}

// ReposFor returns the repositories required by a set of native apps on a
// family, in first-use order and without duplicates.
func (c Catalog) ReposFor(apps []NativeApp, family string) []Repo {
	seen := make(map[string]bool)
	var out []Repo
	for _, a := range apps {
		for _, id := range a.Repos {
			if seen[id] {
				continue
			}
			r, ok := c.Repos[id]
			if !ok {
				continue
			}
			if !repoApplies(r, family) {
				continue
			}
			seen[id] = true
			out = append(out, r)
		}
	}
	return out
}

func repoApplies(r Repo, family string) bool {
	if len(r.Families) == 0 {
		return true
	}
	for _, f := range r.Families {
		if f == family {
			return true
		}
	}
	return false
}

type nativeFile struct {
	Apps []NativeApp `json:"apps"`
}

type thirdPartyFile struct {
	Apps []ThirdParty `json:"apps"`
}

type repoFile struct {
	Repos []Repo `json:"repos"`
}

type shellFile struct {
	Shells  []Shell  `json:"shells"`
	Prompts []Prompt `json:"prompts"`
}

// Load parses the embedded catalogs and merges catalog directories from
// lowest to highest precedence. A bank entry with the same id replaces the
// embedded one, so content can be corrected without a new binary. Empty
// directory names are ignored.
func Load(extraDirs ...string) (Catalog, error) {
	var cat Catalog
	cat.Repos = make(map[string]Repo)

	var nf nativeFile
	if err := json.Unmarshal(nativeJSON, &nf); err != nil {
		return cat, fmt.Errorf("native catalog: %w", err)
	}
	var tf thirdPartyFile
	if err := json.Unmarshal(thirdPartyJSON, &tf); err != nil {
		return cat, fmt.Errorf("third-party catalog: %w", err)
	}
	var rf repoFile
	if err := json.Unmarshal(reposJSON, &rf); err != nil {
		return cat, fmt.Errorf("repository catalog: %w", err)
	}
	for _, r := range rf.Repos {
		cat.Repos[r.ID] = r
	}
	var sf shellFile
	if err := json.Unmarshal(shellsJSON, &sf); err != nil {
		return cat, fmt.Errorf("shell catalog: %w", err)
	}
	var af thirdPartyFile
	if err := json.Unmarshal(arcoJSON, &af); err != nil {
		return cat, fmt.Errorf("arch-only catalog: %w", err)
	}
	cat.Native = nf.Apps
	cat.ThirdParty = tf.Apps
	cat.Extra = af.Apps
	cat.Shells = sf.Shells
	cat.Prompts = sf.Prompts

	for _, dir := range extraDirs {
		if dir == "" {
			continue
		}
		var extraNative nativeFile
		err := cat.mergeFile(filepath.Join(dir, "native.json"), &extraNative)
		if err != nil && !os.IsNotExist(err) {
			return cat, fmt.Errorf("native catalog %s: %w", dir, err)
		}
		cat.Native = upsertBy(cat.Native, extraNative.Apps, func(a NativeApp) string { return a.ID })

		var extraThird thirdPartyFile
		err = cat.mergeFile(filepath.Join(dir, "thirdparty.json"), &extraThird)
		if err != nil && !os.IsNotExist(err) {
			return cat, fmt.Errorf("third-party catalog %s: %w", dir, err)
		}
		cat.ThirdParty = upsertBy(cat.ThirdParty, extraThird.Apps, func(a ThirdParty) string { return a.ID })

		// arco.json holds packages that only exist on Arch-based systems.
		var extraArco thirdPartyFile
		err = cat.mergeFile(filepath.Join(dir, "arco.json"), &extraArco)
		if err != nil && !os.IsNotExist(err) {
			return cat, fmt.Errorf("arco catalog %s: %w", dir, err)
		}
		cat.Extra = upsertBy(cat.Extra, extraArco.Apps, func(a ThirdParty) string { return a.ID })

		var extraRepos repoFile
		err = cat.mergeFile(filepath.Join(dir, "repos.json"), &extraRepos)
		if err != nil && !os.IsNotExist(err) {
			return cat, fmt.Errorf("repository catalog %s: %w", dir, err)
		}
		for _, r := range extraRepos.Repos {
			cat.Repos[r.ID] = r
		}

		var extraShells shellFile
		err = cat.mergeFile(filepath.Join(dir, "shells.json"), &extraShells)
		if err != nil && !os.IsNotExist(err) {
			return cat, fmt.Errorf("shell catalog %s: %w", dir, err)
		}
		cat.Shells = upsertBy(cat.Shells, extraShells.Shells, func(s Shell) string { return s.ID })
		cat.Prompts = upsertBy(cat.Prompts, extraShells.Prompts, func(p Prompt) string { return p.ID })
	}
	return cat, cat.Validate()
}

// upsertBy replaces entries with a matching key and appends the rest, keeping
// the original order so the picker does not jump between runs.
func upsertBy[T any](list, add []T, key func(T) string) []T {
	index := make(map[string]int, len(list))
	for i, v := range list {
		index[key(v)] = i
	}
	for _, v := range add {
		k := key(v)
		if i, ok := index[k]; ok {
			list[i] = v
			continue
		}
		index[k] = len(list)
		list = append(list, v)
	}
	return list
}

func (c Catalog) mergeFile(path string, into any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

// Validate reports data problems early instead of failing mid-install.
func (c Catalog) Validate() error {
	var problems []string
	seenNative := map[string]bool{}
	for i, a := range c.Native {
		if a.ID == "" || a.Name == "" {
			problems = append(problems, fmt.Sprintf("native[%d]: id and name are required", i))
		}
		if seenNative[a.ID] {
			problems = append(problems, "duplicate native id "+a.ID)
		}
		seenNative[a.ID] = true
		if !ValidCategory(a.Category) {
			problems = append(problems, "native "+a.ID+": unknown category "+a.Category)
		}
		if len(a.Packages) == 0 {
			problems = append(problems, "native "+a.ID+": no packages")
		}
		for _, r := range a.Repos {
			if _, ok := c.Repos[r]; !ok {
				problems = append(problems, "native "+a.ID+": unknown repo "+r)
			}
		}
	}
	seenThird := map[string]bool{}
	for i, a := range c.ThirdParty {
		if a.ID == "" || a.Name == "" {
			problems = append(problems, fmt.Sprintf("third-party[%d]: id and name are required", i))
		}
		if seenThird[a.ID] {
			problems = append(problems, "duplicate third-party id "+a.ID)
		}
		seenThird[a.ID] = true
		if !ValidCategory(a.Category) {
			problems = append(problems, "third-party "+a.ID+": unknown category "+a.Category)
		}
		methods := []*Install{a.Install}
		for _, m := range a.ByPM {
			methods = append(methods, m)
		}
		for _, m := range a.ByDistro {
			methods = append(methods, m)
		}
		nonNil := 0
		for _, m := range methods {
			if m == nil {
				continue
			}
			nonNil++
			if err := validateInstall(*m); err != nil {
				problems = append(problems, "third-party "+a.ID+": "+err.Error())
			}
		}
		if nonNil == 0 {
			problems = append(problems, "third-party "+a.ID+": no install method")
		}
	}
	// Extra entries may repeat a main id: the main entry wins when both are
	// shown, and the Arch-only list is imported wholesale from an older catalog.
	// Only duplicates inside Extra itself are a real mistake.
	seenExtra := map[string]bool{}
	for i, a := range c.Extra {
		if a.ID == "" || a.Name == "" {
			problems = append(problems, fmt.Sprintf("extra[%d]: id and name are required", i))
		}
		if seenExtra[a.ID] {
			problems = append(problems, "duplicate extra id "+a.ID)
		}
		seenExtra[a.ID] = true
		if !ValidCategory(a.Category) {
			problems = append(problems, "extra "+a.ID+": unknown category "+a.Category)
		}
		if a.Install == nil && len(a.ByDistro) == 0 && len(a.ByPM) == 0 {
			problems = append(problems, "extra "+a.ID+": no install method")
		}
	}
	for id, r := range c.Repos {
		if len(r.Commands) == 0 {
			problems = append(problems, "repo "+id+": no commands")
		}
	}
	seenShell := map[string]bool{}
	for i, s := range c.Shells {
		if s.ID == "" || s.Name == "" {
			problems = append(problems, fmt.Sprintf("shell[%d]: id and name are required", i))
		}
		if seenShell[s.ID] {
			problems = append(problems, "duplicate shell id "+s.ID)
		}
		seenShell[s.ID] = true
	}
	seenPrompt := map[string]bool{}
	for i, p := range c.Prompts {
		if p.ID == "" || p.Name == "" {
			problems = append(problems, fmt.Sprintf("prompt[%d]: id and name are required", i))
		}
		if seenPrompt[p.ID] {
			problems = append(problems, "duplicate prompt id "+p.ID)
		}
		seenPrompt[p.ID] = true
		if p.Script == "" && len(p.Commands) == 0 {
			problems = append(problems, "prompt "+p.ID+": no script or commands")
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

func validateInstall(m Install) error {
	switch m.Type {
	case "release":
		if m.Repo == "" {
			return fmt.Errorf("release install needs a repo")
		}
		if m.Asset == "" && m.AMD64 == "" && m.ARM64 == "" {
			return fmt.Errorf("release install needs an asset pattern")
		}
		if m.Binary == "" {
			return fmt.Errorf("release install needs a binary name")
		}
	case "script":
		if m.URL == "" {
			return fmt.Errorf("script install needs a url")
		}
	case "binary", "appimage", "package":
		if m.URL == "" && m.URLAMD64 == "" && m.URLARM64 == "" {
			return fmt.Errorf("%s install needs a url", m.Type)
		}
		if m.Type != "package" && m.Binary == "" {
			return fmt.Errorf("%s install needs a binary name", m.Type)
		}
	case "command":
		if len(m.Commands) == 0 {
			return fmt.Errorf("command install needs at least one command")
		}
	case "aur":
		if m.Package == "" {
			return fmt.Errorf("aur install needs a package")
		}
	case "pm":
		if m.Package == "" {
			return fmt.Errorf("pm install needs a package")
		}
	case "flatpak":
		if m.Package == "" {
			return fmt.Errorf("flatpak install needs a package")
		}
	case "git":
		if m.URL == "" && m.Repo == "" {
			return fmt.Errorf("git install needs a url or repo")
		}
		if m.Binary == "" {
			return fmt.Errorf("git install needs a binary name")
		}
	default:
		return fmt.Errorf("unknown install type %q", m.Type)
	}
	return nil
}

// FamilyOfPM is a convenience for code that only has a manager id.
func FamilyOfPM(pm string) string {
	switch pm {
	case "dnf":
		return "fedora"
	case "apt":
		return "debian"
	case "pacman":
		return "arch"
	case "zypper":
		return "suse"
	case "apk":
		return "alpine"
	case "xbps":
		return "void"
	}
	return "unknown"
}

// DefaultDir is where init looks for user catalog additions.
func DefaultDir() string {
	home := detect.Home()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "init", "catalog")
}
