package app

import (
	"fmt"
	"strings"
	"testing"

	zone "github.com/lrstanley/bubblezone"

	"init/internal/catalog"
	"init/internal/config"
	"init/internal/detect"
	"init/internal/installer"
	"init/internal/ui"
)

func testModel(t *testing.T) *Model {
	t.Helper()
	zone.NewGlobal()
	cat := catalog.Catalog{
		Native: []catalog.NativeApp{
			{ID: "firefox", Name: "Firefox", Category: "web", Packages: map[string]string{"apt": "firefox"}},
			{ID: "git", Name: "git", Category: "dev", Packages: map[string]string{"apt": "git"}},
		},
	}
	m := New(config.Config{}, cat, false, "test")
	m.width, m.height = 80, 24
	m.info.PM = detect.PackageManager{ID: "apt", Name: "APT"}
	return m
}

func TestNativeRowsGroupedByCategory(t *testing.T) {
	m := testModel(t)
	m.enterNative()

	// Two categories, so two headers plus the two apps.
	if len(m.nativeRows) != 4 {
		t.Fatalf("got %d rows, want 4", len(m.nativeRows))
	}
	if !m.nativeRows[0].Header || m.nativeRows[0].Name != "Browsers & web" {
		t.Fatalf("first row should be the web header: %+v", m.nativeRows[0])
	}
	if m.nativeRows[1].ID != "firefox" {
		t.Fatalf("second row should be firefox: %+v", m.nativeRows[1])
	}
	if !m.nativeRows[2].Header || m.nativeRows[2].Name != "Development" {
		t.Fatalf("third row should be the dev header: %+v", m.nativeRows[2])
	}
	if m.nativeList.Cursor != 1 {
		t.Fatalf("cursor should start on the first app, got %d", m.nativeList.Cursor)
	}

	// Moving down must skip the dev header at row 2.
	ui.MoveSelectable(&m.nativeList, m.nativeRows, 1, len(m.nativeRows))
	if m.nativeList.Cursor != 3 {
		t.Fatalf("cursor = %d, want 3", m.nativeList.Cursor)
	}
}

func TestDepsWithoutMissingGoesToShell(t *testing.T) {
	m := testModel(t)
	m.screen = screenDeps
	m.Update(depsMsg{})
	if m.screen != screenShellAsk {
		t.Fatalf("screen = %v, want shell ask", m.screen)
	}
}

func TestShellFlow(t *testing.T) {
	m := testModel(t)
	m.cat.Shells = []catalog.Shell{
		{ID: "zsh", Name: "zsh", Packages: map[string]string{"apt": "zsh"}},
		{ID: "fish", Name: "fish", Packages: map[string]string{"apt": "fish"}},
	}
	m.cat.Prompts = []catalog.Prompt{
		{ID: "oh-my-zsh", Name: "oh-my-zsh", Shell: "zsh", Script: "https://example/zsh", Themes: []string{"agnoster", "ys"}},
		{ID: "oh-my-posh", Name: "oh-my-posh", Shell: "any", Script: "https://example/posh", Themes: []string{"atomic"}},
	}

	m.enterShellAsk()
	if m.screen != screenShellAsk {
		t.Fatalf("screen = %v, want shell ask", m.screen)
	}
	m.keysConfirm("enter")
	if m.screen != screenShell {
		t.Fatalf("screen = %v, want shell list", m.screen)
	}
	// The first row is the group header, so the cursor starts on zsh.
	m.keysShell(" ")
	if !m.shellSel["zsh"] {
		t.Fatal("space should select the focused shell")
	}
	m.keysShell("c")
	if m.screen != screenShellPrompt {
		t.Fatalf("screen = %v, want prompt picker", m.screen)
	}
	if len(m.promptOptions) != 2 {
		t.Fatalf("prompt options = %d, want 2", len(m.promptOptions))
	}
	m.keysShellPrompt("enter")
	if m.screen != screenShellTheme {
		t.Fatalf("screen = %v, want theme list", m.screen)
	}
	m.keysShellTheme("enter")
	if m.screen != screenNative {
		t.Fatalf("screen = %v, want native list", m.screen)
	}
	if m.chosenTheme() != "agnoster" {
		t.Fatalf("theme = %q, want agnoster", m.chosenTheme())
	}
}

func TestShellTasksFollowSelection(t *testing.T) {
	m := testModel(t)
	m.cat.Shells = []catalog.Shell{
		{ID: "zsh", Name: "zsh", Packages: map[string]string{"apt": "zsh"}},
	}
	m.cat.Prompts = []catalog.Prompt{
		{ID: "oh-my-zsh", Name: "oh-my-zsh", Shell: "zsh", Script: "https://example/zsh", Themes: []string{"agnoster"}},
	}
	m.shells = m.cat.Shells
	m.shellOn = true
	m.shellSel["zsh"] = true
	m.promptOptions = m.cat.Prompts
	m.promptID = "oh-my-zsh"
	m.themeOptions = []string{"agnoster"}
	m.themeCursor = 0
	m.engine = installer.New(m.info.PM, detect.Distro{ID: "debian", Family: "debian"})

	m.buildTasks()
	var titles []string
	for _, task := range m.tasks {
		titles = append(titles, task.title)
	}
	joined := strings.Join(titles, "\n")
	for _, want := range []string{"Installing shells [zsh]", "Installing oh-my-zsh", "Applying oh-my-zsh theme agnoster", "Setting zsh as the default shell"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("tasks missing %q:\n%s", want, joined)
		}
	}
}

func TestShellScriptFallbackWhenNoPackage(t *testing.T) {
	m := testModel(t)
	m.info.PM = detect.PackageManager{ID: "apt", Name: "APT"}
	m.info.Distro = detect.Distro{ID: "ubuntu", Family: "debian"}
	m.cat.Shells = []catalog.Shell{
		{ID: "pwsh", Name: "PowerShell", Command: "pwsh", Packages: map[string]string{"apk": "powershell"}, Script: "https://example/pwsh"},
	}
	m.shells = m.cat.Shells
	m.shellOn = true
	m.shellSel["pwsh"] = true
	m.engine = installer.New(m.info.PM, m.info.Distro)

	m.buildTasks()
	var titles []string
	for _, task := range m.tasks {
		titles = append(titles, task.title)
	}
	joined := strings.Join(titles, "\n")
	if strings.Contains(joined, "Installing shells") {
		t.Fatalf("pwsh should not be installed as a package on Ubuntu:\n%s", joined)
	}
	if !strings.Contains(joined, "Installing PowerShell") {
		t.Fatalf("pwsh script fallback missing:\n%s", joined)
	}
}

func TestLegendListsEveryCategory(t *testing.T) {
	m := testModel(t)
	m.enterNative()
	m.showLegend = true
	body := m.screenBody(m.layoutWidth())
	for _, want := range []string{"Browsers & web", "Communication", "Development", "Utilities"} {
		if !strings.Contains(body, want) {
			t.Fatalf("legend missing %q", want)
		}
	}
	if !strings.Contains(body, "Every app name is coloured") {
		t.Fatal("legend should explain the colours")
	}
}

func TestConfirmHintsDoNotRepeatChoices(t *testing.T) {
	m := testModel(t)
	m.screen = screenConfirm
	for _, h := range m.hints() {
		if h.Key == "y" || h.Key == "n" {
			t.Fatalf("hint row repeats the body choice %q", h.Key)
		}
	}
}

func TestDoneSummaryCountsInstalledApps(t *testing.T) {
	m := testModel(t)
	m.tasks = []task{
		{title: "native", status: ui.TaskDone, apps: 3},
		{title: "App", status: ui.TaskDone, apps: 1},
		{title: "Skipped", status: ui.TaskSkipped, apps: 1},
	}
	m.screen = screenDone
	body := ui.Strip(m.screenBody(m.layoutWidth()))
	if !strings.Contains(body, "4 apps installed") {
		t.Fatalf("summary missing install count: %q", body)
	}
	if !strings.Contains(body, "1 task(s) skipped") {
		t.Fatalf("summary missing skip count: %q", body)
	}
}

func TestDoneOffersMoreSoftware(t *testing.T) {
	m := testModel(t)
	m.screen = screenDone
	var more, quit bool
	for _, b := range m.actions() {
		switch b.zone {
		case "done:more":
			more = true
		case "done:quit":
			quit = true
		}
	}
	if !more || !quit {
		t.Fatalf("done actions: more=%v quit=%v, want both", more, quit)
	}
}

func TestTaskWindowCentresRunningTask(t *testing.T) {
	tasks := make([]ui.Task, 30)
	for i := range tasks {
		tasks[i] = ui.Task{Title: "task", Status: ui.TaskPending}
	}
	tasks[20].Status = ui.TaskRunning

	shown, above, below := taskWindow(tasks, 20, 8)
	if len(shown) != 6 {
		t.Fatalf("shown %d tasks, want 6 with two indicator rows", len(shown))
	}
	if above != 17 || below != 7 {
		t.Fatalf("above=%d below=%d, want 17 and 7", above, below)
	}
	found := false
	for _, task := range shown {
		if task.Status == ui.TaskRunning {
			found = true
		}
	}
	if !found {
		t.Fatal("running task should stay in the window")
	}

	// A short list is returned untouched.
	short := tasks[:4]
	shown, above, below = taskWindow(short, 0, 8)
	if len(shown) != 4 || above != 0 || below != 0 {
		t.Fatalf("short list changed: %d %d %d", len(shown), above, below)
	}
}

func TestInstallViewFitsTerminal(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.screen = screenInstall
	for i := 0; i < 40; i++ {
		status := ui.TaskDone
		if i == 25 {
			status = ui.TaskRunning
		} else if i > 25 {
			status = ui.TaskPending
		}
		m.tasks = append(m.tasks, task{
			title:  fmt.Sprintf("Installing app-%02d", i),
			status: status,
		})
	}
	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) > m.height-1 {
		t.Fatalf("view has %d lines, want at most %d", len(lines), m.height-1)
	}
	for i, line := range lines {
		if w := ui.Width(line); w > m.width-1 {
			t.Fatalf("line %d is %d cells wide, want at most %d", i, w, m.width-1)
		}
	}
	plain := ui.Strip(view)
	if !strings.Contains(plain, "Installing app-25") {
		t.Fatalf("running task missing from view:\n%s", plain)
	}
	if !strings.Contains(plain, "Installing") || !strings.Contains(plain, "complete") {
		t.Fatalf("view lost its title or progress:\n%s", plain)
	}
}

func TestSkipFailedTaskContinues(t *testing.T) {
	m := testModel(t)
	m.tasks = []task{
		{title: "first", status: ui.TaskFailed},
		{title: "second", status: ui.TaskPending},
	}
	m.failed = true

	cmd := m.skipTask()
	if cmd == nil {
		t.Fatal("skip should start the next task")
	}
	if m.tasks[0].status != ui.TaskSkipped {
		t.Fatalf("failed task status = %v, want skipped", m.tasks[0].status)
	}
	if m.tasks[1].status != ui.TaskRunning {
		t.Fatalf("next task status = %v, want running", m.tasks[1].status)
	}
	if !m.installing || m.failed {
		t.Fatalf("installing=%v failed=%v, want true/false", m.installing, m.failed)
	}
}
