package app

import (
	"strings"
	"testing"

	zone "github.com/lrstanley/bubblezone"

	"init/internal/catalog"
	"init/internal/config"
	"init/internal/detect"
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
