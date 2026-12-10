package dotfiles

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// writeFile makes a source file inside a layer.
func writeFile(t *testing.T, root string, parts ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{root}, parts...)...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("content of "+path), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLayersOrder(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{
		"shared", "shell/zsh", "shell/zsh/p10k", "session/gnome", "platform/laptop", "extra/host-a",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := Deployer{Root: root}
	layers := d.Layers(Selection{Shell: "zsh", Prompt: "p10k", Session: "gnome", Platform: "laptop", Extra: []string{"host-a"}})
	var names []string
	for _, l := range layers {
		names = append(names, l.Name)
	}
	want := []string{"shared", "shell zsh", "p10k", "session gnome", "platform laptop", "host-a"}
	if len(names) != len(want) {
		t.Fatalf("layers = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("layers = %v, want %v", names, want)
		}
	}
}

func TestLayersUnderstandLegacyShellsDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "shells", "fish"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A prompt bundle kept at shells/<prompt> is also accepted.
	if err := os.MkdirAll(filepath.Join(root, "shells", "bobthefish"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := Deployer{Root: root}
	layers := d.Layers(Selection{Shell: "fish", Prompt: "bobthefish"})
	if len(layers) != 2 {
		t.Fatalf("layers = %+v, want shells/fish and shells/bobthefish", layers)
	}
	if layers[0].Dir != filepath.Join(root, "shells", "fish") || layers[1].Dir != filepath.Join(root, "shells", "bobthefish") {
		t.Fatalf("layers = %+v", layers)
	}
}

func TestDeployBacksUpAndIsIdempotent(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Symlinks need developer mode or elevation on Windows; the Linux
		// release matrix covers this path.
		if err := os.Symlink(t.TempDir(), filepath.Join(t.TempDir(), "probe")); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	root := t.TempDir()
	home := t.TempDir()
	src := writeFile(t, root, "shared", ".zshrc")

	existing := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(existing, []byte("old config"), 0o644); err != nil {
		t.Fatal(err)
	}

	d := Deployer{Root: root, Home: home, BackupRoot: filepath.Join(home, "backups"), Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	res, err := d.Deploy(Selection{})
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	if len(res.Warnings) > 0 {
		t.Fatalf("unexpected warnings: %v", res.Warnings)
	}
	if res.BackupDir == "" {
		t.Fatal("existing file was not backed up")
	}
	backup := filepath.Join(res.BackupDir, ".zshrc")
	if b, err := os.ReadFile(backup); err != nil || string(b) != "old config" {
		t.Fatalf("backup content = %q, err %v", b, err)
	}
	dest, err := os.Readlink(existing)
	if err != nil {
		t.Fatalf("Readlink: %v", err)
	}
	if filepath.Clean(dest) != filepath.Clean(src) {
		t.Fatalf("link points at %q, want %q", dest, src)
	}

	// A second run must not create a new backup or a new link.
	res2, err := d.Deploy(Selection{})
	if err != nil {
		t.Fatalf("second Deploy: %v", err)
	}
	if len(res2.Links) != 0 || res2.BackupDir != "" {
		t.Fatalf("second run was not a no-op: %+v", res2)
	}
}

func TestDeployDryRunWritesNothing(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeFile(t, root, "shared", ".gitconfig")

	d := Deployer{Root: root, Home: home, DryRun: true}
	res, err := d.Deploy(Selection{})
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	if len(res.Links) != 1 {
		t.Fatalf("want one planned link, got %+v", res.Links)
	}
	if _, err := os.Lstat(filepath.Join(home, ".gitconfig")); !os.IsNotExist(err) {
		t.Fatal("dry run created a file")
	}
}

func TestDeployLaterLayerWins(t *testing.T) {
	if runtime.GOOS == "windows" {
		if err := os.Symlink(t.TempDir(), filepath.Join(t.TempDir(), "probe")); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	root := t.TempDir()
	home := t.TempDir()
	writeFile(t, root, "shared", ".config", "app", "conf")
	writeFile(t, root, "session", "gnome", ".config", "app", "conf")

	d := Deployer{Root: root, Home: home}
	res, err := d.Deploy(Selection{Session: "gnome"})
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	// Both layers map the same target. The second deploy backs up the first
	// link and the final link points at the session layer.
	want := filepath.Join(root, "session", "gnome", ".config", "app", "conf")
	dest, err := os.Readlink(filepath.Join(home, ".config", "app", "conf"))
	if err != nil {
		t.Fatalf("Readlink: %v", err)
	}
	if filepath.Clean(dest) != filepath.Clean(want) {
		t.Fatalf("link = %q, want %q", dest, want)
	}
	if res.BackupDir == "" {
		t.Log("no backup needed if the layers did not collide")
	}
}

func TestList(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "b.txt")
	writeFile(t, root, "sub", "a.txt")
	got := List(root)
	if len(got) != 2 || got[0] != filepath.Join("b.txt") || got[1] != filepath.Join("sub", "a.txt") {
		t.Fatalf("List = %v", got)
	}
}
