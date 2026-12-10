package bank

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeBank writes a small bank directory and its manifest.
func makeBank(t *testing.T, dir, name, version, thirdparty string) {
	t.Helper()
	if thirdparty != "" {
		cat := filepath.Join(dir, "catalog")
		if err := os.MkdirAll(cat, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cat, "thirdparty.json"), []byte(thirdparty), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	man, err := BuildManifest(dir, name, version)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteManifest(dir, man); err != nil {
		t.Fatal(err)
	}
}

// tarGz packs a directory, as a release asset would.
func tarGz(t *testing.T, dir string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = tw.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestResolveLocalDir(t *testing.T) {
	dir := t.TempDir()
	makeBank(t, dir, "official", "bank-1", `{"apps":[{"id":"a","name":"A","install":{"type":"pm","package":"a"}}]}`)

	res := Resolve(Options{Sources: []Source{{Name: "official", Dir: dir}}})
	if len(res.Bundles) != 1 {
		t.Fatalf("bundles = %+v, warnings %v", res.Bundles, res.Warnings)
	}
	b := res.Bundles[0]
	if b.Ref != "bank-1" || b.Origin != "local" || b.Manifest == nil {
		t.Fatalf("bundle = %+v", b)
	}
	if res.Ref() != "bank-1" {
		t.Errorf("Ref = %q", res.Ref())
	}
	if got := res.CatalogDirs(); len(got) != 1 || got[0] != filepath.Join(dir, "catalog") {
		t.Errorf("CatalogDirs = %v", got)
	}
}

func TestResolveBareDirIsAllowed(t *testing.T) {
	dir := t.TempDir()
	res := Resolve(Options{Sources: []Source{{Name: "dev", Dir: dir}}})
	if len(res.Bundles) != 1 || len(res.Warnings) != 0 {
		t.Fatalf("bare directory should load: %+v %v", res.Bundles, res.Warnings)
	}
}

func TestResolveChecksumMismatchIsAWarning(t *testing.T) {
	dir := t.TempDir()
	makeBank(t, dir, "official", "bank-1", `{"apps":[]}`)
	if err := os.WriteFile(filepath.Join(dir, "catalog", "thirdparty.json"), []byte(`{"apps":[{"id":"tampered"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Resolve(Options{Sources: []Source{{Name: "official", Dir: dir}}})
	if len(res.Bundles) != 0 {
		t.Fatalf("tampered bank loaded: %+v", res.Bundles)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "thirdparty.json") || !strings.Contains(res.Warnings[0], "manifest") {
		t.Fatalf("warnings = %v", res.Warnings)
	}
}

func TestResolveConflicts(t *testing.T) {
	low := t.TempDir()
	high := t.TempDir()
	makeBank(t, low, "official", "bank-1", `{"apps":[{"id":"dup","name":"Dup","install":{"type":"pm","package":"one"}}]}`)
	makeBank(t, high, "personal", "bank-2", `{"apps":[{"id":"dup","name":"Dup","install":{"type":"pm","package":"two"}}]}`)

	res := Resolve(Options{Sources: []Source{{Name: "official", Dir: low}, {Name: "personal", Dir: high}}})
	if len(res.Conflicts) != 1 {
		t.Fatalf("conflicts = %+v", res.Conflicts)
	}
	c := res.Conflicts[0]
	if c.ID != "dup" || len(c.Sources) != 2 || c.Sources[1] != "personal" {
		t.Fatalf("conflict = %+v", c)
	}
	if !strings.Contains(c.Detail, "personal") {
		t.Errorf("detail should name the winner: %q", c.Detail)
	}
}

func TestResolveSameRecipeIsNotAConflict(t *testing.T) {
	one := t.TempDir()
	two := t.TempDir()
	body := `{"apps":[{"id":"same","name":"Same","install":{"type":"pm","package":"x"}}]}`
	makeBank(t, one, "official", "bank-1", body)
	makeBank(t, two, "personal", "bank-2", body)
	res := Resolve(Options{Sources: []Source{{Name: "official", Dir: one}, {Name: "personal", Dir: two}}})
	if len(res.Conflicts) != 0 {
		t.Fatalf("identical recipes conflict: %+v", res.Conflicts)
	}
}

func TestResolveDownloadAndOfflineCache(t *testing.T) {
	src := t.TempDir()
	makeBank(t, src, "official", "bank-9", `{"apps":[{"id":"a","name":"A","install":{"type":"pm","package":"a"}}]}`)
	archive := tarGz(t, src)

	served := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !served {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		w.Write(archive)
	}))
	defer srv.Close()

	cache := t.TempDir()
	res := Resolve(Options{
		CacheDir: cache,
		Sources:  []Source{{Name: "official", Ref: "bank-9", URL: srv.URL + "/bank.tar.gz"}},
	})
	if len(res.Bundles) != 1 || res.Bundles[0].Origin != "download" {
		t.Fatalf("download failed: %+v %v", res.Bundles, res.Warnings)
	}

	// The server goes away: the cached copy keeps working and says it is old.
	served = false
	var logs []string
	res = Resolve(Options{
		CacheDir: cache,
		Logf:     func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) },
		Sources:  []Source{{Name: "official", Ref: "bank-9", URL: srv.URL + "/bank.tar.gz"}},
	})
	if len(res.Bundles) != 1 || res.Bundles[0].Origin != "cache" {
		t.Fatalf("cache fallback failed: %+v %v", res.Bundles, res.Warnings)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "from cache") {
		t.Fatalf("cache use was not reported: %v", logs)
	}
}

func TestResolvePinning(t *testing.T) {
	src := t.TempDir()
	makeBank(t, src, "official", "bank-9", "")
	archive := tarGz(t, src)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(archive)
	}))
	defer srv.Close()

	cache := t.TempDir()
	res := Resolve(Options{
		CacheDir: cache,
		Sources: []Source{{
			Name: "official",
			Ref:  "bank-1",
			URL:  srv.URL + "/bank.tar.gz",
		}},
		Pinned: map[string]string{"official": "bank-0"},
	})
	if len(res.Bundles) != 1 {
		t.Fatalf("bundles = %+v warnings %v", res.Bundles, res.Warnings)
	}
	// The pin decides which cache slot is used, so a pinned bank never
	// follows a newer release by itself.
	if _, err := os.Stat(filepath.Join(cache, "official", "bank-0", ".complete")); err != nil {
		t.Fatalf("pinned cache slot missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "official", "bank-1")); !os.IsNotExist(err) {
		t.Fatalf("unpinned cache slot should not exist: %v", err)
	}
	if res.Bundles[0].Ref != "bank-9" {
		// The manifest is the truth about what is on disk.
		t.Fatalf("bundle ref = %q, want the manifest version", res.Bundles[0].Ref)
	}
}

func TestResolveSchemaTooNew(t *testing.T) {
	dir := t.TempDir()
	man := Manifest{Schema: Schema + 1, Version: "future", Files: map[string]File{}}
	b, err := json.Marshal(man)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bank.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	res := Resolve(Options{Sources: []Source{{Name: "official", Dir: dir}}})
	if len(res.Bundles) != 0 || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "schema") {
		t.Fatalf("bundles %+v warnings %v", res.Bundles, res.Warnings)
	}
}

func TestSafeJoin(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"../x", "a/../../x", "/abs", ".."} {
		if _, err := safeJoin(root, bad); err == nil {
			t.Errorf("safeJoin accepted %q", bad)
		}
	}
	if _, err := safeJoin(root, "catalog/thirdparty.json"); err != nil {
		t.Errorf("safeJoin rejected a normal path: %v", err)
	}
}
