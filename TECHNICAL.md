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
5. Preset grid (or Custom), then an optional desktop session and display manager
6. Dependency check, with an offer to install anything missing
7. Optional shell setup: install fish, zsh, bash or PowerShell, add
   oh-my-zsh or oh-my-posh with a preset theme, and set the default shell
8. First-party software
9. Third-party software
10. Review
11. Install and completion

A preset only preselects. Every choice it makes stays visible and editable on
the screens that follow. Presets that do not apply to this machine stay in the
grid, dimmed, with the reason under the name.

System changes are collected into an ordered task list: dependencies first, then
the optional shell, prompt framework, theme and default-shell change, then
repositories, the package index refresh, the grouped native install, then the
desktop session and display manager, then dotfiles, and finally one task per
third-party app so a failure stays isolated. A failed task does not stop the
run: failures are collected, the rest continues, and the completion screen
groups them with the log path. The process exit code is non-zero when anything
failed. Before each command, user-level bin directories (`~/.local/bin`,
`~/.cargo/bin`, nvm's node bin directories and similar) are put back at the
front of `PATH`, so a tool installed by an earlier task is found by later ones.
Command output is captured into the log and the task list as plain lines;
escape sequences and carriage returns never reach the terminal.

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
| `←` `→` | Choose a prompt framework or theme |
| `Enter` | Choose a shell theme or framework |
| `c` | Continue |
| `?` | Show or hide the category legend |
| `r` | Retry failed installs |
| `s` | Skip the failed task and continue |
| `m` | Add more software from the completion screen |
| `q` | Quit |
| `Ctrl+C` | Quit |

On the preset grid, `←` `→` `↑` `↓` move between presets, `Enter` applies one and
`c` opens the full custom flow. On the session screen, `d` cycles the display
manager.

Mouse clicks activate buttons and rows; the wheel scrolls lists.

Lists show at most 15 rows. When there are more, the last three rows fade and
the selector stays five rows above the bottom edge while scrolling. `✔` marks a
finished task, `○` a pending one, and a spinner the running one. The selected
row is drawn inverted: the highlight colour becomes the background and the
canvas becomes the text, so it stays readable at a glance.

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
  "install_dir": "~/.local/bin",
  "banks": [
    { "name": "work", "url": "https://example.com/bank.tar.gz", "ref": "bank-2026.1.0" }
  ]
}
```

- `mode`: `auto`, `tui` or `cli`.
- `theme`: `auto`, `dark` or `light`.
- `picker.brackets`: `false` draws no brackets. `open`, `close` and `separator`
  customize the horizontal picker (`/`, `-`, `|`, `//`, Unicode brackets). A
  separator without spaces is normalized to `" <separator> "`.
- `list.max_visible`: capped at 15.
- `install_dir`: default destination for third-party binaries.
- `banks`: extra content banks, lowest precedence first. `dir` points at a
  checkout, `url` at a release tarball; `sha256` pins the tarball when set.
  `--bank DIR` adds one for a single run.

`auto` chooses the TUI on a terminal and the CLI when stdout is redirected or
`TERM=dumb`. Set `NO_COLOR=1` for plain text.

A malformed config is reported and `init` exits instead of silently using
defaults.

## Content bank

`init` works without a bank. A bank is an overlay: `bank.json` at its root lists
every file with a sha256, and `init` verifies those checksums before using
anything. Content is merged in a fixed order, lowest to highest precedence:

```text
embedded  <  official bank  <  user banks  <  ~/.config/init/
```

The official bank is pinned. Its ref comes from the binary, so content changes
only when `init` is upgraded. An override in `~/.config/init/bank.json`, or a
bank entry in the config, keeps a machine on another ref. A bank that cannot be
fetched is a warning and the rest still loads. Offline, a cached copy is used.

```text
bank.json
catalog/{native,thirdparty,arco,repos,shells}.json
presets/*.json
session/session.json
dotfiles/{shared,shell/<shell>/<prompt>,session/<de>,platform/<kind>,extra/<name>}
```

When two banks define the same app with different install recipes, the result is
reported as a conflict: the higher bank wins and the clash is printed. The
`bank.json` checksums are the authenticity check for now. There is no signing
yet.

`banktool` maintains a bank. `banktool manifest -dir DIR -version REF` writes the
manifest, `banktool lint -dir DIR` validates the content, and
`banktool import-arco` imports Arch-only packages from the old Arch catalog
after checking them against the Arch repositories and the AUR.

## Presets, sessions and dotfiles

A preset (`presets/*.json`) is data: catalog ids, shell, prompt, theme, session
and extra dotfile bundles, with optional `families` and `platforms` gates. It
only preselects. Every choice stays editable afterwards.

Session data (`session/session.json`, or the older `de-wm.json` plus
`display-managers.json`) names the package per distro, family or package
manager. Lookup tries the distro, then its family, then the package manager.
Sessions are offered on desktop and laptop machines only.

Dotfiles are layered and later layers win:

```text
shared -> shell -> prompt -> session -> platform -> extra
```

Each file is backed up to a timestamped directory under
`~/.local/state/init/backup/` and symlinked into the home directory. A link that
already points at the source is left alone, so re-running is a no-op.

## Catalogs

The built-in lists live in `internal/catalog/data/` and are compiled into the
binary:

- `native.json`: packages from the distribution's own repositories.
- `thirdparty.json`: upstream installers, GitHub releases, AppImages, distro
  packages and AUR.
- `repos.json`: repositories a native package may need first.
- `shells.json`: shells and prompt frameworks for the optional shell step.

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
`comms`, `dev`, `ai`, `editor`, `media`, `gaming`, `security`, `osint` and
`util`. An empty or unknown value falls back to `util`.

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
| `script` | `url` | Downloads the script to a temp file, reads its shebang and runs it with that interpreter (`sh`, `bash` or `zsh`), with optional `args`, e.g. `["-y"]`. A failed download fails the task instead of being hidden by a pipe. |
| `binary` | `url`, `binary` | Downloads a single executable. |
| `appimage` | `url`, `binary` | Downloads an AppImage, installs it under `binary`, and makes it executable. |
| `package` | `url`, optional `binary`, `format` | Downloads a package file. `.deb` uses apt, `.rpm` uses dnf or zypper, `.apk` uses apk; archives are extracted and a standalone file is installed as a binary. |
| `command` | `commands` | Runs shell lines as-is, for `npm`, `pip`, `go install` and similar upstream instructions. |
| `aur` | `package` | Installs with `yay` or `paru` on Arch only. |
| `git` | `repo` or `url`, `binary`, optional `build` | Clones, runs the `build` commands in the clone, then installs `binary`. |

`binary`, `appimage` and `package` accept `url`, or `url_amd64` and `url_arm64`
for downloads whose names differ by architecture. `package` also accepts
`format` (`deb`, `rpm`, `apk`, `appimage`, `archive`, `binary`) when the URL has
no useful extension.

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

### Shell entries

`shells.json` feeds the optional shell step. A shell is installed from the
distribution package when one exists, otherwise from its installer script.

```json
{
  "shells": [
    {
      "id": "fish",
      "name": "fish",
      "desc": "friendly interactive shell",
      "packages": { "dnf": "fish", "apt": "fish", "pacman": "fish" },
      "command": "fish"
    },
    {
      "id": "pwsh",
      "name": "PowerShell",
      "command": "pwsh",
      "packages": { "dnf": "powershell", "apt": "powershell" },
      "script": "https://aka.ms/install-powershell.sh"
    }
  ],
  "prompts": [
    {
      "id": "oh-my-zsh",
      "name": "oh-my-zsh",
      "shell": "zsh",
      "script": "https://raw.githubusercontent.com/ohmyzsh/ohmyzsh/master/tools/install.sh",
      "args": ["--unattended"],
      "themes": ["robbyrussell", "agnoster"],
      "theme_file": "~/.zshrc",
      "theme_key": "ZSH_THEME"
    }
  ]
}
```

`command` is the binary used for the default-shell change; it defaults to the
id. `script` is the fallback installer. For a prompt, `shell` is a required
shell id or `any`. A prompt may use `commands` instead of `script`: each line
runs in order, so it can be idempotent (oh-my-zsh clones or updates its folder
and only seeds `.zshrc` when it is missing). `theme_url` downloads a theme file
(`{{theme}}` is replaced) for frameworks such as oh-my-posh, while `theme_file`
and `theme_key` edit a shell rc file for name-based themes.

Upstream installers are fetched first and run with the shell their shebang
names, falling back to `sh` and then `bash`. Piping every script into one shell
breaks scripts that reject that shell, such as starship refusing a non-POSIX
bash, and turns a failed download into an empty script.

## Project layout

```text
cmd/init/            entry point and flags
cmd/banktool/        bank maintenance: manifest, lint, Arco import
internal/app/        screen state machine, keys, mouse, views, tasks
internal/bank/       manifest verification, download, cache, precedence, conflicts
internal/catalog/    embedded JSON catalogs, loading, validation
internal/config/     config file, profile, bank pin, state paths
internal/detect/     os-release, package manager and dependency detection
internal/dotfiles/   layered dotfile deployment with backup
internal/installer/  package manager, release, script, AUR, flatpak and git installs
internal/preset/     preset schema, embedded presets, matching
internal/session/    desktop environments, window managers, display managers
internal/theme/      palette and light/dark contrast handling
internal/ui/         boxes, lists, picker, hints and task widgets
scripts/             release gate and the per-family container matrix
```

Run logs are written to `~/.local/state/init/logs/`; the last ten runs are kept.

## Safety behavior

- `--dry-run` prints every command without executing it.
- `sudo` is authenticated once before the task list starts, is kept alive for the run, and only wraps commands that need system access.
- Archive extraction rejects entries that escape the destination directory.
- A failed task does not stop the run: failures are collected, the remaining tasks continue, `r` retries the failed ones and `s` skips the current one. The exit code is non-zero if anything failed.
- Existing dotfiles, shell rc files and configs are moved to a timestamped backup before being replaced; package and binary installs are not rolled back.
- Local `.deb`, `.rpm` and `.apk` files are installed only with their matching package manager; the run fails clearly otherwise.
- Changing the default shell uses `chsh` after adding the shell to `/etc/shells`, and only runs when a shell was selected.
- `NO_COLOR` and redirected output degrade cleanly to plain text.

## Development

```sh
go test ./...
go vet ./...
scripts/release-check.sh          # checks plus linux/amd64, linux/arm64 and windows builds
scripts/release-check.sh --full   # adds the container matrix (docker or podman)
```

The container matrix runs the real binary in Arch, Debian, Ubuntu, Fedora and Alpine images and checks that detection agrees with each image. Tagging waits for it to be green; `scripts/release-check.sh --tag NAME` refuses a dirty tree or a failed check.

Tests cover os-release parsing, family mapping, scroll math, markup, palette
contrast, catalog loading/validation and the Arch-only gate, release asset
matching, archive extraction and path traversal protection, bank resolution
(checksum mismatch, cache fallback, pinning, conflicts), preset matching,
session package precedence and layered dotfile deployment.
