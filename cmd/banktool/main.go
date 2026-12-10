// Command banktool maintains the content bank: it builds the manifest that
// makes a bank verifiable, checks that a bank directory is well formed, and
// imports Arch-only packages from the old catalog.
//
// It is a maintenance tool, not part of the init run. Keeping it out of the
// binary means the shipped program stays small and the import rules only matter
// to whoever cuts a bank release.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"init/internal/bank"
	"init/internal/catalog"
	"init/internal/preset"
	"init/internal/session"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "manifest":
		return manifestCmd(args[1:])
	case "pack":
		return packCmd(args[1:])
	case "lint":
		return lintCmd(args[1:])
	case "import-arco":
		return importArcoCmd(args[1:])
	case "help", "-h", "--help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "banktool: unknown command %q\n", args[0])
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `banktool - maintain the init content bank

Usage:
  banktool manifest -dir DIR [-name NAME] -version VERSION
  banktool pack -dir DIR -version VERSION [-out FILE]
  banktool lint -dir DIR
  banktool import-arco -registry PATH -categories PATH -out PATH [-validate]

manifest writes DIR/bank.json with a sha256 for every file in DIR. A release
tarball is built from the same directory, so the checksums describe exactly
what init downloads.

pack writes the manifest and then the release tarball in one step, so the two
can never disagree. The archive is reproducible: fixed entry metadata and a
sorted walk.

import-arco converts packages that only exist on Arch into arco.json. With
-validate each package is checked against the Arch repositories and the AUR;
packages that no longer exist are dropped.
`)
}

func manifestCmd(args []string) int {
	fs := flag.NewFlagSet("manifest", flag.ContinueOnError)
	dir := fs.String("dir", ".", "bank directory")
	name := fs.String("name", "official", "bank name")
	version := fs.String("version", "", "bank version, usually the release tag")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *version == "" {
		fmt.Fprintln(os.Stderr, "banktool: -version is required so a bank never changes under the same tag")
		return 2
	}
	man, err := bank.BuildManifest(*dir, *name, *version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	man.Counts = countEntries(*dir)
	if err := bank.WriteManifest(*dir, man); err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	fmt.Printf("bank.json: %d files, version %s\n", len(man.Files), man.Version)
	return 0
}

// countEntries reports how many catalog rows a bank carries, so a release note
// can say what changed.
func countEntries(dir string) map[string]int {
	counts := map[string]int{}
	if cat, err := catalog.Load(dir); err == nil {
		counts["native"] = len(cat.Native)
		counts["third_party"] = len(cat.ThirdParty)
		counts["arch_extra"] = len(cat.Extra)
	}
	if presets, err := preset.Load(dir); err == nil {
		counts["presets"] = len(presets)
	}
	if set, err := session.Load(dir); err == nil {
		counts["sessions"] = len(set.Sessions)
		counts["display_managers"] = len(set.Managers)
	}
	return counts
}

func lintCmd(args []string) int {
	fs := flag.NewFlagSet("lint", flag.ContinueOnError)
	dir := fs.String("dir", ".", "bank directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	problems := 0
	report := func(format string, a ...any) {
		problems++
		fmt.Printf("  "+format+"\n", a...)
	}

	if _, err := os.Stat(filepath.Join(*dir, "bank.json")); err != nil {
		report("bank.json missing; run banktool manifest")
	}
	if cat, err := catalog.Load(*dir); err != nil {
		report("catalog: %v", err)
	} else {
		fmt.Printf("catalog: %d native, %d third-party, %d arch-only\n",
			len(cat.Native), len(cat.ThirdParty), len(cat.Extra))
	}
	if presets, err := preset.Load(*dir); err != nil {
		report("presets: %v", err)
	} else {
		ids := map[string]bool{}
		for _, p := range presets {
			if ids[p.ID] {
				report("preset %s is defined twice", p.ID)
			}
			ids[p.ID] = true
		}
		fmt.Printf("presets: %d\n", len(presets))
	}
	if set, err := session.Load(*dir); err != nil {
		report("session: %v", err)
	} else {
		fmt.Printf("session: %d sessions, %d display managers\n", len(set.Sessions), len(set.Managers))
	}
	if problems > 0 {
		fmt.Printf("%d problem(s)\n", problems)
		return 1
	}
	fmt.Println("ok")
	return 0
}
