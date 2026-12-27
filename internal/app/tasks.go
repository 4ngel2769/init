package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"init/internal/catalog"
	"init/internal/config"
	"init/internal/detect"
	"init/internal/dotfiles"
	"init/internal/session"
	"init/internal/ui"
)

// buildTasks turns the current selections into an ordered task list.
//
// Order matters: dependencies first (the downloader needs curl or wget), then
// repositories, then the package index refresh, then the grouped native
// install, and finally one task per third-party app so a failure is isolated.
func (m *Model) buildTasks() {
	m.tasks = nil
	pm := m.info.PM.ID
	target := m.target()
	selected := m.selectedNative()
	repos := m.cat.ReposFor(selected, m.info.Distro.Family)

	if m.installDeps && len(m.missing) > 0 {
		var pkgs []string
		for _, d := range m.missing {
			pkgs = append(pkgs, detect.PackageFor(pm, d.Dep))
		}
		pkgs = dedupe(pkgs)
		title := "Installing dependencies [" + strings.Join(pkgs, ", ") + "]"
		m.tasks = append(m.tasks, task{
			title:    title,
			progress: -1,
			run: func(ctx context.Context) error {
				return m.engine.InstallPackages(ctx, pkgs...)
			},
		})
	}

	m.buildShellTasks(target)
	m.buildSessionTasks()
	m.buildDotfileTasks(pm)

	for _, r := range repos {
		r := r
		m.tasks = append(m.tasks, task{
			title:    "Enabling " + r.Name,
			progress: -1,
			run: func(ctx context.Context) error {
				return m.engine.EnsureRepo(ctx, r)
			},
		})
	}

	if len(selected) > 0 {
		var pkgs []string
		for _, a := range selected {
			if p := a.PackageFor(target); p != "" {
				pkgs = append(pkgs, p)
			}
		}
		pkgs = dedupe(pkgs)
		if len(pkgs) > 0 {
			m.tasks = append(m.tasks, task{
				title:    "Refreshing package index",
				progress: -1,
				run: func(ctx context.Context) error {
					return m.engine.UpdateSystem(ctx)
				},
			})
			m.tasks = append(m.tasks, task{
				title:    "Installing native packages [" + strings.Join(pkgs, ", ") + "]",
				progress: -1,
				apps:     len(selected),
				run: func(ctx context.Context) error {
					return m.engine.InstallPackages(ctx, pkgs...)
				},
			})
		}
	}

	for _, app := range m.selectedThird() {
		app := app
		m.tasks = append(m.tasks, task{
			title:    "Installing " + app.Name,
			progress: -1,
			apps:     1,
			run: func(ctx context.Context) error {
				return m.engine.InstallThirdParty(ctx, app)
			},
		})
	}
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// taskPreview summarises the work for the review screen without building
// closures.
func (m *Model) taskPreview() []string {
	var lines []string
	if m.installDeps && len(m.missing) > 0 {
		names := make([]string, 0, len(m.missing))
		for _, d := range m.missing {
			names = append(names, detect.PackageFor(m.info.PM.ID, d.Dep))
		}
		lines = append(lines, "install "+strings.Join(dedupe(names), ", "))
	}
	if shells := m.selectedShells(); len(shells) > 0 {
		names := make([]string, 0, len(shells))
		for _, s := range shells {
			names = append(names, s.Name)
		}
		lines = append(lines, "shells "+strings.Join(names, ", "))
		if prompt, ok := m.chosenPrompt(); ok {
			line := "prompt " + prompt.Name
			if theme := m.chosenTheme(); theme != "" {
				line += " (" + theme + ")"
			}
			lines = append(lines, line)
		}
		if def, ok := m.defaultShell(); ok {
			lines = append(lines, "default shell "+def.Name)
		}
	}
	selected := m.selectedNative()
	for _, r := range m.cat.ReposFor(selected, m.info.Distro.Family) {
		lines = append(lines, "enable "+r.Name)
	}
	if len(selected) > 0 {
		names := make([]string, 0, len(selected))
		for _, a := range selected {
			names = append(names, a.Name)
		}
		lines = append(lines, "install "+strings.Join(names, ", "))
	}
	for _, a := range m.selectedThird() {
		lines = append(lines, "install "+a.Name)
	}
	if s, ok := m.selectedSession(); ok {
		line := "session " + s.Label
		if dm, ok := m.selectedManager(); ok {
			line += " + " + dm.Label
		}
		lines = append(lines, line)
	}
	if m.dotfileSelection().Shell != "" || m.dotfileSelection().Session != "" {
		lines = append(lines, "dotfiles "+strings.Join(m.dotfileLayerNames(), ", "))
	}
	if len(lines) == 0 {
		lines = append(lines, "nothing selected")
	}
	return lines
}

// thirdMeta formats a GitHub URL as the bracketed repository label.
func repoLabel(url string) string {
	s := strings.TrimSuffix(strings.TrimPrefix(url, "https://"), "/")
	s = strings.TrimPrefix(s, "http://")
	return s
}

// categoryHeader builds the non-selectable group title row.
func (m *Model) categoryHeader(cat catalog.Category) ui.ListItem {
	info := catalog.CategoryInfoFor(cat)
	return ui.ListItem{
		Header:      true,
		Name:        info.Label,
		HeaderColor: m.pal.Color(info.Color),
	}
}

// categoryColor is the name colour shared by every app in a category.
func (m *Model) categoryColor(cat catalog.Category) string {
	return m.pal.Color(catalog.CategoryColor(cat))
}

// buildShellRows draws the shell list. It has a single group header so the
// cursor-skipping and scroll behavior match the software lists.
func (m *Model) buildShellRows() []ui.ListItem {
	items := make([]ui.ListItem, 0, len(m.shells)+1)
	items = append(items, ui.ListItem{
		Header:      true,
		Name:        "Terminal shells",
		HeaderColor: m.pal.Color("lightblue"),
	})
	for _, s := range m.shells {
		items = append(items, ui.ListItem{
			ID:        s.ID,
			Name:      s.Name,
			Desc:      s.Desc,
			NameColor: m.pal.Color("lightblue"),
		})
	}
	return items
}

// buildNativeRows groups the first-party apps by category, inserting a header
// before each group. Non-header rows map 1:1 to m.native.
func (m *Model) buildNativeRows() []ui.ListItem {
	items := make([]ui.ListItem, 0, len(m.native)+len(catalog.Categories()))
	var last catalog.Category
	for i, a := range m.native {
		cat := catalog.CategoryFor(a.Category)
		if i == 0 || cat != last {
			items = append(items, m.categoryHeader(cat))
			last = cat
		}
		items = append(items, ui.ListItem{
			ID:        a.ID,
			Name:      a.Name,
			Desc:      a.Desc,
			NameColor: m.categoryColor(cat),
		})
	}
	return items
}

// buildThirdRows groups the third-party apps by category. The repository label
// is bracketed and muted, matching the annotation style in the brief.
func (m *Model) buildThirdRows() []ui.ListItem {
	items := make([]ui.ListItem, 0, len(m.third)+len(catalog.Categories()))
	var last catalog.Category
	for i, a := range m.third {
		cat := catalog.CategoryFor(a.Category)
		if i == 0 || cat != last {
			items = append(items, m.categoryHeader(cat))
			last = cat
		}
		item := ui.ListItem{
			ID:        a.ID,
			Name:      a.Name,
			Meta:      repoLabel(a.URL),
			Desc:      a.Desc,
			NameColor: m.categoryColor(cat),
		}
		if !m.appAvailable(a) {
			item.Disabled = true
			item.Suffix = a.UnavailableNote(m.target(), m.info.Platform)
		}
		items = append(items, item)
	}
	return items
}

// nativeAppAt maps a list row back to an index in m.native, or -1 for a
// category header.
func (m *Model) nativeAppAt(row int) int {
	return appAtRow(m.nativeRows, row, len(m.native))
}

func (m *Model) thirdAppAt(row int) int {
	return appAtRow(m.thirdRows, row, len(m.third))
}

func appAtRow(rows []ui.ListItem, row, apps int) int {
	if row < 0 || row >= len(rows) || rows[row].Header {
		return -1
	}
	index := 0
	for i := 0; i < row; i++ {
		if !rows[i].Header {
			index++
		}
	}
	if index >= apps {
		return -1
	}
	return index
}

// skippedCount reports how many tasks the user skipped after a failure.
func (m *Model) skippedCount() int {
	n := 0
	for _, t := range m.tasks {
		if t.status == ui.TaskSkipped {
			n++
		}
	}
	return n
}

// installedApps counts the apps whose install task finished successfully, so
// the completion screen reports real installs rather than selections.
func (m *Model) installedApps() int {
	n := 0
	for _, t := range m.tasks {
		if t.status == ui.TaskDone {
			n += t.apps
		}
	}
	return n
}

// distroItems builds the manual distribution rows.
func (m *Model) distroItems() []ui.ListItem {
	items := make([]ui.ListItem, 0, len(detect.Options))
	for _, o := range detect.Options {
		items = append(items, ui.ListItem{
			ID:   o.Distro.ID,
			Name: o.Distro.Name,
			Desc: o.PM.Name,
			Meta: detect.FamilyName(o.Distro.Family),
		})
	}
	return items
}

func (m *Model) pmItems() []ui.ListItem {
	items := make([]ui.ListItem, 0, len(m.pmOptions))
	for _, p := range m.pmOptions {
		items = append(items, ui.ListItem{ID: p.ID, Name: p.Name})
	}
	return items
}

// taskViews converts internal tasks to the renderer's shape.
func (m *Model) taskViews() []ui.Task {
	out := make([]ui.Task, len(m.tasks))
	for i, t := range m.tasks {
		out[i] = ui.Task{
			Title:    t.title,
			Detail:   t.detail,
			Status:   t.status,
			Progress: t.progress,
		}
	}
	return out
}

func (m *Model) progress() float64 {
	if len(m.tasks) == 0 {
		return 0
	}
	done := 0
	for _, t := range m.tasks {
		if t.status == ui.TaskDone || t.status == ui.TaskSkipped {
			done++
		}
	}
	return float64(done) / float64(len(m.tasks))
}

func (m *Model) installSummary() string {
	if m.failed {
		return "installation stopped"
	}
	if m.finished {
		return fmt.Sprintf("%d task(s) complete", len(m.tasks))
	}
	return "installing"
}

// failureGroups collapses repeated error text so the completion screen can list
// what failed without repeating the same line ten times.
func (m *Model) failureGroups() []string {
	counts := map[string]int{}
	var order []string
	for _, t := range m.tasks {
		if t.status != ui.TaskFailed {
			continue
		}
		msg := firstLine(t.detail)
		if msg == "" {
			msg = t.title
		}
		if counts[msg] == 0 {
			order = append(order, msg)
		}
		counts[msg]++
	}
	out := make([]string, 0, len(order))
	for _, msg := range order {
		if counts[msg] > 1 {
			out = append(out, fmt.Sprintf("%s (x%d)", msg, counts[msg]))
		} else {
			out = append(out, msg)
		}
	}
	return out
}

// buildShellTasks adds the optional shell, prompt framework, theme and default
// shell changes ahead of the app installs.
func (m *Model) buildShellTasks(target catalog.Target) {
	shells := m.selectedShells()
	if len(shells) == 0 {
		return
	}
	var pkgs []string
	for _, s := range shells {
		if p := s.PackageFor(target); p != "" {
			pkgs = append(pkgs, p)
		}
	}
	if len(pkgs) > 0 {
		pkgs = dedupe(pkgs)
		m.tasks = append(m.tasks, task{
			title:    "Installing shells [" + strings.Join(pkgs, ", ") + "]",
			progress: -1,
			run: func(ctx context.Context) error {
				return m.engine.InstallPackages(ctx, pkgs...)
			},
		})
	}
	for _, s := range shells {
		s := s
		if s.PackageFor(target) != "" || s.Script == "" {
			continue
		}
		m.tasks = append(m.tasks, task{
			title:    "Installing " + s.Name,
			progress: -1,
			run: func(ctx context.Context) error {
				return m.engine.InstallScript(ctx, s.Name, s.Script, s.Args, s.Binary())
			},
		})
	}

	if prompt, ok := m.chosenPrompt(); ok {
		m.tasks = append(m.tasks, task{
			title:    "Installing " + prompt.Name,
			progress: -1,
			run: func(ctx context.Context) error {
				if len(prompt.Commands) == 0 {
					return m.engine.InstallScript(ctx, prompt.Name, prompt.Script, prompt.Args, "")
				}
				for _, line := range prompt.Commands {
					if err := m.engine.Shell(ctx, line, false); err != nil {
						return err
					}
				}
				return nil
			},
		})
		if theme := m.chosenTheme(); theme != "" {
			m.tasks = append(m.tasks, task{
				title:    "Applying " + prompt.Name + " theme " + theme,
				progress: -1,
				run: func(ctx context.Context) error {
					return m.applyShellTheme(ctx, prompt, theme)
				},
			})
		}
	}

	if first, ok := m.defaultShell(); ok && first.Binary() != "" {
		m.tasks = append(m.tasks, task{
			title:    "Setting " + first.Name + " as the default shell",
			progress: -1,
			run: func(ctx context.Context) error {
				return m.setDefaultShell(ctx, first.Binary())
			},
		})
	}
}

// buildSessionTasks installs the chosen desktop environment or window manager
// and its display manager. Servers never reach this code because the session
// screen is skipped for them.
func (m *Model) buildSessionTasks() {
	s, ok := m.selectedSession()
	if !ok {
		return
	}
	sessPkg := s.PackageFor(m.info.Distro.ID, m.info.Distro.Family, m.info.PM.ID)
	if sessPkg != "" {
		m.tasks = append(m.tasks, task{
			title:    "Installing " + s.Label,
			progress: -1,
			run: func(ctx context.Context) error {
				return m.engine.InstallPackages(ctx, sessPkg)
			},
		})
	}
	dm, ok := m.selectedManager()
	if !ok {
		return
	}
	dmPkg := session.PackageFor(dm.Packages, m.info.Distro.ID, m.info.Distro.Family, m.info.PM.ID)
	if dmPkg == "" {
		return
	}
	m.tasks = append(m.tasks, task{
		title:    "Installing " + dm.Label,
		progress: -1,
		run: func(ctx context.Context) error {
			return m.engine.InstallPackages(ctx, dmPkg)
		},
	})
}

// buildDotfileTasks links the selected layers into the home directory. A file
// that is already a link to the same source is left alone, so a second run is
// a no-op.
func (m *Model) buildDotfileTasks(pm string) {
	if m.dotfilesRoot == "" {
		return
	}
	sel := m.dotfileSelection()
	if sel.Shell == "" && sel.Session == "" {
		return
	}
	layers := dotfiles.Deployer{Root: m.dotfilesRoot}.Layers(sel)
	if len(layers) == 0 {
		return
	}
	names := m.dotfileLayerNames()
	m.tasks = append(m.tasks, task{
		title:    "Linking dotfiles [" + strings.Join(names, ", ") + "]",
		progress: -1,
		run: func(ctx context.Context) error {
			d := dotfiles.Deployer{
				Root:       m.dotfilesRoot,
				Home:       detect.Home(),
				BackupRoot: config.BackupDir(),
				DryRun:     m.dryRun,
				Logf:       m.logf,
			}
			res, err := d.Deploy(sel)
			if err != nil {
				return err
			}
			for _, warning := range res.Warnings {
				m.logf("dotfiles: %s", warning)
			}
			if res.BackupDir != "" {
				m.logf("dotfiles: previous files moved to %s", res.BackupDir)
			}
			return nil
		},
	})
}

// dotfileSelection maps the run's choices onto dotfile layers.
func (m *Model) dotfileSelection() dotfiles.Selection {
	sel := dotfiles.Selection{Platform: m.info.Platform, Extra: m.dotfileExtra}
	if s, ok := m.selectedSession(); ok {
		sel.Session = s.Dotfiles
		if sel.Session == "" {
			sel.Session = s.ID
		}
	}
	if def, ok := m.defaultShell(); ok {
		sel.Shell = def.ID
	}
	if p, ok := m.chosenPrompt(); ok {
		sel.Prompt = p.ID
	}
	return sel
}

// dotfileLayerNames lists the layers that would be deployed, for previews.
func (m *Model) dotfileLayerNames() []string {
	if m.dotfilesRoot == "" {
		return nil
	}
	layers := dotfiles.Deployer{Root: m.dotfilesRoot}.Layers(m.dotfileSelection())
	names := make([]string, 0, len(layers))
	for _, l := range layers {
		names = append(names, l.Name)
	}
	return names
}

// logf writes a line to the run log when one is open.
func (m *Model) logf(format string, args ...any) {
	if m.log == nil {
		return
	}
	fmt.Fprintf(m.log, format+"\n", args...)
}

func (m *Model) chosenTheme() string {
	if m.themeCursor < 0 || m.themeCursor >= len(m.themeOptions) {
		return ""
	}
	return m.themeOptions[m.themeCursor]
}

// applyShellTheme writes the chosen theme into the shell configuration. The
// oh-my-zsh themes are names in .zshrc; oh-my-posh themes are JSON presets.
func (m *Model) applyShellTheme(ctx context.Context, prompt catalog.Prompt, theme string) error {
	if prompt.ThemeKey != "" && prompt.ThemeFile != "" {
		themeFile := detect.ExpandPath(prompt.ThemeFile)
		line := fmt.Sprintf(
			`file=%s; touch "$file"; if grep -q '^%s=' "$file"; then sed -i 's|^%s=.*|%s="%s"|' "$file"; else echo '%s="%s"' >> "$file"; fi`,
			shellQuote(themeFile), prompt.ThemeKey, prompt.ThemeKey, prompt.ThemeKey, theme, prompt.ThemeKey, theme)
		return m.engine.Shell(ctx, line, false)
	}
	if prompt.ThemeURL == "" {
		return nil
	}
	url := strings.ReplaceAll(prompt.ThemeURL, "{{theme}}", theme)
	dest := detect.ExpandPath("~/.config/oh-my-posh/" + theme + ".omp.json")
	if err := detectMkdirAll(dest); err != nil {
		return err
	}
	if err := m.engine.Download(ctx, url, dest); err != nil {
		return err
	}
	shell := ""
	if s, ok := m.defaultShell(); ok {
		shell = s.ID
	}
	rc := rcFile(shell)
	if rc == "" {
		return nil
	}
	rc = detect.ExpandPath(rc)
	var initLine string
	switch shell {
	case "fish":
		initLine = fmt.Sprintf(`oh-my-posh init fish --config %s | source`, shellQuote(dest))
	case "pwsh":
		initLine = fmt.Sprintf(`oh-my-posh init pwsh --config %s | Invoke-Expression`, shellQuote(dest))
	default:
		initLine = fmt.Sprintf(`eval "$(oh-my-posh init %s --config %s)"`, shell, shellQuote(dest))
	}
	line := fmt.Sprintf(`file=%s; mkdir -p "$(dirname "$file")"; touch "$file"; grep -q 'oh-my-posh init' "$file" || echo %s >> "$file"`,
		shellQuote(rc), shellQuote(initLine))
	return m.engine.Shell(ctx, line, false)
}

func (m *Model) setDefaultShell(ctx context.Context, binary string) error {
	user := os.Getenv("USER")
	if user == "" {
		user = m.username
	}
	lookup := fmt.Sprintf("bin=$(command -v %s)", binary)
	if path := m.engine.LookupBinary(binary); path != "" {
		lookup = "bin=" + shellQuote(path)
	}
	line := fmt.Sprintf(
		`%s || { echo '%s not found'; exit 1; }; grep -qx "$bin" /etc/shells 2>/dev/null || echo "$bin" >> /etc/shells; if command -v chsh >/dev/null && chsh -s "$bin" %s; then exit 0; fi; usermod -s "$bin" %s`,
		lookup, binary, shellQuote(user), shellQuote(user))
	return m.engine.Shell(ctx, line, true)
}

// rcFile is the startup file a shell reads for interactive sessions.
func rcFile(shell string) string {
	switch shell {
	case "zsh":
		return "~/.zshrc"
	case "bash":
		return "~/.bashrc"
	case "fish":
		return "~/.config/fish/config.fish"
	case "pwsh":
		return "~/.config/powershell/Microsoft.PowerShell_profile.ps1"
	}
	return ""
}

// shellQuote wraps a value in single quotes for sh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func detectMkdirAll(path string) error {
	return os.MkdirAll(filepath.Dir(path), 0o755)
}

// catalogAppSelected is a helper for tests and logging.
func (m *Model) catalogAppSelected(id string) bool {
	if m.nativeSel[id] {
		return true
	}
	return m.thirdSel[id]
}
