package app

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lrstanley/bubblezone"

	"init/internal/catalog"
	"init/internal/detect"
	"init/internal/theme"
	"init/internal/ui"
)

// View draws the current screen. The two presentations share every body; only
// the frame and the anchoring differ.
func (m *Model) View() string {
	width := m.layoutWidth()
	body := m.frameBody(width)
	var out string
	if m.minimal {
		out = m.anchorBottom(body)
	} else {
		out = ui.Box(m.pal, width+4, "init", body, ui.BorderRounded)
		if m.width > 0 && m.height > 0 {
			// Keep the last row and column of the terminal untouched. Drawing a
			// full-width line on the bottom row makes some terminals scroll on
			// auto-wrap, which turns every repaint into a frame drifting down
			// the screen.
			pw, ph := m.width-1, m.height-1
			if pw < 1 {
				pw = 1
			}
			if ph < 1 {
				ph = 1
			}
			if lines := strings.Split(out, "\n"); len(lines) > ph {
				out = strings.Join(lines[:ph], "\n")
			}
			out = lipgloss.Place(pw, ph, lipgloss.Center, lipgloss.Center, out)
		}
	}
	return zone.Scan(out)
}

// layoutWidth is the width available to content inside the frame.
func (m *Model) layoutWidth() int {
	w := m.width
	if w > 0 {
		// Leave the rightmost column clear so no rendered line reaches the
		// terminal's auto-wrap edge.
		w--
	}
	if w <= 0 {
		w = 80
	}
	if w > 92 {
		w = 92
	}
	if w < 36 {
		w = 36
	}
	if m.minimal {
		return w - 1
	}
	return w - 4
}

// anchorBottom keeps minimal output flush with the cursor: the program is drawn
// inline, so the terminal's own cursor is already the bottom-left anchor. Adding
// terminal-height padding here would make every repaint scroll.
func (m *Model) anchorBottom(body string) string {
	width := m.layoutWidth()
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = ui.Truncate(line, width)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) frameBody(width int) string {
	parts := []string{m.screenBody(width)}
	if row := m.actionRow(); row != "" {
		parts = append(parts, "", ui.Center(row, width))
	}
	if row := m.hintRow(width); row != "" {
		parts = append(parts, ui.Center(row, width))
	}
	return strings.Join(parts, "\n")
}

func (m *Model) screenBody(width int) string {
	switch m.screen {
	case screenWelcome:
		return m.bodyWelcome(width)
	case screenPlatform:
		return m.bodyPlatform(width)
	case screenDetect:
		return m.bodyDetect(width)
	case screenConfirm:
		return m.bodyConfirm(width)
	case screenPreset:
		return m.bodyPreset(width)
	case screenSession:
		return m.bodySession(width)
	case screenDistro:
		return m.bodyDistro(width)
	case screenPM:
		return m.bodyPM(width)
	case screenDeps:
		return m.bodyDeps(width)
	case screenDepsConfirm:
		return m.bodyDepsConfirm(width)
	case screenShellAsk:
		return m.bodyShellAsk(width)
	case screenShell:
		return m.bodyShell(width)
	case screenShellPrompt:
		return m.bodyShellPrompt(width)
	case screenShellTheme:
		return m.bodyShellTheme(width)
	case screenNative:
		return m.bodyNative(width)
	case screenThird:
		return m.bodyThird(width)
	case screenReview:
		return m.bodyReview(width)
	case screenInstall:
		return m.bodyInstall(width)
	case screenDone:
		return m.bodyDone(width)
	}
	return ""
}

func (m *Model) heading(text string) string {
	return m.pal.Style(m.pal.Text).Bold(true).Render(text)
}

// title is the centred screen heading used by every screen.
func (m *Model) title(width int, text string) string {
	return ui.Center(m.heading(text), width)
}

func (m *Model) note(text string) string {
	return m.pal.Style(m.pal.Muted).Render(text)
}

// centeredNote is a muted subtitle centred under a title.
func (m *Model) centeredNote(width int, text string) string {
	return ui.Center(m.note(text), width)
}

// panel lays out a centred title above a block of lines that is itself centred
// as a unit, so rows keep their relative alignment.
func (m *Model) panel(width int, title string, lines ...string) string {
	out := []string{m.title(width, title)}
	if block := strings.Join(lines, "\n"); block != "" {
		out = append(out, "", centerBlock(block, width))
	}
	return strings.Join(out, "\n")
}

// centerBlock shifts each non-empty line of a block by the same amount so the
// block sits in the middle of width without losing its internal alignment.
func centerBlock(block string, width int) string {
	lines := strings.Split(block, "\n")
	widest := 0
	for _, line := range lines {
		if w := ui.Width(line); w > widest {
			widest = w
		}
	}
	pad := (width - widest) / 2
	if pad <= 0 {
		return block
	}
	prefix := strings.Repeat(" ", pad)
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) bodyWelcome(width int) string {
	banner := m.pal.BoldStyle(m.pal.Info).Render("init")
	rule := m.pal.Style(m.pal.Border).Render(strings.Repeat("─", 7))
	lines := []string{
		"",
		ui.Center(banner, width),
		ui.Center(rule, width),
		ui.Center(m.note("set up a fresh Linux machine"), width),
		"",
		ui.Center(ui.MarkupText(m.pal, "Welcome {accent:"+m.username+"}"), width),
		"",
		ui.Center(ui.MarkupText(m.pal, "Press {key:Enter} to begin."), width),
		"",
	}
	return strings.Join(lines, "\n")
}

func (m *Model) bodyPlatform(width int) string {
	desc := []string{
		"headless machine, minimal packages",
		"workstation with a graphical session",
		"portable machine, power aware",
	}[clampInt(m.platform, 0, 2)]
	open, close := m.cfg.Picker.Open, m.cfg.Picker.Close
	if !m.cfg.Picker.UseBrackets() {
		open, close = "", ""
	}
	picker := ui.RenderPicker(m.pal, ui.PickerOptions{
		Prefix:    "platform",
		Items:     []string{"server", "desktop", "laptop"},
		Cursor:    m.platform,
		Open:      open,
		Close:     close,
		Separator: m.cfg.Picker.Separator,
		Width:     width,
		Focused:   true,
		Zones:     true,
	})
	return m.panel(width, "What kind of machine is this?",
		picker,
		m.note(desc),
	)
}

func (m *Model) bodyDetect(width int) string {
	return m.panel(width, "Checking your system",
		ui.Render(spinnerRow(m.pal, m.frame, "Detecting distribution and package manager")),
	)
}

func (m *Model) bodyConfirm(width int) string {
	distro := m.info.Distro.Pretty()
	pm := m.info.PM.Name
	if pm == "" {
		pm = "no package manager"
	}
	return m.panel(width, "Is this right?",
		ui.MarkupText(m.pal, "{muted:Distribution}  "+distro),
		ui.MarkupText(m.pal, "{muted:Packages}      "+pm),
		"",
		"Use these? "+m.choiceRow(),
	)
}

// bodyPreset draws the machine presets as a grid. A preset that does not fit
// this machine is still visible, dimmed, with the reason beside it: hiding it
// would leave the user wondering where a preset went.
func (m *Model) bodyPreset(width int) string {
	lines := []string{
		m.centeredNote(width, "A preset fills every selection below; each screen still lets you change it."),
	}
	if m.bankRef != "" {
		lines = append(lines, m.centeredNote(width, "content "+m.bankRef))
	}
	lines = append(lines, "")

	cols := m.presetColumns()
	if cols > 1 && width < 60 {
		cols = 1
	}
	cell := (width - 2) / cols
	total := len(m.presets) + 1 // the Custom row comes last
	for start := 0; start < total; start += cols {
		row := ""
		for j := 0; j < cols; j++ {
			index := start + j
			if index >= total {
				break
			}
			row += ui.Pad(m.presetCell(index, cell), cell)
		}
		lines = append(lines, row)
	}

	if len(m.bankWarnings) > 0 {
		lines = append(lines, "", m.note(m.bankWarnings[0]))
	}
	lines = append(lines, "", ui.Center(m.note("Custom keeps the current selection and skips the grid."), width))
	return strings.Join(lines, "\n")
}

// presetCell renders one grid cell: the cursor, the label and a reason or a
// one-line description.
func (m *Model) presetCell(index, width int) string {
	cursor := index == m.presetCursor
	marker := "  "
	if cursor {
		marker = "▸ "
	}
	name, desc, color := "Custom", "keep what is selected", m.pal.Color("muted")
	if index < len(m.presets) {
		p := m.presets[index]
		name, desc, color = p.Name, firstLine(p.Desc), m.pal.Color("lightblue")
		if !m.presetMatched[index] {
			desc = m.presetReasons[index]
			color = m.pal.Color("muted")
		}
	}
	style := m.pal.Style(color)
	if cursor {
		style = style.Bold(true)
	}
	text := marker + style.Render(name)
	if desc != "" {
		text += "  " + m.pal.Style(m.pal.Muted).Render(desc)
	}
	return zone.Mark("preset:item:"+itoa(index), ui.Truncate(text, width-1))
}

// bodySession draws the desktop session list and the display manager wheel.
func (m *Model) bodySession(width int) string {
	visible := m.visible(len(m.sessionRows))
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:    "session",
		Items:     m.sessionRows,
		State:     m.sessionList,
		Visible:   visible,
		Width:     width,
		NameWidth: ui.AppNameWidth,
		Fade:      m.cfg.List.Fade,
		Focused:   true,
		Zones:     true,
	})

	dm := "not needed"
	if m.sessionID != "" {
		if mgr, ok := m.selectedManager(); ok {
			dm = mgr.Label
		} else {
			dm = "auto"
		}
	}
	lines := []string{
		m.title(width, "Desktop session"),
		m.centeredNote(width, "Opt-in and only offered on desktop and laptop machines."),
		"",
		list,
		"",
		ui.Center(m.note("Display manager  "+dm+"   (← →)"), width),
	}
	if id := m.highlightedSessionID(); id != "" {
		if s, ok := m.sessions.Session(id); ok && s.Note != "" {
			lines = append(lines, ui.Center(m.note(s.Note), width))
		}
	}
	return strings.Join(lines, "\n")
}

// highlightedSessionID is the session row under the cursor.
func (m *Model) highlightedSessionID() string {
	row := m.sessionList.Cursor
	if row < 0 || row >= len(m.sessionIDs) {
		return ""
	}
	return m.sessionIDs[row]
}

func (m *Model) bodyDistro(width int) string {
	visible := m.visible(len(detect.Options))
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:  "distro",
		Items:   m.distroItems(),
		State:   m.distroState,
		Visible: visible,
		Width:   width,
		Fade:    m.cfg.List.Fade,
		Focused: true,
		Single:  true,
		Zones:   true,
	})
	return strings.Join([]string{
		m.title(width, "Choose your distribution"),
		m.centeredNote(width, "Detection did not match; pick the closest system."),
		"",
		list,
		"",
		ui.Center(m.note(ui.ListCount(m.distroState, len(detect.Options), visible)), width),
	}, "\n")
}

func (m *Model) bodyPM(width int) string {
	visible := m.visible(len(m.pmOptions))
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:  "pm",
		Items:   m.pmItems(),
		State:   m.pmState,
		Visible: visible,
		Width:   width,
		Fade:    m.cfg.List.Fade,
		Focused: true,
		Single:  true,
		Zones:   true,
	})
	return strings.Join([]string{
		m.title(width, "Choose your package manager"),
		"",
		list,
		"",
		ui.Center(m.note(ui.ListCount(m.pmState, len(m.pmOptions), visible)), width),
	}, "\n")
}

func (m *Model) bodyDeps(width int) string {
	return m.panel(width, "Checking dependencies",
		ui.Render(spinnerRow(m.pal, m.frame, "Looking for curl, git, tar, unzip")),
	)
}

func (m *Model) bodyDepsConfirm(width int) string {
	lines := make([]string, 0, len(m.missing)+3)
	for _, d := range m.missing {
		lines = append(lines, "  "+m.note("○")+" "+missingLabel(d))
	}
	lines = append(lines,
		"",
		ui.MarkupText(m.pal, "Install them with "+m.info.PM.Name+"? ")+m.choiceRow(),
	)
	return m.panel(width, "Missing tools", lines...)
}

func (m *Model) bodyShellAsk(width int) string {
	return m.panel(width, "Customize your shell?",
		m.note("Install a shell, add a prompt theme, and make it the default."),
		"",
		m.choiceRow(),
	)
}

func (m *Model) bodyShell(width int) string {
	visible := m.visible(len(m.shellRows))
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:    "shell",
		Items:     m.shellRows,
		State:     m.shellList,
		Selected:  m.shellSel,
		Visible:   visible,
		Width:     width,
		NameWidth: ui.AppNameWidth,
		Frame:     m.frame,
		Fade:      m.cfg.List.Fade,
		Focused:   true,
		Zones:     true,
	})
	chosen := len(m.selectedShells())
	note := "Pick one or more shells; one becomes the default."
	if chosen > 0 {
		if def, ok := m.defaultShell(); ok {
			note = fmt.Sprintf("%d selected; %s becomes the default.", chosen, def.Name)
		}
	}
	return strings.Join([]string{
		m.title(width, "Terminal shell"),
		m.centeredNote(width, note),
		"",
		list,
		"",
		ui.Center(m.note(fmt.Sprintf("%s   %d selected", ui.SelectableCount(m.shellList, m.shellRows, visible), chosen)), width),
	}, "\n")
}

func (m *Model) bodyShellPrompt(width int) string {
	items := make([]string, len(m.promptOptions))
	for i, p := range m.promptOptions {
		items[i] = p.Name
	}
	open, close := m.cfg.Picker.Open, m.cfg.Picker.Close
	if !m.cfg.Picker.UseBrackets() {
		open, close = "", ""
	}
	picker := ui.RenderPicker(m.pal, ui.PickerOptions{
		Prefix:    "shellprompt",
		Items:     items,
		Cursor:    m.promptCursor,
		Open:      open,
		Close:     close,
		Separator: m.cfg.Picker.Separator,
		Width:     width,
		Focused:   true,
		Zones:     true,
	})
	desc := ""
	if m.promptCursor < len(m.promptOptions) {
		desc = m.promptOptions[m.promptCursor].Desc
	}
	return m.panel(width, "Prompt framework",
		picker,
		m.note(desc),
		"",
		m.note("The framework is installed on top of your first shell."),
	)
}

func (m *Model) bodyShellTheme(width int) string {
	visible := m.visible(len(m.themeOptions))
	items := make([]ui.ListItem, len(m.themeOptions))
	for i, name := range m.themeOptions {
		items[i] = ui.ListItem{ID: name, Name: name, NameColor: m.pal.Color("purple")}
	}
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:  "shelltheme",
		Items:   items,
		State:   m.themeList,
		Visible: visible,
		Width:   width,
		Fade:    m.cfg.List.Fade,
		Focused: true,
		Single:  true,
		Zones:   true,
	})
	return strings.Join([]string{
		m.title(width, "Prompt theme"),
		m.centeredNote(width, "Pick a preset; it is written to your shell configuration."),
		"",
		list,
	}, "\n")
}

func (m *Model) bodyNative(width int) string {
	if m.showLegend {
		return m.bodyLegend(width, "First-party software")
	}
	visible := m.visible(len(m.nativeRows))
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:    "native",
		Items:     m.nativeRows,
		State:     m.nativeList,
		Selected:  m.nativeSel,
		Visible:   visible,
		Width:     width,
		NameWidth: ui.AppNameWidth,
		Frame:     m.frame,
		Fade:      m.cfg.List.Fade,
		Focused:   true,
		Zones:     true,
	})
	chosen := len(m.selectedNative())
	return strings.Join([]string{
		m.title(width, "First-party software"),
		m.centeredNote(width, "From your distribution's own repositories."),
		"",
		list,
		"",
		ui.Center(m.note(fmt.Sprintf("%s   %d selected", ui.SelectableCount(m.nativeList, m.nativeRows, visible), chosen)), width),
	}, "\n")
}

func (m *Model) bodyThird(width int) string {
	if m.showLegend {
		return m.bodyLegend(width, "Third-party software")
	}
	visible := m.visible(len(m.thirdRows))
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:    "third",
		Items:     m.thirdRows,
		State:     m.thirdList,
		Selected:  m.thirdSel,
		Visible:   visible,
		Width:     width,
		NameWidth: ui.AppNameWidth,
		Frame:     m.frame,
		Fade:      m.cfg.List.Fade,
		Focused:   true,
		ShowMeta:  true,
		Zones:     true,
	})
	chosen := len(m.selectedThird())
	lines := []string{
		m.title(width, "Third-party software"),
		m.centeredNote(width, "Upstream releases, installers and AUR packages."),
	}
	if notice := m.extraNotice(); notice != "" {
		lines = append(lines, ui.Center(m.pal.Style(m.pal.Warning).Render(notice), width))
	}
	lines = append(lines, "", list, "",
		ui.Center(m.note(fmt.Sprintf("%s   %d selected", ui.SelectableCount(m.thirdList, m.thirdRows, visible), chosen)), width),
	)
	return strings.Join(lines, "\n")
}

// extraNotice explains the Arch-only packages a non-Arch machine cannot use.
// They stay out of the list, so the count is the only trace of them.
func (m *Model) extraNotice() string {
	n := m.cat.ExtraCount()
	if n == 0 || m.info.Distro.Family == "arch" {
		return ""
	}
	return fmt.Sprintf("%d extra packages only available on Arch-based distros", n)
}

// bodyLegend explains the category colours. It replaces the list so the user
// can open it with ? and close it again without losing their selection.
func (m *Model) bodyLegend(width int, heading string) string {
	lines := []string{m.note("Every app name is coloured by its category."), ""}
	for _, c := range catalog.Categories() {
		color := m.pal.Color(c.Color)
		swatch := m.pal.Style(color).Bold(true).Render("●")
		lines = append(lines, "  "+swatch+"  "+m.pal.Style(color).Bold(true).Render(c.Label))
	}
	lines = append(lines, "", m.note("Press ? or Esc to return to the list."))
	return m.panel(width, heading, lines...)
}

func (m *Model) bodyReview(width int) string {
	lines := []string{
		ui.MarkupText(m.pal, "{muted:Machine}   "+m.platformName()+" / "+m.info.Distro.Pretty()),
		ui.MarkupText(m.pal, "{muted:Software}  "+m.summary()),
		"",
	}
	for _, task := range m.taskPreview() {
		lines = append(lines, "  "+m.pal.Style(m.pal.Selectable).Render("•")+" "+task)
	}
	return m.panel(width, "Ready to install", lines...)
}

func (m *Model) bodyInstall(width int) string {
	views := m.taskViews()
	focus := 0
	found := false
	for i, t := range views {
		if t.Status == ui.TaskRunning {
			focus, found = i, true
			break
		}
	}
	if !found {
		for i := len(views) - 1; i >= 0; i-- {
			if views[i].Status == ui.TaskFailed {
				focus = i
				break
			}
		}
	}
	shown, above, below := taskWindow(views, focus, m.installTaskBudget())
	taskLines := []string{}
	if above > 0 {
		taskLines = append(taskLines, m.note(fmt.Sprintf("  ↑ %d more", above)))
	}
	taskLines = append(taskLines, ui.RenderTasks(m.pal, shown, m.frame, width))
	if below > 0 {
		taskLines = append(taskLines, m.note(fmt.Sprintf("  ↓ %d more", below)))
	}
	lines := []string{
		strings.Join(taskLines, "\n"),
		"",
		ui.ProgressBar(m.pal, width, m.progress()),
		m.note(fmt.Sprintf("%d of %d complete", m.progressCount(), len(m.tasks))),
	}
	if m.failed {
		lines = append(lines, "", ui.MarkupText(m.pal, "{err:"+firstLine(m.installError)+"}"))
	}
	return m.panel(width, "Installing", lines...)
}

// installTaskBudget is the number of task rows that fit on the install screen
// without pushing the frame past the terminal height. The frame adds borders,
// title, progress, count, hints and on failure the error and action row.
func (m *Model) installTaskBudget() int {
	if m.height <= 0 {
		return -1
	}
	overhead := 9
	if m.failed {
		overhead = 12
	}
	rows := m.height - overhead
	if rows < 3 {
		rows = 3
	}
	return rows
}

// taskWindow centres a slice of at most max tasks around focus, returning the
// rows to show and how many were hidden above and below.
func taskWindow(tasks []ui.Task, focus, max int) ([]ui.Task, int, int) {
	if max <= 0 || len(tasks) <= max {
		return tasks, 0, 0
	}
	body := max - 2
	if body < 1 {
		body = 1
	}
	if focus < 0 {
		focus = 0
	}
	if focus >= len(tasks) {
		focus = len(tasks) - 1
	}
	start := focus - body/2
	if start < 0 {
		start = 0
	}
	if start+body > len(tasks) {
		start = len(tasks) - body
	}
	end := start + body
	return tasks[start:end], start, len(tasks) - end
}

func (m *Model) bodyDone(width int) string {
	installed := m.installedApps()
	summary := "No apps installed"
	switch {
	case installed == 1:
		summary = "1 app installed"
	case installed > 1:
		summary = fmt.Sprintf("%d apps installed", installed)
	}
	check := m.pal.Style(m.pal.Success).Bold(true).Render("✔")
	lines := []string{
		ui.Center(check+" "+m.heading("Setup complete"), width),
		ui.Center(m.pal.Style(m.pal.Border).Render(strings.Repeat("─", min(width, 24))), width),
		"",
		ui.Center(m.pal.Style(m.pal.Success).Bold(true).Render(summary), width),
	}
	if n := m.skippedCount(); n > 0 {
		lines = append(lines, ui.Center(m.pal.Style(m.pal.Warning).Render(fmt.Sprintf("%d task(s) skipped", n)), width))
	}
	if m.exitCode != 0 {
		lines = append(lines, "", ui.Center(m.pal.Style(m.pal.Error).Bold(true).Render("Some tasks failed"), width))
		for _, group := range m.failureGroups() {
			lines = append(lines, ui.Center(m.pal.Style(m.pal.Warning).Render(group), width))
		}
		lines = append(lines, ui.Center(m.note("Press r to retry the failed tasks."), width))
	}
	if m.logPath != "" {
		lines = append(lines, "", ui.Center(m.note("log: "+m.logPath), width))
	}
	lines = append(lines, "", ui.Center(m.note("Add more software below, or quit when you are done."), width))
	return strings.Join(lines, "\n")
}

func (m *Model) choiceRow() string {
	yes := zone.Mark("choice:yes", ui.RenderChoiceOption(m.pal, "y", "es", m.pal.Yes, m.choice == 0, m.active))
	no := zone.Mark("choice:no", ui.RenderChoiceOption(m.pal, "n", "o", m.pal.No, m.choice == 1, m.active))
	return yes + m.pal.Style(m.pal.Border).Render(" / ") + no
}

func (m *Model) actionRow() string {
	buttons := m.actions()
	if len(buttons) == 0 {
		return ""
	}
	parts := make([]string, 0, len(buttons))
	for i, b := range buttons {
		focused := false
		switch m.screen {
		case screenShell, screenShellPrompt, screenShellTheme, screenNative, screenThird, screenReview, screenPreset, screenSession:
			focused = m.focus == i+1
		}
		parts = append(parts, ui.RenderButton(m.pal, ui.Button{
			Key:     b.key,
			Label:   b.label,
			Color:   b.color,
			Focused: focused,
			Zone:    true,
			ZoneID:  b.zone,
		}))
	}
	return strings.Join(parts, "   ")
}

func (m *Model) hintRow(width int) string {
	hints := m.hints()
	if len(hints) == 0 {
		return ""
	}
	return ui.RenderHints(m.pal, hints, "  ", width)
}

// hints lists the keys that are not already spelled out by an action button or
// a rendered choice, so the footer never repeats the body.
func (m *Model) hints() []ui.Hint {
	switch m.screen {
	case screenPlatform:
		return []ui.Hint{{Key: "←→", Label: "choose"}}
	case screenConfirm, screenDepsConfirm, screenShellAsk:
		// The yes/no choices are drawn in the body; only the arrow hint is new.
		return []ui.Hint{{Key: "←→", Label: "highlight"}}
	case screenPreset:
		return []ui.Hint{
			{Key: "↑↓←→", Label: "move"},
			{Key: "Enter", Label: "use"},
			{Key: "c", Label: "custom"},
		}
	case screenSession:
		return []ui.Hint{
			{Key: "↑↓", Label: "move"},
			{Key: "←→", Label: "display manager"},
			{Key: "Enter", Label: "choose"},
		}
	case screenDistro, screenPM, screenShellTheme:
		return []ui.Hint{{Key: "↑↓", Label: "move"}, {Key: "Enter", Label: "choose"}}
	case screenShell:
		return []ui.Hint{
			{Key: "↑↓", Label: "move"},
			{Key: "space", Label: "select"},
			{Key: "Tab", Label: "focus"},
		}
	case screenShellPrompt:
		return []ui.Hint{{Key: "←→", Label: "choose"}, {Key: "Enter", Label: "continue"}}
	case screenNative, screenThird:
		if m.showLegend {
			return []ui.Hint{{Key: "?", Label: "close legend"}}
		}
		return []ui.Hint{
			{Key: "↑↓", Label: "move"},
			{Key: "space", Label: "select"},
			{Key: "Tab", Label: "focus"},
			{Key: "?", Label: "legend"},
		}
	case screenInstall:
		if m.failed {
			// Retry, skip and quit are action buttons.
			return nil
		}
		return []ui.Hint{{Key: "q", Label: "quit"}}
	}
	// Welcome, review and done show their primary action as a button or a
	// sentence in the body.
	return nil
}

func (m *Model) progressCount() int {
	done := 0
	for _, t := range m.tasks {
		if t.status == ui.TaskDone || t.status == ui.TaskSkipped {
			done++
		}
	}
	return done
}

func spinnerRow(p theme.Palette, frame int, label string) []ui.Span {
	return []ui.Span{
		{Text: ui.Spinner(frame), Color: p.Selectable, Bold: true},
		{Text: " " + label, Color: p.Muted},
	}
}

func missingLabel(d detect.MissingDep) string {
	if len(d.Alternatives) > 0 {
		return strings.Join(d.Alternatives, " or ")
	}
	return d.Dep.Command
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
