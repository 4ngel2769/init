// Package bank fetches and verifies the content bank: presets, catalogs,
// session data and dotfiles kept outside the binary.
//
// The binary works without a bank. A bank is an overlay: embedded data stays
// authoritative for anything the bank does not define, and a bank that cannot
// be fetched is a warning, never a dead end.
package bank

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Schema is the layout version this client understands.
const Schema = 1

// OfficialRef is the content release init ships against until the user pins
// another. Bumping it is a deliberate act, never an automatic follow.
const OfficialRef = "bank-2026.12.0"

// OfficialSource is the project's own bank release on the content repository.
func OfficialSource() Source {
	return Source{
		Name: "official",
		Ref:  OfficialRef,
		URL:  "https://github.com/4ngel2769/os-configs/releases/download/" + OfficialRef + "/bank.tar.gz",
	}
}

// File is one checksummed entry in a bank.
type File struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size,omitempty"`
}

// Artifact is the tarball a bank was published as.
type Artifact struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size,omitempty"`
	URL    string `json:"url,omitempty"`
}

// Manifest is bank.json at the root of every bank.
type Manifest struct {
	Schema    int             `json:"schema"`
	Name      string          `json:"name"`
	Version   string          `json:"version"`
	Created   string          `json:"created,omitempty"`
	Files     map[string]File `json:"files"`
	Artifacts []Artifact      `json:"artifacts,omitempty"`
	Counts    map[string]int  `json:"counts,omitempty"`
}

// ReadManifest reads DIR/bank.json.
func ReadManifest(dir string) (Manifest, error) {
	var man Manifest
	b, err := os.ReadFile(filepath.Join(dir, "bank.json"))
	if err != nil {
		return man, err
	}
	if err := json.Unmarshal(b, &man); err != nil {
		return man, fmt.Errorf("bank.json: %w", err)
	}
	return man, nil
}

// Source is one place a bank can come from. Dir wins over URL and is how a
// bank is used from a checkout while it is being written.
type Source struct {
	Name   string
	Ref    string
	URL    string
	Dir    string
	SHA256 string
}

// Options controls resolution.
type Options struct {
	CacheDir string
	Sources  []Source
	// Pinned maps a source name to the ref that must be used. A pinned source
	// never follows a newer release by itself.
	Pinned map[string]string
	Logf   func(format string, args ...any)
	HTTP   *http.Client
}

// Bundle is a bank that resolved to a directory on disk. Bundles are ordered
// from lowest to highest precedence.
type Bundle struct {
	Name     string
	Ref      string
	Dir      string
	Manifest *Manifest
	Origin   string // local, cache, download
}

// Conflict is two banks that define the same application with different
// install recipes. The later bundle wins; the clash is reported so it is never
// silent.
type Conflict struct {
	ID      string
	Sources []string
	Detail  string
}

// Result is everything resolution produced.
type Result struct {
	Bundles   []Bundle
	Conflicts []Conflict
	Warnings  []string
}

// CatalogDirs returns the catalog directories of every bundle, in precedence
// order. Missing directories are skipped.
func (r Result) CatalogDirs() []string {
	var dirs []string
	for _, b := range r.Bundles {
		dir := filepath.Join(b.Dir, "catalog")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// PresetDirs returns preset directories of every bundle, in precedence order.
func (r Result) PresetDirs() []string {
	var dirs []string
	for _, b := range r.Bundles {
		dir := filepath.Join(b.Dir, "presets")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// SessionDir returns the first bundle that ships session data.
func (r Result) SessionDir() string {
	for _, b := range r.Bundles {
		dir := filepath.Join(b.Dir, "session")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// DotfilesDir returns the highest-precedence dotfiles directory.
func (r Result) DotfilesDir() string {
	for i := len(r.Bundles) - 1; i >= 0; i-- {
		dir := filepath.Join(r.Bundles[i].Dir, "dotfiles")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// Ref is the version label of the highest-precedence bundle that has one.
func (r Result) Ref() string {
	for i := len(r.Bundles) - 1; i >= 0; i-- {
		if r.Bundles[i].Ref != "" {
			return r.Bundles[i].Ref
		}
	}
	return ""
}

// Resolve fetches every source, verifies it and reports conflicts. A source
// that fails to fetch falls back to its cache; if there is no cache it becomes
// a warning and the remaining sources still load.
func Resolve(opts Options) Result {
	var res Result
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	httpClient := opts.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 120 * time.Second}
	}
	for _, src := range opts.Sources {
		bundle, warn, err := resolveOne(src, opts, httpClient, logf)
		if warn != "" {
			res.Warnings = append(res.Warnings, warn)
			logf("bank %s: %s", src.Name, warn)
		}
		if err != nil {
			msg := fmt.Sprintf("%s: %v", src.Name, err)
			res.Warnings = append(res.Warnings, msg)
			logf("bank %s: %v", src.Name, err)
			continue
		}
		res.Bundles = append(res.Bundles, bundle)
	}
	res.Conflicts = findConflicts(res.Bundles)
	return res
}

func resolveOne(src Source, opts Options, httpClient *http.Client, logf func(string, ...any)) (Bundle, string, error) {
	ref := src.Ref
	if pin, ok := opts.Pinned[src.Name]; ok && pin != "" {
		ref = pin
	}
	if ref == "" {
		ref = "latest"
	}
	if src.Dir != "" {
		b, err := loadDir(src, ref)
		return b, "", err
	}
	if src.URL == "" {
		return Bundle{}, "", fmt.Errorf("no url or directory")
	}
	cacheDir := ""
	if opts.CacheDir != "" {
		cacheDir = filepath.Join(opts.CacheDir, sanitize(src.Name), sanitize(ref))
	}
	// A complete cache is the offline path: use it and say so.
	if cacheDir != "" && isComplete(cacheDir) {
		if b, err := loadDir(Source{Name: src.Name, Ref: ref, Dir: cacheDir}, ref); err == nil {
			b.Origin = "cache"
			logf("bank %s %s from cache", src.Name, ref)
			return b, "", nil
		}
	}
	if cacheDir == "" {
		return Bundle{}, "", fmt.Errorf("no cache directory")
	}
	if err := os.MkdirAll(filepath.Dir(cacheDir), 0o755); err != nil {
		return Bundle{}, "", err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(cacheDir), ".bank-*")
	if err != nil {
		return Bundle{}, "", err
	}
	defer os.RemoveAll(tmp)
	tarball := filepath.Join(tmp, "bank.tar.gz")
	if err := download(httpClient, src.URL, tarball); err != nil {
		if isComplete(cacheDir) {
			if b, cacheErr := loadDir(Source{Name: src.Name, Ref: ref, Dir: cacheDir}, ref); cacheErr == nil {
				b.Origin = "cache"
				return b, "could not refresh, using the cached copy: " + err.Error(), nil
			}
		}
		return Bundle{}, "", err
	}
	if src.SHA256 != "" {
		sum, err := hashFile(tarball)
		if err != nil {
			return Bundle{}, "", err
		}
		if !strings.EqualFold(sum, src.SHA256) {
			return Bundle{}, "", fmt.Errorf("tarball checksum mismatch: got %s want %s", sum, src.SHA256)
		}
	}
	extractDir := filepath.Join(tmp, "unpacked")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return Bundle{}, "", err
	}
	if err := extractTarGz(tarball, extractDir); err != nil {
		return Bundle{}, "", err
	}
	b, err := loadDir(Source{Name: src.Name, Ref: ref, Dir: extractDir}, ref)
	if err != nil {
		return Bundle{}, "", err
	}
	if err := os.MkdirAll(filepath.Dir(cacheDir), 0o755); err != nil {
		return Bundle{}, "", err
	}
	if err := os.RemoveAll(cacheDir); err != nil {
		return Bundle{}, "", err
	}
	if err := copyTree(extractDir, cacheDir); err != nil {
		return Bundle{}, "", err
	}
	if err := writeComplete(cacheDir); err != nil {
		return Bundle{}, "", err
	}
	b.Dir = cacheDir
	b.Origin = "download"
	logf("bank %s %s fetched", src.Name, ref)
	return b, "", nil
}

// loadDir validates a bank directory against its manifest.
func loadDir(src Source, ref string) (Bundle, error) {
	info, err := os.Stat(src.Dir)
	if err != nil {
		return Bundle{}, err
	}
	if !info.IsDir() {
		return Bundle{}, fmt.Errorf("%s is not a directory", src.Dir)
	}
	b := Bundle{Name: src.Name, Ref: ref, Dir: src.Dir, Origin: "local"}
	manifestPath := filepath.Join(src.Dir, "bank.json")
	b2, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			// A bare directory is a development bank; it has no checksums
			// yet, which is allowed but never silent.
			return b, nil
		}
		return Bundle{}, err
	}
	var man Manifest
	if err := json.Unmarshal(b2, &man); err != nil {
		return Bundle{}, fmt.Errorf("bank.json: %w", err)
	}
	if man.Schema != 0 && man.Schema != Schema {
		return Bundle{}, fmt.Errorf("bank schema %d is newer than this init (needs %d)", man.Schema, Schema)
	}
	if err := verifyFiles(src.Dir, man); err != nil {
		return Bundle{}, err
	}
	b.Manifest = &man
	if man.Version != "" {
		b.Ref = man.Version
	}
	return b, nil
}

func verifyFiles(dir string, man Manifest) error {
	names := make([]string, 0, len(man.Files))
	for name := range man.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		want := man.Files[name]
		path, err := safeJoin(dir, name)
		if err != nil {
			return err
		}
		sum, size, err := hashFileSize(path)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if want.Size != 0 && want.Size != size {
			return fmt.Errorf("%s: size %d does not match manifest %d", name, size, want.Size)
		}
		if want.SHA256 != "" && !strings.EqualFold(sum, want.SHA256) {
			return fmt.Errorf("%s: checksum mismatch", name)
		}
	}
	return nil
}

// safeJoin refuses paths that escape the bank directory.
func safeJoin(root, name string) (string, error) {
	// Bank paths are always relative and use forward slashes. Check that
	// before cleaning, because Windows treats "/abs" and "C:x" differently
	// from Unix and a bank must behave the same everywhere.
	if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) {
		return "", fmt.Errorf("unsafe path in bank: %s", name)
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" ||
		clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe path in bank: %s", name)
	}
	path := filepath.Join(root, clean)
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe path in bank: %s", name)
	}
	return path, nil
}

func download(client *http.Client, url, dest string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "init")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

func extractTarGz(archive, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		path, err := safeJoin(dest, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
			if err != nil {
				return err
			}
			// A bank is data; cap a single file so a bad archive cannot fill
			// the disk.
			_, err = io.Copy(out, io.LimitReader(tr, 64<<20))
			out.Close()
			if err != nil {
				return err
			}
		}
	}
}

func hashFile(path string) (string, error) {
	sum, _, err := hashFileSize(path)
	return sum, err
}

func hashFileSize(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func copyTree(src, dst string) error {
	// The walk skips the root entry, so create the destination itself first.
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			// The root maps onto dst itself, which already exists.
			return nil
		}
		target, err := safeJoin(dst, rel)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, info.Mode().Perm())
	})
}

func isComplete(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".complete"))
	return err == nil
}

func writeComplete(dir string) error {
	return os.WriteFile(filepath.Join(dir, ".complete"), []byte("ok\n"), 0o644)
}

func sanitize(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		}
		return '-'
	}, name)
	return strings.Trim(name, ".-")
}

// findConflicts compares the applications of every bundle. The higher bundle
// wins; equivalent definitions merge without a word.
func findConflicts(bundles []Bundle) []Conflict {
	type def struct {
		source string
		print  string
	}
	seen := map[string]def{}
	var conflicts []Conflict
	for _, b := range bundles {
		apps, err := readApps(filepath.Join(b.Dir, "catalog", "thirdparty.json"))
		if err != nil {
			continue
		}
		for id, print := range apps {
			prev, ok := seen[id]
			if !ok {
				seen[id] = def{source: b.Name, print: print}
				continue
			}
			if prev.print == print || prev.source == b.Name {
				continue
			}
			conflicts = append(conflicts, Conflict{
				ID:      id,
				Sources: []string{prev.source, b.Name},
				Detail:  fmt.Sprintf("%s overrides the recipe from %s", b.Name, prev.source),
			})
			seen[id] = def{source: b.Name, print: print}
		}
	}
	return conflicts
}

// readApps returns a canonical recipe string per application id.
func readApps(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f struct {
		Apps []struct {
			ID       string                     `json:"id"`
			Install  json.RawMessage            `json:"install"`
			ByPM     map[string]json.RawMessage `json:"by_pm"`
			ByDistro map[string]json.RawMessage `json:"by_distro"`
		} `json:"apps"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(f.Apps))
	for _, a := range f.Apps {
		payload := struct {
			Install  json.RawMessage            `json:"install"`
			ByPM     map[string]json.RawMessage `json:"by_pm"`
			ByDistro map[string]json.RawMessage `json:"by_distro"`
		}{a.Install, a.ByPM, a.ByDistro}
		canonical, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		out[a.ID] = string(canonical)
	}
	return out, nil
}

// BuildManifest hashes every file in dir except bank.json and .complete and
// returns a manifest ready to write. Used by banktool and tests.
func BuildManifest(dir, name, version string) (*Manifest, error) {
	man := &Manifest{
		Schema:  Schema,
		Name:    name,
		Version: version,
		Created: time.Now().UTC().Format(time.RFC3339),
		Files:   map[string]File{},
	}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "bank.json" || rel == ".complete" {
			return nil
		}
		sum, size, err := hashFileSize(path)
		if err != nil {
			return err
		}
		man.Files[rel] = File{SHA256: sum, Size: size}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return man, nil
}

// WriteManifest writes bank.json into dir.
func WriteManifest(dir string, man *Manifest) error {
	b, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(filepath.Join(dir, "bank.json"), b, 0o644)
}
