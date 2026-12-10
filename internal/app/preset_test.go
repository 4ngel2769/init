package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"init/internal/catalog"
	"init/internal/detect"
	"init/internal/preset"
)

func TestPresetGridAppliesSelection(t *testing.T) {
	m := testModel(t)
	m.info.Distro = detect.Distro{ID: "debian", Name: "Debian", Family: "debian"}
	m.platform = platformDesktop
	m.presets = []preset.Preset{{
		ID:         "p",
		Name:       "P",
		Native:     []string{"firefox"},
		ThirdParty: []string{"ghost"},
		Shell:      "zsh",
		Session:    "gnome",
		Dotfiles:   []string{"host-a"},
	}}

	m.enterPreset()
	if len(m.presetMatched) != 1 || !m.presetMatched[0] {
		t.Fatalf("preset should match: %v", m.presetMatched)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if m.screen != screenSession {
		t.Fatalf("screen = %v, want session", m.screen)
	}
	if !m.nativeSel["firefox"] {
		t.Error("native selection not applied")
	}
	if m.thirdSel["ghost"] {
		t.Error("third-party id that the catalog does not have must be skipped")
	}
	if m.sessionID != "gnome" || m.dmID != "gdm" {
		t.Errorf("session = %q dm = %q, want gnome/gdm", m.sessionID, m.dmID)
	}
	if len(m.dotfileExtra) != 1 || m.dotfileExtra[0] != "host-a" {
		t.Errorf("dotfile extras = %v", m.dotfileExtra)
	}
}

func TestPresetThatDoesNotMatchStaysOnGrid(t *testing.T) {
	m := testModel(t)
	m.info.Distro = detect.Distro{ID: "debian", Family: "debian"}
	m.platform = platformDesktop
	m.presets = []preset.Preset{{ID: "arch-only", Name: "Arch", Families: []string{"arch"}, Native: []string{"firefox"}}}

	m.enterPreset()
	if m.presetMatched[0] {
		t.Fatal("arch preset matched on debian")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenPreset {
		t.Fatalf("screen = %v, want to stay on the preset grid", m.screen)
	}
	if m.nativeSel["firefox"] {
		t.Error("a dimmed preset applied its selection")
	}
}

func TestCustomKeyLeavesPresetGrid(t *testing.T) {
	m := testModel(t)
	m.info.Distro = detect.Distro{ID: "debian", Family: "debian"}
	m.platform = platformServer
	m.enterPreset()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if m.presetID != "" {
		t.Errorf("custom should clear the preset id, got %q", m.presetID)
	}
	if m.screen != screenDeps {
		t.Fatalf("screen = %v, want deps for a server", m.screen)
	}
}

func TestExtraNoticeOnlyOffArch(t *testing.T) {
	m := testModel(t)
	m.cat.Extra = []catalog.ThirdParty{
		{ID: "arch-only", Name: "Arch only", Install: &catalog.Install{Type: "pm", Package: "arch-only"}},
	}

	m.info.Distro.Family = "debian"
	notice := m.extraNotice()
	if !strings.Contains(notice, "1 extra packages only available on Arch-based distros") {
		t.Fatalf("notice = %q", notice)
	}

	m.info.Distro.Family = "arch"
	if notice := m.extraNotice(); notice != "" {
		t.Fatalf("Arch should not see the notice: %q", notice)
	}
}
