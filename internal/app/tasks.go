package app

import (
	"context"
	"fmt"
	"strings"

	"init/internal/catalog"
	"init/internal/detect"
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
			if p := a.PackageFor(pm); p != "" {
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
		if !a.Available(m.info.PM.ID) {
			item.Disabled = true
			item.Suffix = "unavailable on " + m.info.PM.Name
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

// catalogAppSelected is a helper for tests and logging.
func (m *Model) catalogAppSelected(id string) bool {
	if m.nativeSel[id] {
		return true
	}
	return m.thirdSel[id]
}
