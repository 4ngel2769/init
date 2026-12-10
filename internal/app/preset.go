package app

import (
	tea "github.com/charmbracelet/bubbletea"

	"init/internal/preset"
	"init/internal/session"
	"init/internal/ui"
)

// enterPreset shows the machine presets. A preset is a starting point: it
// fills the selection maps, and every later screen still lets the user change
// the result. "Custom" is always one key away.
func (m *Model) enterPreset() tea.Cmd {
	m.screen = screenPreset
	m.focus = 0

	if len(m.presets) == 0 {
		// No bank and no embedded presets: nothing to choose.
		return m.enterSession()
	}

	m.presetMatched = make([]bool, len(m.presets))
	m.presetReasons = make([]string, len(m.presets))
	first := -1
	for i, p := range m.presets {
		ok, reason := preset.Match(p, m.platformName(), m.info.Distro.Family)
		m.presetMatched[i] = ok
		m.presetReasons[i] = reason
		if ok && first < 0 {
			first = i
		}
	}
	m.presetCursor = 0
	if first > 0 {
		m.presetCursor = first
	}

	// A preset named on the command line skips the picker when it applies here.
	if m.presetID != "" {
		for i, p := range m.presets {
			if p.ID != m.presetID {
				continue
			}
			if m.presetMatched[i] {
				m.presetCursor = i
				m.applyPreset(p)
				return m.enterSession()
			}
			// The named preset does not fit this machine. Say so by leaving the
			// picker open with the preset highlighted and dimmed.
			m.presetCursor = i
			break
		}
	}
	return nil
}

func (m *Model) keysPreset(key string) (tea.Model, tea.Cmd) {
	total := len(m.presets) + 1 // the last row is Custom
	columns := m.presetColumns()
	switch key {
	case "up", "k":
		m.presetCursor = clampInt(m.presetCursor-columns, 0, total-1)
	case "down", "j":
		m.presetCursor = clampInt(m.presetCursor+columns, 0, total-1)
	case "left", "h":
		m.presetCursor = clampInt(m.presetCursor-1, 0, total-1)
	case "right", "l":
		m.presetCursor = clampInt(m.presetCursor+1, 0, total-1)
	case "home", "g":
		m.presetCursor = 0
	case "end", "G":
		m.presetCursor = total - 1
	case "b", "esc":
		m.screen = screenConfirm
		m.focus, m.active = 0, false
		m.choice = 0
	case "c":
		return m, m.choosePreset(len(m.presets))
	case "enter", " ":
		return m, m.choosePreset(m.presetCursor)
	}
	return m, nil
}

func (m *Model) presetColumns() int {
	if m.minimal {
		return 1
	}
	return 2
}

// choosePreset applies the highlighted preset, or continues with the current
// selection for the Custom row.
func (m *Model) choosePreset(index int) tea.Cmd {
	if index < 0 || index >= len(m.presets) {
		// Custom: keep whatever the user already selected.
		m.presetID = ""
		return m.enterSession()
	}
	if !m.presetMatched[index] {
		return nil
	}
	m.applyPreset(m.presets[index])
	return m.enterSession()
}

// applyPreset turns a preset into selections. Ids that the catalog cannot
// resolve on this machine, or that the platform gate refuses, are skipped:
// a preset is a wish list, not a promise.
func (m *Model) applyPreset(p preset.Preset) {
	m.presetID = p.ID
	m.nativeSel = map[string]bool{}
	m.thirdSel = map[string]bool{}
	m.shellSel = map[string]bool{}
	m.shellOn = false
	m.promptID = ""
	m.promptOptions = nil
	m.themeOptions = nil
	m.themeCursor = 0
	m.sessionID = ""
	m.dmID = ""
	m.dotfileExtra = append([]string(nil), p.Dotfiles...)

	nativeWant := toSet(p.Native)
	for _, a := range m.cat.NativeFor(m.info.PM.ID) {
		if nativeWant[a.ID] {
			m.nativeSel[a.ID] = true
		}
	}

	thirdWant := toSet(p.ThirdParty)
	for _, a := range m.cat.ThirdPartyFor(m.target()) {
		if thirdWant[a.ID] && m.appAvailable(a) {
			m.thirdSel[a.ID] = true
		}
	}

	if p.Shell != "" {
		for _, s := range m.cat.Shells {
			if s.ID == p.Shell {
				m.shellOn = true
				m.shellSel[s.ID] = true
				break
			}
		}
	}
	if m.shellOn {
		m.promptOptions = m.promptsForSelection()
		if p.Prompt != "" {
			for _, pr := range m.promptOptions {
				if pr.ID == p.Prompt {
					m.promptID = pr.ID
					break
				}
			}
		}
		if prompt, ok := m.chosenPrompt(); ok && p.Theme != "" {
			for i, theme := range prompt.Themes {
				if theme == p.Theme {
					m.themeOptions = prompt.Themes
					m.themeCursor = i
					break
				}
			}
		}
	}

	if p.Session != "" {
		if s, ok := m.sessions.Session(p.Session); ok && m.sessionAvailable(s) {
			m.sessionID = s.ID
			m.dmID = s.DefaultDM
		}
	}
}

// enterSession offers the desktop session. Servers skip it entirely.
func (m *Model) enterSession() tea.Cmd {
	if m.platform == platformServer {
		return m.enterDeps()
	}
	m.screen = screenSession
	m.focus = 0
	m.sessionRows = nil
	m.sessionIDs = nil
	m.sessionRows = append(m.sessionRows, ui.ListItem{
		ID:        "",
		Name:      "No desktop",
		Desc:      "keep the current session, or stay on the command line",
		NameColor: m.pal.Color("muted"),
	})
	m.sessionIDs = append(m.sessionIDs, "")
	for _, s := range m.sessions.Sessions {
		item := ui.ListItem{
			ID:        s.ID,
			Name:      s.Label,
			Desc:      s.Note,
			NameColor: m.pal.Color("lightblue"),
		}
		if !m.sessionAvailable(s) {
			item.Disabled = true
			item.Suffix = "not packaged for " + m.info.Distro.Family
		}
		m.sessionRows = append(m.sessionRows, item)
		m.sessionIDs = append(m.sessionIDs, s.ID)
	}

	m.dmOptions = nil
	for _, mgr := range m.sessions.Managers {
		if session.PackageFor(mgr.Packages, m.info.Distro.ID, m.info.Distro.Family, m.info.PM.ID) != "" {
			m.dmOptions = append(m.dmOptions, mgr)
		}
	}
	if m.sessionID != "" {
		if s, ok := m.sessions.Session(m.sessionID); ok && m.dmID == "" {
			m.dmID = s.DefaultDM
		}
	}
	if m.dmID == "" && len(m.dmOptions) > 0 {
		m.dmID = m.dmOptions[0].ID
	}

	m.sessionList = ui.ListState{}
	for i, id := range m.sessionIDs {
		if id == m.sessionID {
			m.sessionList.Cursor = i
			break
		}
	}
	m.sessionList.Clamp(len(m.sessionRows), m.visible(len(m.sessionRows)))
	return nil
}

// sessionAvailable reports whether a session can be installed here.
func (m *Model) sessionAvailable(s session.Session) bool {
	return s.PackageFor(m.info.Distro.ID, m.info.Distro.Family, m.info.PM.ID) != ""
}

func (m *Model) keysSession(key string) (tea.Model, tea.Cmd) {
	total := len(m.sessionRows)
	visible := m.visible(total)
	switch key {
	case "up", "k":
		ui.MoveSelectable(&m.sessionList, m.sessionRows, -1, visible)
	case "down", "j":
		ui.MoveSelectable(&m.sessionList, m.sessionRows, 1, visible)
	case "pgup":
		ui.MoveSelectable(&m.sessionList, m.sessionRows, -visible, visible)
	case "pgdown":
		ui.MoveSelectable(&m.sessionList, m.sessionRows, visible, visible)
	case "home", "g":
		ui.JumpSelectable(&m.sessionList, m.sessionRows, ui.FirstSelectable(m.sessionRows), visible)
	case "end", "G":
		ui.JumpSelectable(&m.sessionList, m.sessionRows, ui.LastSelectable(m.sessionRows), visible)
	case "left", "h":
		m.cycleDM(-1)
	case "right", "l":
		m.cycleDM(1)
	case "b", "esc":
		return m, m.enterPreset()
	case "enter", " ", "c":
		return m, m.chooseSession()
	}
	return m, nil
}

// chooseSession stores the highlighted session and continues.
func (m *Model) chooseSession() tea.Cmd {
	row := m.sessionList.Cursor
	if row < 0 || row >= len(m.sessionRows) || m.sessionRows[row].Header {
		return nil
	}
	id := m.sessionIDs[row]
	if id != "" {
		// A disabled row still tells the user why it cannot be picked.
		s, ok := m.sessions.Session(id)
		if !ok || !m.sessionAvailable(s) {
			return nil
		}
		m.sessionID = id
		if m.dmID == "" {
			m.dmID = s.DefaultDM
		}
	} else {
		m.sessionID = ""
		m.dmID = ""
	}
	return m.enterDeps()
}

func (m *Model) cycleDM(delta int) {
	id := m.sessionID
	if id == "" {
		// No session confirmed yet: preview the row under the cursor.
		id = m.highlightedSessionID()
	}
	if id == "" || len(m.dmOptions) == 0 {
		return
	}
	index := 0
	for i, mgr := range m.dmOptions {
		if mgr.ID == m.dmID {
			index = i
			break
		}
	}
	index = (index + delta + len(m.dmOptions)) % len(m.dmOptions)
	m.dmID = m.dmOptions[index].ID
}

// selectedSession returns the chosen session when one was picked.
func (m *Model) selectedSession() (session.Session, bool) {
	if m.sessionID == "" {
		return session.Session{}, false
	}
	return m.sessions.Session(m.sessionID)
}

// selectedManager returns the chosen display manager.
func (m *Model) selectedManager() (session.Manager, bool) {
	if m.sessionID == "" || m.dmID == "" {
		return session.Manager{}, false
	}
	return m.sessions.Manager(m.dmID)
}

// toSet turns a list into a lookup set.
func toSet(list []string) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, v := range list {
		out[v] = true
	}
	return out
}
