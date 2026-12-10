package app

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	zone "github.com/lrstanley/bubblezone"

	"init/internal/detect"
	"init/internal/ui"
)

// actionButton is one footer button on the current screen.
type actionButton struct {
	key   string
	label string
	color string
	zone  string
}

func (m *Model) actions() []actionButton {
	switch m.screen {
	case screenPlatform:
		return []actionButton{{key: "c", label: "ontinue", color: m.pal.Primary, zone: "platform:continue"}}
	case screenShell:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "shell:back"},
			{key: "c", label: "ontinue", color: m.pal.Primary, zone: "shell:continue"},
		}
	case screenPreset:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "preset:back"},
			{key: "c", label: "ustom", color: m.pal.Primary, zone: "preset:custom"},
		}
	case screenSession:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "session:back"},
			{key: "c", label: "ontinue", color: m.pal.Primary, zone: "session:continue"},
		}
	case screenShellPrompt:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "shellprompt:back"},
			{key: "c", label: "ontinue", color: m.pal.Primary, zone: "shellprompt:continue"},
		}
	case screenShellTheme:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "shelltheme:back"},
			{key: "c", label: "ontinue", color: m.pal.Primary, zone: "shelltheme:continue"},
		}
	case screenNative:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "native:back"},
			{key: "c", label: "ontinue", color: m.pal.Primary, zone: "native:continue"},
		}
	case screenThird:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "third:back"},
			{key: "c", label: "ontinue", color: m.pal.Primary, zone: "third:continue"},
		}
	case screenReview:
		return []actionButton{
			{key: "b", label: "ack", color: m.pal.Secondary, zone: "review:back"},
			{key: "i", label: "nstall", color: m.pal.Primary, zone: "review:install"},
		}
	case screenInstall:
		if m.failed {
			return []actionButton{
				{key: "r", label: "etry", color: m.pal.Warning, zone: "install:retry"},
				{key: "s", label: "kip", color: m.pal.Info, zone: "install:skip"},
				{key: "q", label: "uit", color: m.pal.Secondary, zone: "install:quit"},
			}
		}
	case screenDone:
		return []actionButton{
			{key: "m", label: "ore software", color: m.pal.Primary, zone: "done:more"},
			{key: "q", label: "uit", color: m.pal.Secondary, zone: "done:quit"},
		}
	}
	return nil
}

func (m *Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		return m.wheel(msg), nil
	}

	// Action buttons first: they are on top of nothing else.
	for _, b := range m.actions() {
		if clicked(b.zone, msg) {
			return m.trigger(b.zone)
		}
	}
	if clicked("choice:yes", msg) {
		m.choice, m.active = 0, true
		return m, m.yesNo(0)
	}
	if clicked("choice:no", msg) {
		m.choice, m.active = 1, true
		return m, m.yesNo(1)
	}

	switch m.screen {
	case screenPreset:
		for i := 0; i < len(m.presets)+1; i++ {
			if clicked("preset:item:"+itoa(i), msg) {
				m.presetCursor = i
				return m, m.choosePreset(i)
			}
		}
	case screenSession:
		total := len(m.sessionRows)
		if i, ok := rowHit("session", m.sessionList, total, m.visible(total), msg); ok {
			ui.JumpSelectable(&m.sessionList, m.sessionRows, i, m.visible(total))
			return m, m.chooseSession()
		}
	case screenPlatform:
		for i := 0; i < 3; i++ {
			if clicked("platform:item:"+itoa(i), msg) {
				m.setPlatformCursor(i)
				return m, m.enterDetect()
			}
		}
	case screenDistro:
		total := len(detect.Options)
		if i, ok := rowHit("distro", m.distroState, total, m.visible(total), msg); ok {
			m.distroState.Jump(i, total, m.visible(total))
			return m.updateKeys(tea.KeyMsg{Type: tea.KeyEnter})
		}
	case screenPM:
		total := len(m.pmOptions)
		if i, ok := rowHit("pm", m.pmState, total, m.visible(total), msg); ok {
			m.pmState.Jump(i, total, m.visible(total))
			return m.updateKeys(tea.KeyMsg{Type: tea.KeyEnter})
		}
	case screenShell:
		total := len(m.shellRows)
		if i, ok := rowHit("shell", m.shellList, total, m.visible(total), msg); ok {
			if app := appAtRow(m.shellRows, i, len(m.shells)); app >= 0 {
				ui.JumpSelectable(&m.shellList, m.shellRows, i, m.visible(total))
				id := m.shells[app].ID
				m.shellSel[id] = !m.shellSel[id]
			}
		}
	case screenShellPrompt:
		for i := range m.promptOptions {
			if clicked("shellprompt:item:"+itoa(i), msg) {
				m.promptCursor = i
				return m, m.enterShellTheme()
			}
		}
	case screenShellTheme:
		total := len(m.themeOptions)
		if i, ok := rowHit("shelltheme", m.themeList, total, m.visible(total), msg); ok {
			m.themeList.Jump(i, total, m.visible(total))
			m.themeCursor = i
			return m, m.enterNative()
		}
	case screenNative:
		total := len(m.nativeRows)
		if i, ok := rowHit("native", m.nativeList, total, m.visible(total), msg); ok {
			if app := m.nativeAppAt(i); app >= 0 {
				ui.JumpSelectable(&m.nativeList, m.nativeRows, i, m.visible(total))
				id := m.native[app].ID
				m.nativeSel[id] = !m.nativeSel[id]
			}
		}
	case screenThird:
		total := len(m.thirdRows)
		if i, ok := rowHit("third", m.thirdList, total, m.visible(total), msg); ok {
			if app := m.thirdAppAt(i); app >= 0 {
				ui.JumpSelectable(&m.thirdList, m.thirdRows, i, m.visible(total))
				if m.appAvailable(m.third[app]) {
					id := m.third[app].ID
					m.thirdSel[id] = !m.thirdSel[id]
				}
			}
		}
	}
	return m, nil
}

func (m *Model) wheel(msg tea.MouseMsg) tea.Model {
	delta := 3
	if msg.Button == tea.MouseButtonWheelUp {
		delta = -3
	}
	switch m.screen {
	case screenPreset:
		m.presetCursor = clampInt(m.presetCursor+delta, 0, len(m.presets))
	case screenSession:
		total := len(m.sessionRows)
		ui.MoveSelectable(&m.sessionList, m.sessionRows, delta, m.visible(total))
	case screenDistro:
		total := len(detect.Options)
		m.distroState.Move(delta, total, m.visible(total))
	case screenPM:
		total := len(m.pmOptions)
		m.pmState.Move(delta, total, m.visible(total))
	case screenShell:
		total := len(m.shellRows)
		ui.MoveSelectable(&m.shellList, m.shellRows, delta, m.visible(total))
	case screenShellTheme:
		total := len(m.themeOptions)
		m.themeList.Move(delta, total, m.visible(total))
	case screenNative:
		total := len(m.nativeRows)
		ui.MoveSelectable(&m.nativeList, m.nativeRows, delta, m.visible(total))
	case screenThird:
		total := len(m.thirdRows)
		ui.MoveSelectable(&m.thirdList, m.thirdRows, delta, m.visible(total))
	}
	return m
}

func (m *Model) trigger(zoneID string) (tea.Model, tea.Cmd) {
	switch zoneID {
	case "platform:continue":
		return m, m.enterDetect()
	case "preset:back":
		m.choice, m.active = 0, false
		m.screen = screenConfirm
		m.focus = 0
		return m, nil
	case "preset:custom":
		return m, m.choosePreset(len(m.presets))
	case "session:back":
		return m, m.enterPreset()
	case "session:continue":
		return m, m.chooseSession()
	case "shell:back":
		return m, m.enterShellAsk()
	case "shell:continue":
		return m, m.enterShellPrompt()
	case "shellprompt:back":
		return m, m.enterShell()
	case "shellprompt:continue":
		if m.promptCursor < len(m.promptOptions) {
			m.promptID = m.promptOptions[m.promptCursor].ID
		}
		return m, m.enterShellTheme()
	case "shelltheme:back":
		return m, m.enterShellPrompt()
	case "shelltheme:continue":
		m.themeCursor = m.themeList.Cursor
		return m, m.enterNative()
	case "native:back":
		return m, m.enterShellAsk()
	case "native:continue":
		return m, m.enterThird()
	case "third:back":
		return m, m.enterNative()
	case "third:continue":
		return m, m.enterReview()
	case "review:back":
		return m, m.enterThird()
	case "review:install":
		return m, m.startInstall()
	case "install:retry":
		return m, m.retryTask()
	case "install:skip":
		return m, m.skipTask()
	case "install:quit", "done:quit":
		m.Close()
		return m, tea.Quit
	case "done:more":
		return m, m.enterNative()
	}
	return m, nil
}

func clicked(id string, msg tea.MouseMsg) bool {
	z := zone.Get(id)
	return z != nil && z.InBounds(msg)
}

type windower interface {
	Window(total, visible int) (int, int)
}

func rowHit(prefix string, state windower, total, visible int, msg tea.MouseMsg) (int, bool) {
	start, end := state.Window(total, visible)
	for i := start; i < end; i++ {
		if clicked(prefix+":row:"+itoa(i), msg) {
			return i, true
		}
	}
	return 0, false
}

func itoa(i int) string { return strconv.Itoa(i) }
