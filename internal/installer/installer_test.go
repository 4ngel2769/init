package installer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"init/internal/catalog"
	"init/internal/detect"
)

func pmStub() detect.PackageManager { return detect.PackageManager{ID: "apt", Name: "apt"} }

func TestLatestAssetMatchesCaseInsensitively(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("release lookup should send a User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v1.2.3",
			"assets": [
				{"name": "tool_Darwin_arm64.tar.gz", "browser_download_url": "https://example/darwin"},
				{"name": "tool_Linux_amd64.tar.gz", "browser_download_url": "https://example/linux"}
			]
		}`))
	}))
	defer srv.Close()

	e := New(pmStub(), detect.Distro{ID: "debian", Family: "debian"})
	e.APIBase = srv.URL
	got, err := e.latestAsset(context.Background(), "o/r", "linux_amd64")
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://example/linux" {
		t.Fatalf("got %+v", got)
	}
}

func TestLatestAssetPrefersInstallableOverChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v1","assets":[
			{"name":"tool-linux.tar.gz.sha256","browser_download_url":"https://example/sum"},
			{"name":"tool-linux.tar.gz","browser_download_url":"https://example/tool"}
		]}`))
	}))
	defer srv.Close()

	e := New(pmStub(), detect.Distro{ID: "debian", Family: "debian"})
	e.APIBase = srv.URL
	got, err := e.latestAsset(context.Background(), "o/r", "linux.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "tool-linux.tar.gz" {
		t.Fatalf("picked %q, want the archive over its checksum", got.Name)
	}
}

func TestInstallPackageArchive(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "tool.tar.gz")
	writeTarGz(t, archive, "pkg/tool", []byte("package binary"))
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()

	e := New(pmStub(), detect.Distro{ID: "debian", Family: "debian"})
	dest := t.TempDir()
	app := catalog.ThirdParty{ID: "x", Name: "x"}
	m := catalog.Install{Type: "package", URL: srv.URL + "/tool.tar.gz", Binary: "tool", Dest: dest}
	if err := e.installPackage(context.Background(), app, m); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "tool"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "package binary" {
		t.Fatalf("content: %q", b)
	}
}

func TestLatestAssetErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v1","assets":[{"name":"tool-linux-amd64.tar.gz","browser_download_url":"https://example/linux"}]}`))
	}))
	defer srv.Close()

	e := New(pmStub(), detect.Distro{ID: "debian", Family: "debian"})
	e.APIBase = srv.URL
	if _, err := e.latestAsset(context.Background(), "o/r", "darwin"); err == nil {
		t.Fatal("no matching asset should be an error")
	}
	if _, err := e.latestAsset(context.Background(), "", "linux"); err == nil {
		t.Fatal("missing repo should be an error")
	}
	got, err := e.latestAsset(context.Background(), "o/r", "linux")
	if err != nil {
		t.Fatalf("substring match should work: %v", err)
	}
	if got.Name != "tool-linux-amd64.tar.gz" {
		t.Fatalf("got %+v", got)
	}
}

func TestSafeJoinRejectsEscape(t *testing.T) {
	dir := t.TempDir()
	ok, err := safeJoin(dir, "bin/tool")
	if err != nil {
		t.Fatal(err)
	}
	if ok != filepath.Join(dir, "bin", "tool") {
		t.Fatalf("got %q", ok)
	}
	for _, bad := range []string{"../evil", "a/../../evil", "..\\evil"} {
		if _, err := safeJoin(dir, bad); err == nil {
			t.Fatalf("%q should be rejected", bad)
		}
	}
}

func TestExtractTarGzFindsNestedBinary(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "tool.tar.gz")
	writeTarGz(t, archive, "tool-1.0/bin/tool", []byte("#!/bin/sh\n"))

	out := t.TempDir()
	got, err := extract(archive, out, "tool")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "tool" {
		t.Fatalf("got %q", got)
	}
	b, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "#!/bin/sh\n" {
		t.Fatalf("content: %q", b)
	}

	// An archive that does not contain the binary is a clear error.
	if _, err := extract(archive, t.TempDir(), "missing"); err == nil {
		t.Fatal("missing binary should fail")
	}
	// Unpacked archives with no requested binary report no path.
	if got, err := extract(archive, t.TempDir(), ""); err != nil || got != "" {
		t.Fatalf("binary-less extract: %q %v", got, err)
	}
}

func TestExtractZip(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "tool.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("package/tool")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("zip binary")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := extract(archive, t.TempDir(), "tool")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "zip binary" {
		t.Fatalf("content: %q", b)
	}
}

func TestExtractLeavesPlainFileAlone(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "tool")
	if err := os.WriteFile(file, []byte("raw"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := extract(file, t.TempDir(), "tool")
	if err != nil {
		t.Fatal(err)
	}
	if got != file {
		t.Fatalf("plain file should be returned unchanged, got %q", got)
	}
}

func TestFindBinaryFallsBackToPlatformName(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "netwatch"), 0o755); err != nil {
		t.Fatal(err)
	}
	platform := filepath.Join(dir, "netwatch", "netwatch-linux-x86_64")
	if err := os.WriteFile(platform, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := findBinary(dir, "netwatch")
	if err != nil {
		t.Fatal(err)
	}
	if got != platform {
		t.Fatalf("got %q, want %q", got, platform)
	}

	// An exact match still wins over a prefixed sibling.
	exact := filepath.Join(dir, "netwatch", "netwatch")
	if err := os.WriteFile(exact, []byte("exact"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := findBinary(dir, "netwatch"); err != nil || got != exact {
		t.Fatalf("exact match: %q %v", got, err)
	}
}

func TestInstallBinaryAsCopiesAndDryRun(t *testing.T) {
	src := filepath.Join(t.TempDir(), "downloaded")
	if err := os.WriteFile(src, []byte("binary"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := New(pmStub(), detect.Distro{ID: "debian", Family: "debian"})
	dest := t.TempDir()
	got, err := e.installBinaryAs(src, dest, "tool")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(dest, "tool") {
		t.Fatalf("got %q", got)
	}
	b, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "binary" {
		t.Fatalf("content: %q", b)
	}

	e.DryRun = true
	pending := filepath.Join(dest, "dry")
	if got, err := e.installBinaryAs(src, dest, "dry"); err != nil || got != pending {
		t.Fatalf("dry run: %q %v", got, err)
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatal("dry run must not write the file")
	}
}

func TestHumanBytes(t *testing.T) {
	cases := map[int64]string{
		0:       "unknown size",
		512:     "512 B",
		2048:    "2.0 KB",
		5 << 20: "5.0 MB",
	}
	for n, want := range cases {
		if got := humanBytes(n); got != want {
			t.Fatalf("%d: got %q, want %q", n, got, want)
		}
	}
}

func TestShebangInterpreter(t *testing.T) {
	cases := map[string]string{
		"#!/usr/bin/env sh\necho hi\n":          "sh",
		"#!/usr/bin/env bash\necho hi\n":        "bash",
		"#!/bin/bash\n":                         "bash",
		"#!/usr/bin/env -S bash -e\n":           "bash",
		"#!/usr/bin/env NODE=1 zsh\n":           "zsh",
		"\uFEFF#!/bin/sh\n":                     "sh",
		"echo no shebang\n":                     "",
		"#!/usr/bin/env python3\nprint('hi')\n": "",
	}
	for script, want := range cases {
		if got := shebangInterpreter(script); got != want {
			t.Fatalf("%q: got %q, want %q", script, got, want)
		}
	}
}

func TestLineWriterSanitizesOutput(t *testing.T) {
	var log bytes.Buffer
	e := New(pmStub(), detect.Distro{ID: "debian", Family: "debian"})
	e.Out = &log
	w := lineWriter{e}
	_, _ = w.Write([]byte("\x1b[31mred\x1b[0m loading 10%\r20%\n\x07bell\ttab\r\n"))
	if got := e.LastOutput(); got != "bell tab" {
		t.Fatalf("last output = %q, want clean final line", got)
	}
	out := e.Output(10)
	want := []string{"20%", "bell tab"}
	if strings.Join(out, "|") != strings.Join(want, "|") {
		t.Fatalf("output = %q, want %q", out, want)
	}
	if strings.Contains(log.String(), "\x1b") || strings.Contains(log.String(), "\x07") {
		t.Fatalf("log kept control bytes: %q", log.String())
	}
}

func TestMergeUserBinsOrdersUserDirsFirst(t *testing.T) {
	home := t.TempDir()
	for _, rel := range []string{
		".local/bin",
		".cargo/bin",
		".nvm/versions/node/v9.11.2/bin",
		".nvm/versions/node/v20.10.0/bin",
	} {
		if err := os.MkdirAll(filepath.Join(home, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	local := filepath.Join(home, filepath.FromSlash(".local/bin"))
	got := mergeUserBins(home, []string{"/usr/bin", local, "/usr/bin"})
	if got[0] != local {
		t.Fatalf("first entry = %q, want %q", got[0], local)
	}
	node20 := filepath.Join(home, filepath.FromSlash(".nvm/versions/node/v20.10.0/bin"))
	node9 := filepath.Join(home, filepath.FromSlash(".nvm/versions/node/v9.11.2/bin"))
	i20, i9 := indexOf(got, node20), indexOf(got, node9)
	if i20 < 0 || i9 < 0 || i20 > i9 {
		t.Fatalf("nvm versions not newest first: %q", got)
	}
	if n := strings.Count(strings.Join(got, "\n"), local); n != 1 {
		t.Fatalf("existing PATH entry duplicated %d times", n)
	}
	if got[len(got)-1] != "/usr/bin" {
		t.Fatalf("system PATH should come last: %q", got)
	}
}

func indexOf(list []string, want string) int {
	for i, v := range list {
		if v == want {
			return i
		}
	}
	return -1
}

func TestLookupBinaryFindsUserLocalBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer scripts run through sh")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "init-lookup-probe"
	target := filepath.Join(bin, name)
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := New(pmStub(), detect.Distro{})
	if got := e.LookupBinary(name); got != target {
		t.Fatalf("LookupBinary(%q) = %q, want %q", name, got, target)
	}
}

func TestInstallScriptRunsWithShebangAndArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer scripts run through sh")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("#!/usr/bin/env sh\n[ \"$1\" = \"-y\" ] || exit 7\necho script-ok \"$1\"\n"))
	}))
	defer srv.Close()

	e := New(pmStub(), detect.Distro{ID: "debian", Family: "debian"})
	if err := e.InstallScript(context.Background(), "demo", srv.URL+"/install.sh", []string{"-y"}, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(e.Output(10), "\n"), "script-ok -y") {
		t.Fatalf("script output missing: %v", e.Output(10))
	}
}

func writeTarGz(t *testing.T, path, name string, body []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name:     name,
		Mode:     0o755,
		Size:     int64(len(body)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}
