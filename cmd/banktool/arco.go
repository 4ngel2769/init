package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"init/internal/catalog"
)

// arcoRegistry is the old os-configs registry: a map keyed by package name.
type arcoRegistry map[string]struct {
	Label     string      `json:"label"`
	Platforms []string    `json:"platforms"`
	Arch      *arcoMethod `json:"arch"`
}

type arcoMethod struct {
	Manager string `json:"manager"`
	Package string `json:"package"`
}

type arcoCategories map[string]struct {
	Label string   `json:"label"`
	Apps  []string `json:"apps"`
}

// arcoFile mirrors the catalog's third-party file shape.
type arcoFile struct {
	Apps []catalog.ThirdParty `json:"apps"`
}

// arcoCategory maps the old category ids onto init's ten categories.
var arcoCategory = map[string]string{
	"accessories":          "util",
	"browsers":             "web",
	"communication":        "comms",
	"communication-remote": "comms",
	"creator":              "media",
	"developer":            "dev",
	"filemanagers":         "util",
	"fonts":                "util",
	"gaming":               "gaming",
	"gaming-tools":         "gaming",
	"internet-cloud":       "web",
	"internet-downloaders": "util",
	"internet-mail":        "comms",
	"internet-vpn":         "util",
	"media-audio":          "media",
	"media-video":          "media",
	"office":               "util",
	"terminals":            "dev",
	"theming":              "util",
	"utilities":            "util",
}

func importArcoCmd(args []string) int {
	fs := flag.NewFlagSet("import-arco", flag.ContinueOnError)
	registryPath := fs.String("registry", "", "path to registry-arco.json")
	catPath := fs.String("categories", "", "path to categories-arco.json")
	out := fs.String("out", "arco.json", "output file")
	validate := fs.Bool("validate", false, "check each package against Arch and the AUR")
	keepMissing := fs.Bool("keep-missing", false, "keep packages that validation says are missing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *registryPath == "" {
		fmt.Fprintln(os.Stderr, "banktool: -registry is required")
		return 2
	}

	var reg arcoRegistry
	if err := readJSON(*registryPath, &reg); err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	catOf := map[string]string{}
	if *catPath != "" {
		var cats arcoCategories
		if err := readJSON(*catPath, &cats); err != nil {
			fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
			return 1
		}
		for id, c := range cats {
			mapped := arcoCategory[id]
			if mapped == "" {
				mapped = "util"
			}
			for _, app := range c.Apps {
				catOf[app] = mapped
			}
		}
	}

	apps := make([]catalog.ThirdParty, 0, len(reg))

	for id, entry := range reg {
		if entry.Arch == nil || entry.Arch.Package == "" {
			continue
		}
		typ := "pm"
		switch entry.Arch.Manager {
		case "aur":
			typ = "aur"
		case "pacman", "":
			typ = "pm"
		default:
			// Other managers in the old registry never applied to Arch.
			continue
		}

		name := entry.Label
		if name == "" {
			name = id
		}
		app := catalog.ThirdParty{
			ID:        id,
			Name:      name,
			Category:  catOf[id],
			Platforms: entry.Platforms,
			Install: &catalog.Install{
				Type:    typ,
				Package: entry.Arch.Package,
			},
		}
		if app.Category == "" {
			app.Category = "util"
		}
		apps = append(apps, app)
	}

	if *validate {
		kept, missing, unknown, moved := validateArco(apps)
		if !*keepMissing {
			apps = kept
		}
		fmt.Printf("validated: %d kept, %d missing, %d could not be checked, %d moved to the AUR\n",
			len(kept), len(missing), len(unknown), moved)
		for _, m := range missing {
			fmt.Printf("  missing: %s (%s)\n", m.ID, m.Install.Package)
		}
	}

	sort.SliceStable(apps, func(i, j int) bool {
		ci, cj := catalog.CategoryFor(apps[i].Category), catalog.CategoryFor(apps[j].Category)
		if ci != cj {
			return catalog.CategoryRank(ci) < catalog.CategoryRank(cj)
		}
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})

	if err := writeJSON(*out, arcoFile{Apps: apps}); err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	pm, aur := 0, 0
	for _, a := range apps {
		if a.Install.Type == "aur" {
			aur++
		} else {
			pm++
		}
	}
	fmt.Printf("wrote %s: %d packages (%d pacman, %d aur)\n", *out, len(apps), pm, aur)
	return 0
}

// validateArco checks each package against the Arch package search and the AUR
// RPC, mutating apps when a package has moved from an official repository to
// the AUR. A network failure makes a package "unknown" (kept) rather than
// missing: a transient outage must not delete content.
func validateArco(apps []catalog.ThirdParty) (kept, missing, unknown []catalog.ThirdParty, moved int) {
	var official, aur []catalog.ThirdParty
	index := make(map[string]int, len(apps))
	for i, a := range apps {
		index[a.ID] = i
		if a.Install.Type == "aur" {
			aur = append(aur, a)
		} else {
			official = append(official, a)
		}
	}

	officialMissing := checkOfficial(official)
	// Packages leave the official repositories for the AUR all the time. A
	// method switch keeps the entry usable instead of dropping content over a
	// repository move.
	if officialMissing != nil {
		var candidates []catalog.ThirdParty
		for _, a := range official {
			if officialMissing[a.ID] {
				candidates = append(candidates, a)
			}
		}
		if inAUR := checkAUR(candidates); inAUR != nil {
			for _, c := range candidates {
				// checkAUR reports what is missing, so an absent id is a hit.
				if inAUR[c.ID] {
					continue
				}
				app := &apps[index[c.ID]]
				app.Install.Type = "aur"
				delete(officialMissing, c.ID)
				aur = append(aur, *app)
				moved++
			}
		}
	}

	aurMissing := checkAUR(aur)
	for _, a := range apps {
		table := officialMissing
		if a.Install.Type == "aur" {
			table = aurMissing
		}
		switch {
		case table == nil:
			unknown = append(unknown, a)
		case table[a.ID]:
			missing = append(missing, a)
		default:
			kept = append(kept, a)
		}
	}
	return kept, missing, unknown, moved
}

var arcoHTTP = &http.Client{Timeout: 120 * time.Second}

// arcoMirrors serve the Arch sync databases. The first one that answers wins;
// mixing mirrors would compare packages against different snapshots.
var arcoMirrors = []string{
	"https://geo.mirror.pkgbuild.com",
	"https://mirror.rackspace.com/archlinux",
	"https://archlinux.mirror.liteserver.nl",
}

// checkOfficial compares every package against the Arch sync databases in one
// pass. Asking the package search once per package looks simpler, but it rate
// limits under load and then reports existing packages as missing, which would
// quietly delete content. A nil map means no mirror answered.
func checkOfficial(apps []catalog.ThirdParty) map[string]bool {
	names, ok := officialPackages()
	if !ok {
		return nil
	}
	missing := map[string]bool{}
	for _, a := range apps {
		if !names[a.Install.Package] {
			missing[a.ID] = true
		}
	}
	return missing
}

// officialPackages returns every package in core, extra and multilib.
func officialPackages() (map[string]bool, bool) {
	for _, base := range arcoMirrors {
		names, ok := syncPackages(base)
		if ok {
			return names, true
		}
	}
	return nil, false
}

func syncPackages(base string) (map[string]bool, bool) {
	names := map[string]bool{}
	for _, repo := range []string{"core", "extra", "multilib"} {
		u := base + "/" + repo + "/os/x86_64/" + repo + ".db"
		resp, err := arcoHTTP.Get(u)
		if err != nil {
			return nil, false
		}
		ok := resp.StatusCode == http.StatusOK
		if ok {
			err = readDesc(resp.Body, names)
			ok = err == nil
		}
		resp.Body.Close()
		if !ok {
			return nil, false
		}
	}
	return names, true
}

// readDesc pulls the package name out of every desc entry in a sync database.
func readDesc(r io.Reader, into map[string]bool) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !strings.HasSuffix(h.Name, "/desc") {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		lines := strings.Split(string(b), "\n")
		for i, line := range lines {
			if line == "%NAME%" && i+1 < len(lines) {
				into[strings.TrimSpace(lines[i+1])] = true
				break
			}
		}
	}
}

// checkAUR uses the bulk RPC so a few hundred packages cost a handful of
// requests. A nil map means the service never answered.
func checkAUR(apps []catalog.ThirdParty) map[string]bool {
	missing := map[string]bool{}
	known := false
	const chunk = 100
	for start := 0; start < len(apps); start += chunk {
		end := start + chunk
		if end > len(apps) {
			end = len(apps)
		}
		names := make([]string, 0, end-start)
		byID := map[string]string{}
		for _, a := range apps[start:end] {
			names = append(names, a.Install.Package)
			byID[a.Install.Package] = a.ID
		}
		found, ok := aurInfo(names)
		if !ok {
			continue
		}
		known = true
		for _, name := range names {
			if !found[name] {
				missing[byID[name]] = true
			}
		}
	}
	if !known {
		return nil
	}
	return missing
}

func aurInfo(names []string) (map[string]bool, bool) {
	q := url.Values{}
	for _, n := range names {
		q.Add("arg[]", n)
	}
	resp, err := arcoHTTP.Get("https://aur.archlinux.org/rpc/v5/info?" + q.Encode())
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	var body struct {
		Results []struct {
			Name string `json:"Name"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, false
	}
	found := make(map[string]bool, len(body.Results))
	for _, r := range body.Results {
		found[r.Name] = true
	}
	return found, true
}

func readJSON(path string, into any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}
