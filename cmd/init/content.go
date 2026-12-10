package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"init/internal/app"
	"init/internal/bank"
	"init/internal/config"
	"init/internal/preset"
	"init/internal/session"
)

// loadContent resolves the content banks and assembles everything the model
// needs from them. Content is always optional: a bank that cannot be fetched
// becomes a warning and the embedded data takes over.
func loadContent(cfg config.Config, extraBanks []string, noBank bool, presetID string) (bank.Result, app.Content) {
	var content app.Content

	var sources []bank.Source
	pinned := map[string]string{}

	state := config.LoadBankState()
	if !noBank {
		official := bank.OfficialSource()
		if state.OfficialRef != "" {
			official.Ref = state.OfficialRef
			official.URL = "https://github.com/4ngel2769/os-configs/releases/download/" + state.OfficialRef + "/bank.tar.gz"
			pinned["official"] = state.OfficialRef
		}
		sources = append(sources, official)
	}

	seen := map[string]bool{"official": true}
	add := func(name, url, dir, ref, sum string) {
		name = bankName(name, dir, url)
		if seen[name] {
			return
		}
		seen[name] = true
		sources = append(sources, bank.Source{Name: name, URL: url, Dir: dir, Ref: ref, SHA256: sum})
		if ref != "" {
			pinned[name] = ref
		}
	}
	for _, b := range state.Banks {
		add(b.Name, b.URL, b.Dir, b.Ref, b.SHA256)
	}
	for _, b := range cfg.Banks {
		add(b.Name, b.URL, b.Dir, b.Ref, b.SHA256)
	}
	for i, b := range extraBanks {
		if b == "" {
			continue
		}
		add(fmt.Sprintf("cli-%d", i+1), "", b, "", "")
	}

	res := bank.Resolve(bank.Options{
		CacheDir: config.BankCacheDir(),
		Sources:  sources,
		Pinned:   pinned,
	})
	content.Warnings = append(content.Warnings, res.Warnings...)
	content.Conflicts = append(content.Conflicts, res.Conflicts...)
	content.BankRef = res.Ref()
	content.Dotfiles = res.DotfilesDir()

	presetDirs := append(res.PresetDirs(), filepath.Join(config.ConfigDir(), "init", "presets"))
	presets, err := preset.Load(presetDirs...)
	if err != nil {
		content.Warnings = append(content.Warnings, "presets: "+err.Error())
	} else {
		content.Presets = presets
	}

	if dir := res.SessionDir(); dir != "" {
		set, err := session.Load(dir)
		if err != nil {
			content.Warnings = append(content.Warnings, "session: "+err.Error())
		} else {
			content.Sessions = set
		}
	}

	if presetID != "" {
		content.Preset = presetID
	} else if profile := config.LoadProfile(); profile.Preset != "" {
		content.Preset = profile.Preset
	}
	return res, content
}

// bankName gives anonymous banks a stable name so they can be pinned and their
// conflicts reported.
func bankName(name, dir, url string) string {
	if name != "" {
		return name
	}
	if dir != "" {
		return filepath.Base(filepath.Clean(dir))
	}
	if url != "" {
		return "bank"
	}
	return "bank"
}

// catalogDirs is the precedence order for catalog loading: banks first, then
// the user's own directory, then the embedded data (always last and always
// present).
func catalogDirs(res bank.Result) []string {
	dirs := res.CatalogDirs()
	dirs = append(dirs, filepath.Join(config.ConfigDir(), "init", "catalog"))
	return dirs
}

// printContentWarnings reports bank problems where a person will see them. The
// run still continues: content is an overlay, not a requirement.
func printContentWarnings(c app.Content) {
	for _, w := range c.Warnings {
		fmt.Fprintf(os.Stderr, "init: content: %s\n", w)
	}
	for _, conflict := range c.Conflicts {
		fmt.Fprintf(os.Stderr, "init: %s is defined by %v with different recipes; %s wins\n",
			conflict.ID, conflict.Sources, conflict.Detail)
	}
}

// stringList is a repeatable flag.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}
