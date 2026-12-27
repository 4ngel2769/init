// Command init prepares a Linux machine after installation.
//
// It detects the distribution, offers a short list of first-party packages and
// third-party tools, then runs the installs with a live task list. It has two
// presentations: a framed TUI and a minimal inline CLI.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"sort"

	tea "github.com/charmbracelet/bubbletea"
	zone "github.com/lrstanley/bubblezone"

	"init/internal/app"
	"init/internal/catalog"
	"init/internal/config"
	"init/internal/detect"
	"init/internal/theme"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.1.0-dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { usage(fs.Output()) }

	var (
		cliMode     = fs.Bool("cli", false, "use the minimal inline interface")
		miniMode    = fs.Bool("mini", false, "use the minimal inline interface (alias for --cli)")
		tuiMode     = fs.Bool("tui", false, "use the framed full-screen interface")
		noBank      = fs.Bool("no-bank", false, "ignore content banks and use the embedded data only")
		dryRun      = fs.Bool("dry-run", false, "print commands instead of running them")
		themeFlag   = fs.String("theme", "", "force the palette: dark or light")
		configPath  = fs.String("config", "", "configuration file (default ~/.config/init/config.json)")
		presetID    = fs.String("preset", "", "start with a preset (skip the preset screen)")
		showVersion = fs.Bool("version", false, "print the version and exit")
		listOnly    = fs.Bool("list", false, "print the catalogs and exit")
		detectOnly  = fs.Bool("detect", false, "print detected system information and exit")
	)
	var bankDirs stringList
	fs.Var(&bankDirs, "bank", "additional content bank directory (repeatable, later wins)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		for _, arg := range fs.Args() {
			switch arg {
			case "mini", "cli":
				*cliMode = true
			default:
				fmt.Fprintf(os.Stderr, "init: unexpected argument %q\n", arg)
				return 2
			}
		}
	}
	if *miniMode {
		*cliMode = true
	}
	if *showVersion {
		fmt.Printf("init %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return 0
	}
	if *detectOnly {
		info := detect.Detect()
		fmt.Printf("distro   %s (%s)\n", info.Distro.Pretty(), info.Distro.ID)
		fmt.Printf("family   %s\n", info.Distro.Family)
		fmt.Printf("package  %s (%s)\n", info.PM.Name, info.PM.ID)
		fmt.Printf("platform %s\n", info.Platform)
		return 0
	}
	if *cliMode && *tuiMode {
		fmt.Fprintln(os.Stderr, "init: --cli/--mini and --tui cannot be combined")
		return 2
	}
	if *themeFlag != "" && *themeFlag != "dark" && *themeFlag != "light" && *themeFlag != "auto" {
		fmt.Fprintf(os.Stderr, "init: unknown theme %q (want dark, light or auto)\n", *themeFlag)
		return 2
	}

	path := *configPath
	if path == "" {
		path = config.Path()
	}
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init: reading %s: %v\n", path, err)
		return 1
	}
	if *themeFlag != "" {
		cfg.Theme = *themeFlag
	}
	switch {
	case *cliMode:
		cfg.Mode = "cli"
	case *tuiMode:
		cfg.Mode = "tui"
	case cfg.Mode == "auto":
		cfg.Mode = defaultMode()
	}

	// Content comes from the bank chain, then the user's directory, then the
	// embedded data. A bank that cannot be fetched is a warning, not a stop.
	res, content := loadContent(cfg, bankDirs, *noBank, *presetID)

	cat, err := catalog.Load(catalogDirs(res)...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init: loading catalogs: %v\n", err)
		return 1
	}
	if *listOnly {
		printCatalog(cat)
		return 0
	}

	if os.Getenv("NO_COLOR") != "" {
		theme.DisableColor()
	}

	// In the inline interface stderr is visible, so warnings and bank conflicts
	// are printed before the run. The framed interface shows them on the preset
	// screen instead of scrolling past.
	if cfg.Minimal() {
		printContentWarnings(content)
	}

	model := app.New(cfg, cat, *dryRun, version)
	model.SetContent(content)
	defer model.Close()

	zone.NewGlobal()
	opts := []tea.ProgramOption{tea.WithMouseCellMotion()}
	if !cfg.Minimal() {
		opts = append(opts, tea.WithAltScreen())
	}
	if _, err := tea.NewProgram(model, opts...).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "init: %v\n", err)
		return 1
	}
	return model.ExitCode()
}

// defaultMode picks the framed interface on a terminal and the minimal one when
// output is redirected.
func defaultMode() string {
	info, err := os.Stdout.Stat()
	if err != nil {
		return "cli"
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return "cli"
	}
	if os.Getenv("TERM") == "dumb" {
		return "cli"
	}
	return "tui"
}

func usage(w interface{ Write([]byte) (int, error) }) {
	fmt.Fprint(w, `init - set up a Linux machine after installation

Usage:
  init [flags]
  init mini

Flags:
  --cli            minimal inline interface
  --mini           minimal inline interface (same as --cli)
  --tui            framed full-screen interface
  --dry-run        print commands instead of running them
  --theme MODE     dark, light or auto
  --config PATH    configuration file
  --preset ID      start from a preset instead of the preset grid
  --bank DIR       add a content bank directory (repeatable)
  --no-bank        ignore content banks, use embedded data only
  --list           print the catalogs and exit
  --detect         print detected distro, package manager and platform, then exit
  --version        print the version and exit
  -h, --help       show this help

Configuration lives in ~/.config/init/config.json. Extra catalog entries are
read from ~/.config/init/catalog/{native,thirdparty,repos}.json.
`)
}

func printCatalog(cat catalog.Catalog) {
	fmt.Printf("native (%d)\n", len(cat.Native))
	for _, a := range cat.Native {
		keys := make([]string, 0, len(a.Packages))
		for k := range a.Packages {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		pm := make([]string, 0, len(keys))
		for _, k := range keys {
			if p := a.Packages[k]; p != "" {
				pm = append(pm, k+"="+p)
			}
		}
		fmt.Printf("  %-18s %-28s %v\n", a.ID, a.Name, pm)
	}
	fmt.Printf("third-party (%d)\n", len(cat.ThirdParty))
	for _, a := range cat.ThirdParty {
		fmt.Printf("  %-18s %-28s %s\n", a.ID, a.Name, a.URL)
	}
	fmt.Printf("repositories (%d)\n", len(cat.Repos))
	for _, id := range detectSortedRepos(cat) {
		r := cat.Repos[id]
		fmt.Printf("  %-20s %v\n", id, r.Families)
	}
}

func detectSortedRepos(cat catalog.Catalog) []string {
	ids := make([]string, 0, len(cat.Repos))
	for id := range cat.Repos {
		ids = append(ids, id)
	}
	for i := 1; i < len(ids); i++ {
		for j := i; j > 0 && ids[j] < ids[j-1]; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
	return ids
}
