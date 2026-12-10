// Package app is the Bubble Tea application: the screens, their state
// machine, and the two presentations (TUI and CLI).
package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"init/internal/bank"
	"init/internal/catalog"
	"init/internal/config"
	"init/internal/detect"
	"init/internal/installer"
	"init/internal/preset"
	"init/internal/session"
	"init/internal/theme"
	"init/internal/ui"
)

// screen is one step of the setup flow.
type screen int

const (
	screenWelcome screen = iota
	screenPlatform
	screenDetect
	screenConfirm
	screenPreset
	screenSession
	screenDistro
	screenPM
	screenDeps
	screenDepsConfirm
	screenShellAsk
	screenShell
	screenShellPrompt
	screenShellTheme
	screenNative
	screenThird
	screenReview
	screenInstall
	screenDone
)

type detectMsg struct{ info detect.Info }
type depsMsg struct{ missing []detect.MissingDep }
type tickMsg time.Time
type taskDoneMsg struct {
	index int
	err   error
}
type sudoMsg struct{ err error }

// task is one line in the install progress list.
type task struct {
	title    string
	detail   string
	status   ui.TaskStatus
	progress float64
	apps     int // apps installed by this task, for the completion summary
	run      func(context.Context) error
}

// Model is the whole application state.
type Model struct {
	cfg      config.Config
	pal      theme.Palette
	cat      catalog.Catalog
	minimal  bool
	dryRun   bool
	version  string
	username string

	width  int
	height int
	frame  int

	screen   screen
	focus    int
	platform int  // platformServer, platformDesktop or platformLaptop
	choice   int  // yes/no cursor, and the platform picker before it is stored
	active   bool // arrow keys have highlighted a yes/no option

	info       detect.Info
	detected   bool
	detectFail error

	distroState ui.ListState
	pmState     ui.ListState
	pmOptions   []detect.PackageManager

	native     []catalog.NativeApp
	third      []catalog.ThirdParty
	nativeSel  map[string]bool
	thirdSel   map[string]bool
	nativeList ui.ListState
	thirdList  ui.ListState
	nativeRows []ui.ListItem
	thirdRows  []ui.ListItem
	showLegend bool

	shells        []catalog.Shell
	shellOn       bool
	shellSel      map[string]bool
	shellList     ui.ListState
	shellRows     []ui.ListItem
	promptOptions []catalog.Prompt
	promptCursor  int
	promptID      string
	themeOptions  []string
	themeCursor   int
	themeList     ui.ListState
	shellDefault  string

	missing      []detect.MissingDep
	depsChecked  bool
	installDeps  bool
	installError string

	// Content that comes from a bank rather than the binary. Presets, session
	// data and dotfiles are optional; the flow still works without them.
	presets       []preset.Preset
	presetCursor  int
	presetID      string
	presetMatched []bool
	presetReasons []string
	dotfileExtra  []string

	sessions     session.Set
	sessionIDs   []string
	sessionRows  []ui.ListItem
	sessionList  ui.ListState
	sessionID    string
	dmOptions    []session.Manager
	dmID         string
	dotfilesRoot string

	bankRef       string
	bankWarnings  []string
	bankConflicts []bank.Conflict

	engine     *installer.Engine
	tasks      []task
	taskIndex  int
	installing bool
	finished   bool
	failed     bool

	ctx     context.Context
	cancel  context.CancelFunc
	log     *os.File
	logPath string

	pendingInstall bool

	// exitCode is what the process returns: a run with failed tasks exits
	// non-zero so scripts and CI can tell.
	exitCode int
}

// ExitCode is the process status for this run.
func (m *Model) ExitCode() int { return m.exitCode }

// New builds the application.
func New(cfg config.Config, cat catalog.Catalog, dryRun bool, version string) *Model {
	mode := theme.Dark
	switch cfg.Theme {
	case "light":
		mode = theme.Light
	case "dark":
		mode = theme.Dark
	default:
		mode = theme.DetectMode()
	}
	name := os.Getenv("USER")
	if name == "" {
		if u, err := user.Current(); err == nil {
			name = u.Username
		}
	}
	if name == "" {
		name = "user"
	}
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		name = name[i+1:]
	}
	presets, _ := preset.Load()
	return &Model{
		cfg:       cfg,
		pal:       theme.New(mode),
		cat:       cat,
		minimal:   cfg.Minimal(),
		dryRun:    dryRun,
		version:   version,
		username:  name,
		width:     80,
		height:    24,
		nativeSel: map[string]bool{},
		thirdSel:  map[string]bool{},
		shellSel:  map[string]bool{},
		presets:   presets,
		sessions:  session.Default(),
	}
}

// Content is the optional data a bank contributes to a run. Everything here is
// an overlay: empty fields fall back to embedded behaviour.
type Content struct {
	Presets  []preset.Preset
	Sessions session.Set
	// Dotfiles is the root directory that contains shared/, shell/ and the
	// other dotfile layers.
	Dotfiles string
	// Preset selects a preset before the interface starts, for the CLI and for
	// scripted runs.
	Preset string
	// BankRef names the content version in use.
	BankRef   string
	Warnings  []string
	Conflicts []bank.Conflict
}

// SetContent installs bank-provided data and any pre-selected preset.
func (m *Model) SetContent(c Content) {
	if len(c.Presets) > 0 {
		m.presets = c.Presets
	}
	if len(c.Sessions.Sessions) > 0 || len(c.Sessions.Managers) > 0 {
		m.sessions = c.Sessions
	}
	m.dotfilesRoot = c.Dotfiles
	m.presetID = c.Preset
	m.bankRef = c.BankRef
	m.bankWarnings = append(m.bankWarnings, c.Warnings...)
	m.bankConflicts = append(m.bankConflicts, c.Conflicts...)
}

// target is the machine catalog methods are resolved for.
func (m *Model) target() catalog.Target {
	return catalog.Target{PM: m.info.PM.ID, Distro: m.info.Distro.ID, Family: m.info.Distro.Family}
}

// appAvailable reports whether an app can be installed here, including the
// platform gate (some apps make no sense on a server).
func (m *Model) appAvailable(a catalog.ThirdParty) bool {
	return a.Available(m.target()) && a.SupportsPlatform(m.info.Platform)
}

// persistProfile saves what was detected and chosen. Detection stays
// authoritative: the profile only shortens the next run.
func (m *Model) persistProfile() {
	p := config.LoadProfile()
	if m.info.Distro.ID != "" {
		p.Distro = m.info.Distro.ID
	}
	if m.info.Distro.Family != "" {
		p.Family = m.info.Distro.Family
	}
	if m.info.PM.ID != "" {
		p.PM = m.info.PM.ID
	}
	if m.info.Platform != "" {
		p.Platform = m.info.Platform
	}
	if m.presetID != "" {
		p.Preset = m.presetID
	}
	if s, ok := m.defaultShell(); ok {
		p.Shell = s.ID
	}
	if pr, ok := m.chosenPrompt(); ok {
		p.Prompt = pr.ID
	}
	p.Session = m.sessionID
	_ = p.Save()
}

// Close releases the log file.
func (m *Model) Close() {
	if m.cancel != nil {
		m.cancel()
	}
	if m.log != nil {
		_ = m.log.Close()
		m.log = nil
	}
}

// Init starts detection and the animation clock.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.tick()}
	if !m.detected {
		cmds = append(cmds, detectCmd())
	}
	return tea.Batch(cmds...)
}

func detectCmd() tea.Cmd {
	return func() tea.Msg { return detectMsg{info: detect.Detect()} }
}

func depsCmd() tea.Cmd {
	return func() tea.Msg {
		return depsMsg{missing: detect.CheckDeps(detect.DefaultDeps)}
	}
}

func (m *Model) tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update handles messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		m.frame++
		if m.screen == screenInstall && m.engine != nil {
			if i := m.runningTask(); i >= 0 {
				if out := m.engine.LastOutput(); out != "" {
					m.tasks[i].detail = out
				}
			}
		}
		return m, m.tick()
	case detectMsg:
		m.info = msg.info
		m.detected = true
		m.detectFail = nil
		m.persistProfile()
		if m.screen == screenDetect {
			return m, m.afterDetect()
		}
		return m, nil
	case depsMsg:
		m.missing = msg.missing
		m.depsChecked = true
		if m.screen == screenDeps {
			if len(m.missing) == 0 {
				return m, m.enterShellAsk()
			}
			m.screen = screenDepsConfirm
			m.focus, m.active = 0, false
			m.choice = 0
		}
		return m, nil
	case sudoMsg:
		if msg.err != nil {
			m.installError = "sudo authentication failed: " + msg.err.Error()
			m.failed = true
			m.finished = true
			m.exitCode = 1
			return m, nil
		}
		return m, m.beginTasks()
	case taskDoneMsg:
		return m.handleTaskDone(msg)
	case tea.KeyMsg:
		return m.updateKeys(msg)
	case tea.MouseMsg:
		return m.updateMouse(msg)
	}
	return m, nil
}

func (m *Model) updateKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		m.Close()
		return m, tea.Quit
	}
	switch m.screen {
	case screenWelcome:
		if key == "enter" || key == " " || key == "c" {
			return m, m.enterPlatform()
		}
	case screenPlatform:
		return m.keysPlatform(key)
	case screenDetect:
		// Waiting on detection; nothing to do.
	case screenConfirm:
		return m.keysConfirm(key)
	case screenPreset:
		return m.keysPreset(key)
	case screenSession:
		return m.keysSession(key)
	case screenDistro:
		return m.keysList(key, &m.distroState, len(detect.Options), func() tea.Cmd {
			m.info.Distro = detect.Options[m.distroState.Cursor].Distro
			m.info.PM = detect.Options[m.distroState.Cursor].PM
			return m.enterPM()
		})
	case screenPM:
		return m.keysList(key, &m.pmState, len(m.pmOptions), func() tea.Cmd {
			m.info.PM = m.pmOptions[m.pmState.Cursor]
			m.info.Distro.Family = catalog.FamilyOfPM(m.info.PM.ID)
			return m.enterPreset()
		})
	case screenDeps:
		// Waiting on the check.
	case screenDepsConfirm, screenShellAsk:
		return m.keysConfirm(key)
	case screenShell:
		return m.keysShell(key)
	case screenShellPrompt:
		return m.keysShellPrompt(key)
	case screenShellTheme:
		return m.keysShellTheme(key)
	case screenNative:
		return m.keysNative(key)
	case screenThird:
		return m.keysThird(key)
	case screenReview:
		return m.keysReview(key)
	case screenInstall:
		return m.keysInstall(key)
	case screenDone:
		switch key {
		case "enter", "q", " ":
			m.Close()
			return m, tea.Quit
		case "m", "e":
			return m, m.enterNative()
		case "r":
			if m.exitCode != 0 {
				return m, m.retryTask()
			}
		}
	}
	return m, nil
}

func (m *Model) keysPlatform(key string) (tea.Model, tea.Cmd) {
	const items = 3
	switch key {
	case "left", "h", "shift+tab":
		if m.focus == 0 {
			if m.platformCursor() > 0 {
				m.setPlatformCursor(m.platformCursor() - 1)
			}
		} else {
			m.focus = 0
		}
	case "right", "l", "tab":
		if m.focus == 0 {
			if m.platformCursor() < items-1 {
				m.setPlatformCursor(m.platformCursor() + 1)
			}
		} else {
			m.focus = 0
		}
	case "enter", "c", " ":
		return m, m.enterDetect()
	}
	return m, nil
}

func (m *Model) platformCursor() int { return m.platform }

func (m *Model) setPlatformCursor(i int) {
	if i < 0 {
		i = 0
	}
	if i > 2 {
		i = 2
	}
	m.platform = i
}

func (m *Model) keysConfirm(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "left", "h", "a", "right", "l", "d":
		m.choice = 1 - m.choice
		m.active = true
	case "y", "Y":
		m.choice, m.active = 0, true
		return m, m.yesNo(0)
	case "n", "N":
		m.choice, m.active = 1, true
		return m, m.yesNo(1)
	case "enter", " ":
		return m, m.yesNo(m.choice)
	}
	return m, nil
}

// yesNo runs the action behind a yes/no prompt on the current screen.
func (m *Model) yesNo(choice int) tea.Cmd {
	switch m.screen {
	case screenConfirm:
		if choice == 0 {
			return m.confirmYes()
		}
		return m.confirmNo()
	case screenDepsConfirm:
		if choice == 0 {
			return m.depsYes()
		}
		return m.depsNo()
	case screenShellAsk:
		if choice == 0 {
			return m.enterShell()
		}
		m.shellOn = false
		m.shellSel = map[string]bool{}
		m.promptID = ""
		m.themeOptions = nil
		m.themeCursor = 0
		return m.enterNative()
	}
	return nil
}

const (
	platformServer = iota
	platformDesktop
	platformLaptop
)

func (m *Model) platformName() string {
	switch m.platform {
	case platformServer:
		return "server"
	case platformLaptop:
		return "laptop"
	default:
		return "desktop"
	}
}

func (m *Model) enterPlatform() tea.Cmd {
	m.screen = screenPlatform
	m.focus = 0
	m.platform = platformDesktop
	m.choice = 0
	return nil
}

func (m *Model) enterDetect() tea.Cmd {
	if m.detected {
		return m.afterDetect()
	}
	m.screen = screenDetect
	m.focus = 0
	return detectCmd()
}

func (m *Model) afterDetect() tea.Cmd {
	if m.info.PM.ID == "" {
		// No package manager to drive; the manual picker lets the user pick a
		// distribution and its conventional manager.
		return m.enterDistro("")
	}
	m.screen = screenConfirm
	m.focus, m.active = 0, false
	m.choice = 0
	return nil
}

func (m *Model) confirmYes() tea.Cmd {
	if m.info.PM.ID == "" {
		return m.enterPM()
	}
	return m.enterPreset()
}

func (m *Model) confirmNo() tea.Cmd {
	return m.enterDistro("")
}

func (m *Model) enterDistro(note string) tea.Cmd {
	m.screen = screenDistro
	m.focus = 0
	m.distroState = ui.ListState{}
	if m.info.Distro.ID != "" {
		for i, o := range detect.Options {
			if o.Distro.Family == m.info.Distro.Family {
				m.distroState.Cursor = i
				break
			}
		}
	}
	m.distroList(len(detect.Options))
	return nil
}

func (m *Model) distroList(total int) {
	m.distroState.Clamp(total, m.visible(total))
}

// enterPM lets the user choose the package manager, starting on the family's
// conventional choice.
func (m *Model) enterPM() tea.Cmd {
	m.pmOptions = []detect.PackageManager{
		{ID: "dnf", Name: "DNF"},
		{ID: "apt", Name: "APT"},
		{ID: "pacman", Name: "pacman"},
		{ID: "zypper", Name: "Zypper"},
		{ID: "apk", Name: "apk"},
		{ID: "xbps", Name: "XBPS"},
	}
	m.pmState = ui.ListState{}
	family := m.info.Distro.Family
	if family == "" || family == "unknown" {
		family = catalog.FamilyOfPM(m.info.PM.ID)
	}
	for i, pm := range m.pmOptions {
		if pm.ID == m.info.PM.ID || pm.ID == detect.ManagerForFamily(family).ID {
			m.pmState.Cursor = i
			break
		}
	}
	m.screen = screenPM
	m.focus = 0
	m.pmState.Clamp(len(m.pmOptions), m.visible(len(m.pmOptions)))
	return nil
}

func (m *Model) enterDeps() tea.Cmd {
	m.screen = screenDeps
	m.focus = 0
	m.depsChecked = false
	m.missing = nil
	return depsCmd()
}

func (m *Model) depsYes() tea.Cmd {
	m.installDeps = true
	return m.enterShellAsk()
}

func (m *Model) depsNo() tea.Cmd {
	m.installDeps = false
	return m.enterShellAsk()
}

// enterShellAsk offers the optional shell customization step.
func (m *Model) enterShellAsk() tea.Cmd {
	m.screen = screenShellAsk
	m.focus, m.active = 0, false
	m.choice = 0
	return nil
}

// enterShell shows the shells that can be installed.
func (m *Model) enterShell() tea.Cmd {
	m.shellOn = true
	m.shells = m.cat.Shells
	m.shellRows = m.buildShellRows()
	m.screen = screenShell
	m.focus = 0
	m.selectFirst(&m.shellList, m.shellRows)
	return nil
}

// enterShellPrompt picks a prompt framework compatible with the first selected
// shell. Nothing selected or no framework simply continues to the app lists.
func (m *Model) enterShellPrompt() tea.Cmd {
	m.promptOptions = nil
	m.promptCursor = 0
	m.promptID = ""
	m.promptOptions = m.promptsForSelection()
	if len(m.promptOptions) == 0 {
		return m.enterNative()
	}
	m.screen = screenShellPrompt
	m.focus = 0
	return nil
}

// promptsForSelection lists the prompt frameworks that work with the selected
// shells.
func (m *Model) promptsForSelection() []catalog.Prompt {
	var out []catalog.Prompt
	for _, p := range m.cat.Prompts {
		for _, s := range m.selectedShells() {
			if p.SupportsShell(s.ID) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

func (m *Model) enterShellTheme() tea.Cmd {
	m.themeOptions = nil
	m.themeCursor = 0
	m.themeList = ui.ListState{}
	prompt, ok := m.chosenPrompt()
	if !ok {
		return m.enterNative()
	}
	m.themeOptions = prompt.Themes
	if len(m.themeOptions) == 0 {
		return m.enterNative()
	}
	m.screen = screenShellTheme
	m.focus = 0
	m.themeList.Clamp(len(m.themeOptions), m.visible(len(m.themeOptions)))
	return nil
}

func (m *Model) chosenPrompt() (catalog.Prompt, bool) {
	for _, p := range m.promptOptions {
		if p.ID == m.promptID {
			return p, true
		}
	}
	return catalog.Prompt{}, false
}

func (m *Model) selectedShells() []catalog.Shell {
	if !m.shellOn {
		return nil
	}
	var out []catalog.Shell
	for _, s := range m.shells {
		if m.shellSel[s.ID] {
			out = append(out, s)
		}
	}
	return out
}

// defaultShell is the shell made the login shell: the chosen prompt's shell
// when it is selected (oh-my-zsh implies zsh), otherwise the first selected.
func (m *Model) defaultShell() (catalog.Shell, bool) {
	shells := m.selectedShells()
	if len(shells) == 0 {
		return catalog.Shell{}, false
	}
	if p, ok := m.chosenPrompt(); ok && p.Shell != "" && p.Shell != "any" {
		for _, s := range shells {
			if s.ID == p.Shell {
				return s, true
			}
		}
	}
	return shells[0], true
}

func (m *Model) keysShell(key string) (tea.Model, tea.Cmd) {
	rows := m.shellRows
	visible := m.visible(len(rows))
	switch key {
	case "up", "k":
		ui.MoveSelectable(&m.shellList, rows, -1, visible)
	case "down", "j":
		ui.MoveSelectable(&m.shellList, rows, 1, visible)
	case "pgup":
		ui.MoveSelectable(&m.shellList, rows, -visible, visible)
	case "pgdown":
		ui.MoveSelectable(&m.shellList, rows, visible, visible)
	case " ":
		if m.focus == 0 {
			if i := appAtRow(rows, m.shellList.Cursor, len(m.shells)); i >= 0 {
				id := m.shells[i].ID
				m.shellSel[id] = !m.shellSel[id]
			}
		}
	case "tab":
		m.focus = (m.focus + 1) % 3
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
	case "left", "h":
		if m.focus > 1 {
			m.focus--
		}
	case "right", "l":
		if m.focus > 0 && m.focus < 2 {
			m.focus++
		}
	case "b", "esc":
		return m, m.enterShellAsk()
	case "c":
		return m, m.enterShellPrompt()
	case "enter":
		if m.focus == 1 {
			return m, m.enterShellAsk()
		}
		return m, m.enterShellPrompt()
	}
	return m, nil
}

func (m *Model) keysShellPrompt(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "tab":
		m.focus = (m.focus + 1) % 3
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
	case "left", "h":
		if m.focus == 0 {
			if m.promptCursor > 0 {
				m.promptCursor--
			}
		} else if m.focus > 1 {
			m.focus--
		}
	case "right", "l":
		if m.focus == 0 {
			if m.promptCursor < len(m.promptOptions)-1 {
				m.promptCursor++
			}
		} else if m.focus < 2 {
			m.focus++
		}
	case "b", "esc":
		return m, m.enterShell()
	case "enter", " ", "c":
		if m.focus == 1 {
			return m, m.enterShell()
		}
		if m.promptCursor < len(m.promptOptions) {
			m.promptID = m.promptOptions[m.promptCursor].ID
		}
		return m, m.enterShellTheme()
	}
	return m, nil
}

func (m *Model) keysShellTheme(key string) (tea.Model, tea.Cmd) {
	visible := m.visible(len(m.themeOptions))
	switch key {
	case "up", "k":
		m.themeList.Move(-1, len(m.themeOptions), visible)
	case "down", "j":
		m.themeList.Move(1, len(m.themeOptions), visible)
	case "pgup":
		m.themeList.Move(-visible, len(m.themeOptions), visible)
	case "pgdown":
		m.themeList.Move(visible, len(m.themeOptions), visible)
	case "tab":
		m.focus = (m.focus + 1) % 3
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
	case "left", "h":
		if m.focus > 1 {
			m.focus--
		}
	case "right", "l":
		if m.focus > 0 && m.focus < 2 {
			m.focus++
		}
	case "b", "esc":
		return m, m.enterShellPrompt()
	case "enter", " ", "c":
		if m.focus == 1 {
			return m, m.enterShellPrompt()
		}
		m.themeCursor = m.themeList.Cursor
		return m, m.enterNative()
	}
	return m, nil
}

func (m *Model) enterNative() tea.Cmd {
	m.native = m.cat.NativeFor(m.info.PM.ID)
	m.nativeRows = m.buildNativeRows()
	m.screen = screenNative
	m.focus = 0
	m.showLegend = false
	m.selectFirst(&m.nativeList, m.nativeRows)
	return nil
}

func (m *Model) enterThird() tea.Cmd {
	m.third = m.cat.ThirdPartyFor(m.target())
	m.thirdRows = m.buildThirdRows()
	m.screen = screenThird
	m.focus = 0
	m.showLegend = false
	m.selectFirst(&m.thirdList, m.thirdRows)
	return nil
}

// selectFirst resets a list to its first selectable row, skipping the leading
// category header.
func (m *Model) selectFirst(state *ui.ListState, rows []ui.ListItem) {
	*state = ui.ListState{}
	if first := ui.FirstSelectable(rows); first >= 0 {
		state.Cursor = first
	}
	state.Clamp(len(rows), m.visible(len(rows)))
}

func (m *Model) enterReview() tea.Cmd {
	m.screen = screenReview
	m.focus = 0
	return nil
}

func (m *Model) keysList(key string, state *ui.ListState, total int, choose func() tea.Cmd) (tea.Model, tea.Cmd) {
	visible := m.visible(total)
	switch key {
	case "up", "k":
		state.Move(-1, total, visible)
	case "down", "j":
		state.Move(1, total, visible)
	case "pgup":
		state.Move(-visible, total, visible)
	case "pgdown":
		state.Move(visible, total, visible)
	case "home", "g":
		state.Jump(0, total, visible)
	case "end", "G":
		state.Jump(total-1, total, visible)
	case "enter", " ":
		if choose != nil {
			return m, choose()
		}
	}
	return m, nil
}

func (m *Model) keysNative(key string) (tea.Model, tea.Cmd) {
	rows := m.nativeRows
	visible := m.visible(len(rows))
	switch key {
	case "up", "k":
		ui.MoveSelectable(&m.nativeList, rows, -1, visible)
	case "down", "j":
		ui.MoveSelectable(&m.nativeList, rows, 1, visible)
	case "pgup":
		ui.MoveSelectable(&m.nativeList, rows, -visible, visible)
	case "pgdown":
		ui.MoveSelectable(&m.nativeList, rows, visible, visible)
	case "home", "g":
		ui.JumpSelectable(&m.nativeList, rows, ui.FirstSelectable(rows), visible)
	case "end", "G":
		ui.JumpSelectable(&m.nativeList, rows, ui.LastSelectable(rows), visible)
	case " ":
		if m.focus == 0 {
			if i := m.nativeAppAt(m.nativeList.Cursor); i >= 0 {
				id := m.native[i].ID
				m.nativeSel[id] = !m.nativeSel[id]
			}
		}
	case "?":
		m.showLegend = !m.showLegend
	case "tab":
		m.focus = (m.focus + 1) % 3
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
	case "left", "h":
		if m.focus > 1 {
			m.focus--
		}
	case "right", "l":
		if m.focus > 0 && m.focus < 2 {
			m.focus++
		}
	case "b":
		return m, m.enterShellAsk()
	case "c":
		return m, m.enterThird()
	case "enter":
		switch m.focus {
		case 1:
			return m, m.enterShellAsk()
		default:
			return m, m.enterThird()
		}
	case "esc":
		if m.showLegend {
			m.showLegend = false
			return m, nil
		}
		return m, m.enterShellAsk()
	}
	return m, nil
}

func (m *Model) keysThird(key string) (tea.Model, tea.Cmd) {
	rows := m.thirdRows
	visible := m.visible(len(rows))
	switch key {
	case "up", "k":
		ui.MoveSelectable(&m.thirdList, rows, -1, visible)
	case "down", "j":
		ui.MoveSelectable(&m.thirdList, rows, 1, visible)
	case "pgup":
		ui.MoveSelectable(&m.thirdList, rows, -visible, visible)
	case "pgdown":
		ui.MoveSelectable(&m.thirdList, rows, visible, visible)
	case "home", "g":
		ui.JumpSelectable(&m.thirdList, rows, ui.FirstSelectable(rows), visible)
	case "end", "G":
		ui.JumpSelectable(&m.thirdList, rows, ui.LastSelectable(rows), visible)
	case " ":
		if m.focus == 0 {
			if i := m.thirdAppAt(m.thirdList.Cursor); i >= 0 && m.appAvailable(m.third[i]) {
				id := m.third[i].ID
				m.thirdSel[id] = !m.thirdSel[id]
			}
		}
	case "?":
		m.showLegend = !m.showLegend
	case "tab":
		m.focus = (m.focus + 1) % 3
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
	case "left", "h":
		if m.focus > 1 {
			m.focus--
		}
	case "right", "l":
		if m.focus > 0 && m.focus < 2 {
			m.focus++
		}
	case "b":
		return m, m.enterNative()
	case "c":
		return m, m.enterReview()
	case "enter":
		switch m.focus {
		case 1:
			return m, m.enterNative()
		default:
			return m, m.enterReview()
		}
	case "esc":
		if m.showLegend {
			m.showLegend = false
			return m, nil
		}
		return m, m.enterNative()
	}
	return m, nil
}

func (m *Model) keysReview(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "tab", "shift+tab":
		m.focus = (m.focus + 1) % 3
	case "left", "h":
		if m.focus > 1 {
			m.focus--
		}
	case "right", "l":
		if m.focus > 0 && m.focus < 2 {
			m.focus++
		}
	case "b", "esc":
		return m, m.enterThird()
	case "enter":
		if m.focus == 1 {
			return m, m.enterThird()
		}
		return m, m.startInstall()
	case "i", "c":
		return m, m.startInstall()
	}
	return m, nil
}

func (m *Model) keysInstall(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q":
		m.Close()
		return m, tea.Quit
	case "r":
		if m.failed && !m.installing {
			return m, m.retryTask()
		}
	case "s":
		if m.failed && !m.installing {
			return m, m.skipTask()
		}
	}
	return m, nil
}

func (m *Model) runningTask() int {
	for i := range m.tasks {
		if m.tasks[i].status == ui.TaskRunning {
			return i
		}
	}
	return -1
}

func (m *Model) selectedNative() []catalog.NativeApp {
	var out []catalog.NativeApp
	for _, a := range m.native {
		if m.nativeSel[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

func (m *Model) selectedThird() []catalog.ThirdParty {
	var out []catalog.ThirdParty
	for _, a := range m.third {
		if m.thirdSel[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

// visible is the number of rows a list may occupy right now.
func (m *Model) visible(total int) int {
	max := m.cfg.List.MaxVisible
	if max <= 0 || max > ui.MaxVisible {
		max = ui.MaxVisible
	}
	if m.height > 0 {
		// Leave room for the frame, heading, actions and hints.
		if cap := m.height - 12; cap < max {
			max = cap
		}
	}
	if max < 3 {
		max = 3
	}
	if total < max {
		max = total
	}
	if max < 1 {
		max = 1
	}
	return max
}

func (m *Model) handleTaskDone(msg taskDoneMsg) (tea.Model, tea.Cmd) {
	if msg.index < 0 || msg.index >= len(m.tasks) {
		return m, nil
	}
	t := &m.tasks[msg.index]
	if msg.err != nil {
		// Failures are collected, not fatal: the rest of the run continues and
		// the summary at the end groups what went wrong. One broken download
		// should not cost the user every other package.
		t.status = ui.TaskFailed
		t.detail = msg.err.Error()
		m.failed = true
		m.installError = msg.err.Error()
		return m, m.advance(msg.index)
	}
	t.status = ui.TaskDone
	t.progress = 1
	return m, m.advance(msg.index)
}

// advance starts the next pending task after from, skipping tasks the user
// already chose to skip. When none remain the run is complete.
func (m *Model) advance(from int) tea.Cmd {
	for next := from + 1; next < len(m.tasks); next++ {
		if m.tasks[next].status == ui.TaskSkipped || m.tasks[next].status == ui.TaskDone {
			continue
		}
		m.tasks[next].status = ui.TaskRunning
		m.installing = true
		return m.runTask(next)
	}
	m.installing = false
	m.finished = true
	m.screen = screenDone
	m.exitCode = 0
	for _, t := range m.tasks {
		if t.status == ui.TaskFailed {
			m.exitCode = 1
			break
		}
	}
	m.persistProfile()
	return nil
}

func (m *Model) runTask(i int) tea.Cmd {
	t := m.tasks[i]
	ctx := m.ctx
	return func() tea.Msg {
		err := t.run(ctx)
		return taskDoneMsg{index: i, err: err}
	}
}

// startInstall prepares the task list, authenticates sudo if needed, then runs
// the tasks one at a time.
func (m *Model) startInstall() tea.Cmd {
	m.screen = screenInstall
	m.focus = 0
	m.failed = false
	m.finished = false
	m.installError = ""
	m.exitCode = 0
	m.installDeps = m.installDeps && len(m.missing) > 0
	m.buildTasks()
	if len(m.tasks) == 0 {
		m.finished = true
		m.screen = screenDone
		return nil
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.engine = installer.New(m.info.PM, m.info.Distro)
	m.engine.DryRun = m.dryRun
	m.openLog()
	if m.engine.Sudo && !m.dryRun && !m.sudoValid() {
		m.pendingInstall = true
		return tea.ExecProcess(exec.Command("sudo", "-v"), func(err error) tea.Msg {
			return sudoMsg{err: err}
		})
	}
	return m.beginTasks()
}

func (m *Model) beginTasks() tea.Cmd {
	m.pendingInstall = false
	// One authentication lasts the whole run: the engine refreshes the sudo
	// timestamp in the background instead of prompting per command.
	if m.engine != nil && m.engine.Sudo && !m.dryRun && !detect.IsRoot() {
		m.engine.KeepAlive(m.ctx)
	}
	for i := range m.tasks {
		m.tasks[i].status = ui.TaskPending
	}
	m.tasks[0].status = ui.TaskRunning
	m.installing = true
	return m.runTask(0)
}

// retryTask re-queues every failed task and runs them again. Successful tasks
// are left alone, so a retry is cheap and idempotent.
func (m *Model) retryTask() tea.Cmd {
	retried := false
	for i := range m.tasks {
		if m.tasks[i].status == ui.TaskFailed {
			m.tasks[i].status = ui.TaskPending
			m.tasks[i].detail = ""
			retried = true
		}
	}
	if !retried {
		return nil
	}
	m.failed = false
	m.installError = ""
	m.installing = true
	m.finished = false
	if m.ctx == nil {
		m.ctx, m.cancel = context.WithCancel(context.Background())
	}
	m.screen = screenInstall
	return m.advance(-1)
}

// skipTask marks the failed task skipped and continues with the rest of the
// run instead of quitting or retrying.
func (m *Model) skipTask() tea.Cmd {
	for i := range m.tasks {
		if m.tasks[i].status != ui.TaskFailed {
			continue
		}
		m.tasks[i].status = ui.TaskSkipped
		m.tasks[i].detail = ""
		m.failed = false
		m.installError = ""
		if m.ctx == nil {
			m.ctx, m.cancel = context.WithCancel(context.Background())
		}
		return m.advance(i)
	}
	return nil
}

func (m *Model) sudoValid() bool {
	return exec.Command("sudo", "-n", "true").Run() == nil
}

func (m *Model) openLog() {
	path := m.cfg.LogFile
	if path == "" {
		path = config.RunLogPath(time.Now())
	}
	path = detect.ExpandPath(path)
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	m.log = f
	m.logPath = path
	m.engine.Out = io.Writer(f)
	config.PruneLogs(10)
}

// choiceLabels used by the review and footer.
func (m *Model) summary() string {
	native := len(m.selectedNative())
	third := len(m.selectedThird())
	out := fmt.Sprintf("%d native, %d third-party", native, third)
	if n := len(m.selectedShells()); n > 0 {
		out += fmt.Sprintf(", %d shell(s)", n)
	}
	return out
}
