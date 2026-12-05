package app

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lrstanley/bubblezone"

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
			out = lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, out)
		}
	}
	return zone.Scan(out)
}

// layoutWidth is the width available to content inside the frame.
func (m *Model) layoutWidth() int {
	w := m.width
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
		parts = append(parts, "", row)
	}
	if row := m.hintRow(width); row != "" {
		parts = append(parts, row)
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
	case screenDistro:
		return m.bodyDistro(width)
	case screenPM:
		return m.bodyPM(width)
	case screenDeps:
		return m.bodyDeps(width)
	case screenDepsConfirm:
		return m.bodyDepsConfirm(width)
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

func (m *Model) note(text string) string {
	return m.pal.Style(m.pal.Muted).Render(text)
}

func (m *Model) bodyWelcome(width int) string {
	lines := []string{
		ui.MarkupText(m.pal, "Welcome {accent:"+m.username+"} to the {key:init} setup."),
		"",
		m.note("A few short steps: identify this machine, pick software, install."),
		"",
		ui.MarkupText(m.pal, "Press {key:Enter} to proceed."),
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
	return strings.Join([]string{
		m.heading("What kind of machine is this?"),
		"",
		picker,
		m.note(desc),
	}, "\n")
}

func (m *Model) bodyDetect(width int) string {
	return strings.Join([]string{
		m.heading("Checking your system"),
		"",
		ui.Render(spinnerRow(m.pal, m.frame, "Detecting distribution and package manager")),
	}, "\n")
}

func (m *Model) bodyConfirm(width int) string {
	distro := m.info.Distro.Pretty()
	pm := m.info.PM.Name
	if pm == "" {
		pm = "no package manager"
	}
	lines := []string{
		m.heading("Is this right?"),
		"",
		ui.MarkupText(m.pal, "{muted:Distribution}  "+distro),
		ui.MarkupText(m.pal, "{muted:Packages}      "+pm),
		"",
		"Use these? " + m.choiceRow(),
	}
	return strings.Join(lines, "\n")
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
		m.heading("Choose your distribution"),
		m.note("Detection did not match; pick the closest system."),
		"",
		list,
		"",
		m.note(ui.ListCount(m.distroState, len(detect.Options), visible)),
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
		m.heading("Choose your package manager"),
		"",
		list,
		"",
		m.note(ui.ListCount(m.pmState, len(m.pmOptions), visible)),
	}, "\n")
}

func (m *Model) bodyDeps(width int) string {
	return strings.Join([]string{
		m.heading("Checking dependencies"),
		"",
		ui.Render(spinnerRow(m.pal, m.frame, "Looking for curl, git, tar, unzip")),
	}, "\n")
}

func (m *Model) bodyDepsConfirm(width int) string {
	names := make([]string, 0, len(m.missing))
	for _, d := range m.missing {
		names = append(names, missingLabel(d))
	}
	lines := []string{
		m.heading("Missing tools"),
		"",
	}
	for _, name := range names {
		lines = append(lines, "  "+m.note("○")+" "+name)
	}
	lines = append(lines,
		"",
		ui.MarkupText(m.pal, "Install them with "+m.info.PM.Name+"? ")+m.choiceRow(),
	)
	return strings.Join(lines, "\n")
}

func (m *Model) bodyNative(width int) string {
	total := len(m.native)
	visible := m.visible(total)
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:   "native",
		Items:    m.nativeItems(),
		State:    m.nativeList,
		Selected: m.nativeSel,
		Visible:  visible,
		Width:    width,
		Fade:     m.cfg.List.Fade,
		Focused:  true,
		Zones:    true,
	})
	chosen := len(m.selectedNative())
	return strings.Join([]string{
		m.heading("First-party software"),
		m.note("From your distribution's own repositories."),
		"",
		list,
		"",
		m.note(fmt.Sprintf("%s   %d selected", ui.ListCount(m.nativeList, total, visible), chosen)),
	}, "\n")
}

func (m *Model) bodyThird(width int) string {
	total := len(m.third)
	visible := m.visible(total)
	list := ui.RenderList(m.pal, ui.ListOptions{
		Prefix:   "third",
		Items:    m.thirdItems(),
		State:    m.thirdList,
		Selected: m.thirdSel,
		Visible:  visible,
		Width:    width,
		Fade:     m.cfg.List.Fade,
		Focused:  true,
		ShowMeta: true,
		Zones:    true,
	})
	chosen := len(m.selectedThird())
	return strings.Join([]string{
		m.heading("Third-party software"),
		m.note("Upstream releases, installers and AUR packages."),
		"",
		list,
		"",
		m.note(fmt.Sprintf("%s   %d selected", ui.ListCount(m.thirdList, total, visible), chosen)),
	}, "\n")
}

func (m *Model) bodyReview(width int) string {
	lines := []string{
		m.heading("Ready to install"),
		"",
		ui.MarkupText(m.pal, "{muted:Machine}   "+m.platformName()+" / "+m.info.Distro.Pretty()),
		ui.MarkupText(m.pal, "{muted:Software}  "+m.summary()),
		"",
	}
	for _, task := range m.taskPreview() {
		lines = append(lines, "  "+m.pal.Style(m.pal.Selectable).Render("•")+" "+task)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) bodyInstall(width int) string {
	lines := []string{
		m.heading("Installing"),
		"",
		ui.RenderTasks(m.pal, m.taskViews(), m.frame, width),
		"",
		ui.ProgressBar(m.pal, width, m.progress()),
		m.note(fmt.Sprintf("%d of %d complete", m.progressCount(), len(m.tasks))),
	}
	if m.failed {
		lines = append(lines, "", ui.MarkupText(m.pal, "{err:"+firstLine(m.installError)+"}"))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) bodyDone(width int) string {
	lines := []string{
		m.heading("Setup complete"),
		"",
		ui.MarkupText(m.pal, fmt.Sprintf("{ok:%d task(s)} finished.", len(m.tasks))),
	}
	if m.logPath != "" {
		lines = append(lines, m.note("log: "+m.logPath))
	}
	lines = append(lines, "", m.note("Close this window or press q."))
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
		case screenNative, screenThird, screenReview:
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

func (m *Model) hints() []ui.Hint {
	switch m.screen {
	case screenWelcome:
		return []ui.Hint{{Key: "Enter", Label: "proceed"}}
	case screenPlatform:
		return []ui.Hint{{Key: "←→", Label: "choose"}, {Key: "Enter", Label: "continue"}}
	case screenConfirm, screenDepsConfirm:
		return []ui.Hint{{Key: "y", Label: "yes"}, {Key: "n", Label: "no"}, {Key: "←→", Label: "highlight"}}
	case screenDistro, screenPM:
		return []ui.Hint{{Key: "↑↓", Label: "move"}, {Key: "Enter", Label: "choose"}}
	case screenNative, screenThird:
		return []ui.Hint{
			{Key: "↑↓", Label: "move"},
			{Key: "space", Label: "select"},
			{Key: "Tab", Label: "focus"},
			{Key: "b", Label: "back"},
			{Key: "c", Label: "continue"},
		}
	case screenReview:
		return []ui.Hint{{Key: "Enter", Label: "install"}, {Key: "b", Label: "back"}}
	case screenInstall:
		if m.failed {
			return []ui.Hint{{Key: "r", Label: "retry"}, {Key: "q", Label: "quit"}}
		}
		return []ui.Hint{{Key: "q", Label: "quit"}}
	case screenDone:
		return []ui.Hint{{Key: "q", Label: "quit"}}
	}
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
