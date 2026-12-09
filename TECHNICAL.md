# Technical documentation

This is the reference for building, configuring and extending `init`. For the
short overview, see [README.md](README.md).

## Requirements

- Linux (x86_64 or arm64)
- `curl` or `wget`, plus `tar` and `unzip` for archive installs
- `git` for source installs
- A supported package manager: `dnf`, `apt`, `pacman`, `zypper`, `apk` or `xbps`
- `sudo` for system packages (not needed for `~/.local/bin` installs)
- AUR installs require `yay` or `paru`

No runtime dependencies: the release is a static binary and the catalogs are
embedded.

## Build

```sh
go build -o init ./cmd/init
```

Cross-compile a static release:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o init-linux-amd64 ./cmd/init
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o init-linux-arm64 ./cmd/init
```

Set the version at build time:

```sh
go build -ldflags "-X main.version=1.0.0" -o init ./cmd/init
```

## Flow

1. Welcome
2. Machine kind: server, desktop or laptop
3. Distribution and package manager detection
4. Confirmation, or a manual distribution/package-manager picker
5. Dependency check, with an offer to install anything missing
6. First-party software
7. Third-party software
8. Review
9. Install and completion

System changes are collected into an ordered task list: dependencies first, then
repositories, then the package index refresh, then the grouped native install,
and finally one task per third-party app so a failure stays isolated.

## Keys

| Key | Action |
| --- | --- |
| `↑` `↓`, `j` `k` | Move in a list |
| `PgUp` `PgDn`, `Home` `End` | Jump in a list |
| `Space` | Select or deselect the focused row |
| `←` `→`, `h` `l` | Move between picker options or buttons |
| `Tab` / `Shift+Tab` | Move focus between list, back and continue |
| `Enter` | Confirm, continue, or activate the focused button |
| `y` / `n` | Answer a yes/no prompt directly |
| `b` | Go back |
| `c` | Continue |
| `?` | Show or hide the category legend |
| `r` | Retry a failed install |
| `s` | Skip the failed task and continue |
| `m` | Add more software from the completion screen |
| `q` | Quit |
| `Ctrl+C` | Quit |

Mouse clicks activate buttons and rows; the wheel scrolls lists.

Lists show at most 15 rows. When there are more, the last three rows fade and
the selector stays five rows above the bottom edge while scrolling. `✔` marks a
finished task, `○` a pending one, and a spinner the running one. The selected
row is drawn inverted — the highlight colour becomes the background and the
canvas becomes the text — so it stays readable at a glance.

Apps are grouped under a category header and every app name takes its category
colour, so a colour always means the same thing. The software lists give every
app name a fixed 12-cell column: shorter names are padded and longer names
scroll horizontally with a soft fade at both edges, keeping every `-` that
introduces a description or source on the same vertical line. Category headers
are not selectable; `↑`/`↓`, `PgUp`/`PgDn` and `Home`/`End` step over them.
Press `?` to open the legend and `?` or `Esc` to close it.

Titles, controls and the footer are centred; list rows stay flush left so the
fixed columns line up. The completion screen reports how many apps were
installed, notes any skipped tasks, shows the log path, and offers to add more
software or quit.

Only three animations are used: the blinking cursor, task spinners and a linear
progress bar.

## Configuration

The default file is `~/.config/init/config.json`. Missing values fall back to
the defaults. See [`examples/config.json`](examples/config.json).

```json
{
  "mode": "auto",
  "theme": "auto",
  "picker": {
    "brackets": true,
    "open": "[",
    "close": "]",
    "separator": " / "
  },
  "list": {
    "max_visible": 15,
    "fade": true
  },
  "install_dir": "~/.local/bin"
}
```

- `mode`: `auto`, `tui` or `cli`.
- `theme`: `auto`, `dark` or `light`.
- `picker.brackets`: `false` draws no brackets. `open`, `close` and `separator`
  customize the horizontal picker (`/`, `-`, `|`, `//`, Unicode brackets). A
  separator without spaces is normalized to `" <separator> "`.
- `list.max_visible`: capped at 15.
- `install_dir`: default destination for third-party binaries.

`auto` chooses the TUI on a terminal and the CLI when stdout is redirected or
`TERM=dumb`. Set `NO_COLOR=1` for plain text.

A malformed config is reported and `init` exits instead of silently using
defaults.

## Catalogs

The built-in lists live in `internal/catalog/data/` and are compiled into the
binary:

- `native.json` — packages from the distribution's own repositories.
- `thirdparty.json` — upstream installers, GitHub releases, AppImages and AUR.
- `repos.json` — repositories a native package may need first.

To extend a catalog without rebuilding, copy a file to
`~/.config/init/catalog/` with the same name. Entries are appended after the
built-in ones. Invalid entries, duplicate IDs and malformed files are reported
at startup.

### Native entries

```json
{
  "apps": [
    {
      "id": "vlc",
      "name": "vlc",
      "desc": "media player",
      "category": "media",
      "packages": {
        "dnf": "vlc",
        "apt": "vlc",
        "pacman": "vlc",
        "zypper": "vlc",
        "apk": "vlc"
      },
      "repos": ["rpmfusion-free", "packman"]
    }
  ]
}
```

Only the package managers present in `packages` are offered. A missing entry
means the app cannot be installed with that manager. `repos` is optional and is
filtered by distribution family, so `rpmfusion-free` only applies to Fedora,
`packman` to openSUSE and `arch-multilib` to Arch. Packages without a `repos`
entry install directly.

`category` groups the entry and chooses its colour. The values are `web`,
`comms`, `dev`, `media`, `gaming`, `security` and `util`. An empty or unknown
value falls back to `util`.

### Repository entries

```json
{
  "repos": [
    {
      "id": "packman",
      "name": "Packman",
      "families": ["suse"],
      "check": "zypper lr 2>/dev/null | grep -q packman",
      "commands": [
        "zypper ar -cfp 90 https://ftp.gwdg.de/pub/linux/misc/packman/suse/openSUSE_Tumbleweed/ packman",
        "zypper --gpg-auto-import-keys refresh"
      ]
    }
  ]
}
```

`check` exits 0 when the repository already exists; commands are skipped then.
An empty `families` list applies everywhere.

> The built-in `packman` URL targets openSUSE **Tumbleweed**. For Leap, override
> the entry in `~/.config/init/catalog/repos.json` with the matching repository
> URL.

### Third-party entries

Pick one install method; `by_pm` can override it for specific managers.

```json
{
  "apps": [
    {
      "id": "lazygit",
      "name": "lazygit",
      "desc": "terminal git ui",
      "category": "dev",
      "url": "https://github.com/jesseduffield/lazygit",
      "install": {
        "type": "release",
        "repo": "jesseduffield/lazygit",
        "asset_amd64": "Linux_x86_64.tar.gz",
        "asset_arm64": "Linux_arm64.tar.gz",
        "binary": "lazygit",
        "dest": "~/.local/bin"
      }
    }
  ]
}
```

Supported `type` values:

| Type | Required fields | Behavior |
| --- | --- | --- |
| `release` | `repo`, an asset pattern, `binary` | Resolves the latest GitHub release, downloads the matching asset, extracts `.tar.gz`, `.tgz`, `.zip`, `.tar.bz2`/`.tbz` when needed, and installs `binary`. |
| `script` | `url` | Runs `curl -fsSL URL \| sh` (or `wget`) with optional `args`, e.g. `["-y"]`. |
| `binary` | `url`, `binary` | Downloads a single executable. |
| `appimage` | `url`, `binary` | Downloads an AppImage, installs it under `binary`, and makes it executable. |
| `aur` | `package` | Installs with `yay` or `paru` on Arch only. |
| `git` | `repo` or `url`, `binary`, optional `build` | Clones, runs the `build` commands in the clone, then installs `binary`. |

Release assets can use one `asset` pattern with `{{arch}}` (replaced by
`amd64`/`arm64`), or separate `asset_amd64` and `asset_arm64` fields. Matching
is case-insensitive and picks the first asset whose name contains the pattern.
`dest` defaults to `~/.local/bin`.

A per-manager override is useful when the best method differs by distribution:

```json
{
  "id": "downgrade",
  "name": "downgrade",
  "desc": "pacman package downgrader",
  "category": "util",
  "url": "https://github.com/archlinux/downgrade",
  "by_pm": {
    "pacman": {
      "type": "aur",
      "package": "downgrade",
      "binary": "downgrade"
    }
  }
}
```

## Project layout

```text
cmd/init/            entry point and flags
internal/app/        screen state machine, keys, mouse, views, tasks
internal/catalog/    embedded JSON catalogs, loading, validation
internal/config/     config file
internal/detect/     os-release, package manager and dependency detection
internal/installer/  package manager, release, script, AUR and git installs
internal/theme/      palette and light/dark contrast handling
internal/ui/         boxes, lists, picker, hints and task widgets
```

The install log is written to `~/.local/state/init/init.log`.

## Safety behavior

- `--dry-run` prints every command without executing it.
- `sudo` is authenticated once before the task list starts and only wraps
  commands that need system access.
- Archive extraction rejects entries that escape the destination directory.
- A failed task stops the run; `r` retries that task without repeating earlier
  successes, and `s` skips it and continues with the remaining tasks.
- `NO_COLOR` and redirected output degrade cleanly to plain text.

## Development

```sh
go test ./...
go vet ./...
```

Tests cover os-release parsing, family mapping, scroll math, markup, palette
contrast, catalog loading/validation, release asset matching, archive
extraction and path traversal protection.
