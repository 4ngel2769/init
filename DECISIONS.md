# DECISIONS.md

Answers to the design review for `init` and `os-configs` (twenty questions, then
six follow-ups), with the consequences each choice has on code and data. This
file is the contract; if a later change contradicts an entry here, update the
entry first.

Date: 2026-12-10

---

## A. Purpose and audience

### 1. Audience — personal tool that others may use

`init` is built for the author's machines first. It ships opinionated content
(specific dotfiles, a broad app list including OSINT and security tooling), but
anyone else can run it and skip or override everything.

**Consequence:** no account systems, no telemetry, no subscription-shaped
features. Opinionated defaults are allowed, forced paths are not.

### 2. Primary job — fresh install and re-provisioning, equally

Both are first-class. Every task must be safe to run twice.

**Consequence:** idempotency is an acceptance criterion, not a nicety. Each
install method needs an "already installed" check (binary present, package
present, file present) and the UI needs to show that state. A re-run on a
configured machine should be fast and mostly no-ops, not a second full install.

### 3. Offline — the bank is optional

The embedded catalog stays authoritative. Without network, `init` still
installs from its own data.

**Consequence:** three data layers with fixed precedence
(`~/.config/init/` > bank > embedded). A bank fetch failure is a warning, never
a dead end. Core entries must never depend on bank-only app ids.

### 4. Distros held to the container matrix

First-class: **Arch, Debian, Ubuntu, Fedora, Alpine**.
Best-effort: openSUSE, Void, derivatives, unknown families.

**Consequence:** the zypper and xbps paths stay in the code but carry no
guarantee and no container test. Family detection already maps
`manjaro`, `endeavouros`, `garuda`, `artix`, `cachyos` to `arch`, so Arch-based
distros inherit first-class treatment. CI matrix: `archlinux`, `debian`,
`ubuntu`, `fedora`, `alpine` containers running the CLI flow in dry-run plus a
non-destructive install of three small entries.

### 5. Interface — TUI and CLI are equal citizens

**Consequence:** every screen decision has a flag equivalent, and every flag has
a screen. New features land in both in the same change, not "TUI now, CLI
later". Shared rendering-free logic lives in packages, never in `view.go`.

---

## B. The two repositories

### 6. os-configs is a pure data bank

JSON and dotfile trees only. No shell logic, no second installer.

**Consequence:** `lib/*.sh`, `install.sh`, `tools/picker/` leave the bank. Its
content moves into the layout below, and its schemas are translated into
`init`'s types at import time so only one catalog format exists.

### 7. The bash flow becomes a shim immediately

`bootstrap.sh` keeps the existing curl URL working: it fetches the `init` binary
for the detected architecture and execs it. `install.sh` becomes a notice that
prints the new command.

**Consequence:** no dual maintenance. `setup.sh` remains an alias. Old flags
(`--auto`, `--dry-run`, `--skip-dotfiles`) map onto `init` flags where an
equivalent exists; where none exists, the shim says so instead of pretending.

### 8. Bank transport — tagged release tarball

One archive per bank version, plus a manifest.

**Consequence:** publishing a bank version means tagging and attaching
`bank-<version>.tar.gz` + `bank.json`. Fetching is one request, verification is
one checksum list, caching is one directory. No `git` dependency on the target.

The bank content lives in `bank/` inside the content repository and the release
archive is packed from inside that directory, so `bank.json` hashes content
only. Hashing a whole repository root would drag `.git`, docs and the retired
bash flow into the manifest, and `.git` changes on every commit.

### 9. Bank updates — pinned until changed

**Consequence:** the resolved bank ref is written into the run log, and an override lives in `~/.config/init/bank.json`. `--bank` adds a source for one run, configured banks stack, and no run silently refreshes content: the official bank stays at the ref the binary ships until the user pins another. An update is an explicit action that shows the version delta.

### 10. Official bank plus user banks

`os-configs` is the official bank. Users may add their own bank as an
additional layer with the same format and the same verification rules.

**Consequence:** bank identity is a first-class type (`name`, `ref`, `url`,
optional `trust`). Precedence within the bank layer is ordered: user banks
above the official bank, both below `~/.config/init/`. Two banks defining the
same app id with different install recipes is a hard conflict shown to the user,
never a silent override.

---

## C. Content

### 11. What "opinionated" means here

Opinions live in **content**, not in the flow: which dotfiles suit a desktop,
which apps are worth including (OSINT, security, hacking tooling that most
installers skip), how a shell prompt is themed. The workflow itself stays
neutral, skippable, and equally usable by someone with different taste.

**Consequence:** no forced path, no "recommended" wall, no gatekeeping on
choices. Opinion is expressed as defaults and as named bundles the user can
recognise and decline. Presets carry a short description saying who they are
for.

### 12. Arco catalog — imported, validated, and gated on Arch

Import all 613 entries, but only offer them when:

- the detected family is `arch` (including Arch-based derivatives), **and**
- the package has been validated to exist on Arch at import time.

On any other family, Arco-only apps are hidden from selection and the category
shows a warning-coloured notice: `N extra packages only available on
Arch-based distros`.

**Consequence:** new catalog capability in three places.
1. `ThirdParty.Distros` (or `Families`) — availability gate, checked with the
   same mechanism as `by_pm` overrides.
2. A per-app and per-category `note`, rendered in the warning colour, so the
   reason is visible rather than mysterious.
3. An import/validation step (in the bank's maintenance tooling, not in the
   binary) that checks each package against the Arch repositories and AUR and
   records the result. Unvalidated entries are not shipped.
The selection list dims unavailable entries instead of removing them silently,
so the user learns why they cannot pick them.

### 13. Presets — rebuilt for init

The os-configs preset shape (`categories -> app ids`) is the starting model, but
the preset set is rebuilt around `init`'s ten categories, its 71 third-party
apps and its shell flow. Platform and GPU filtering apply.

**Consequence:** presets carry `platform` (server/desktop/laptop), optional
`gpu` requirement, `categories`, `de_wm`/`dm` defaults and a `desc`. The old
eleven names are used as inspiration, not as a fixed list; presets are data, so
adding one is a bank change with no binary release.

### 14. Dotfiles — full bundles, ported, backed up

Port `dotfiles/` wholesale: `shared/{git,zsh}`, `shells/{zsh,bash,fish}/<profile>`
for oh-my-zsh, powerlevel10k, spaceship, bash-it, minimal, tide and bobthefish,
plus host/desktop profiles.

**Consequence:** a real `internal/dotfiles` package: walk a bundle, symlink into
`$HOME`, refuse to clobber untracked files, and take a timestamped backup to
`~/.local/state/init/backup/<timestamp>/` before touching anything. No
dependency on `stow`. Bundles are **layered**, not one bundle per machine
combination — see §23 for the selection rules. Deployment is offered but
skippable.

### 15. DE/WM and display manager — desktop and laptop only, opt-in

GNOME, KDE, Hyprland and i3, with gdm, sddm and lightdm. Never offered on
servers, never mandatory on desktops.

**Consequence:** a `session` data file in the bank, a screen that appears only
when the platform allows it, and an opt-in flag for the CLI. Session tasks are
ordered after package installation and before dotfiles, and are the most
distro-sensitive part of the run — hence the container matrix.

---

## D. Runtime

### 16. Preset grid first

Detection, then presets, with Custom one key away.

**Consequence:** the preset screen is the default landing screen; "Custom"
switches to the existing category/app picker with nothing lost. `--custom` jumps
straight there, `--preset <id>` skips the grid.

### 17. Failures — collect and continue

Finish the run, then summarise.

**Consequence:** the task engine keeps per-task results (`ok`, `failed`,
`skipped`, `already present`) and prints a grouped summary with the log path.
Failures no longer abort the run. Exit code reflects whether anything failed.
Only pre-flight problems (no package manager, no network for a required step)
stop early.

### 18. Privileges — one elevation at the start

A single sudo at review time, kept alive for the run.

**Consequence:** the engine checks elevation up front, refreshes the sudo
timestamp in the background for the duration, and reports a clear error if it
lapses mid-run. Rootless work (user binaries, `~/.local/bin`) still runs without
sudo. No per-task password prompts.

### 19. Rollback — backups for dotfiles and shell, nothing else

**Consequence:** timestamped backup covers dotfile targets, shell rc files and
any config file overwritten by a shell/prompt step. Package and binary installs
are not reversed; the summary says exactly what was added so a human can undo it
deliberately.

### 20. Release bar — unit tests, cross-builds, container matrix

`go test ./...`, `go vet ./...`, Linux amd64/arm64 builds, and the flow run in
Arch/Debian/Ubuntu/Fedora/Alpine containers.

**Consequence:** CI grows a container job per family. Release tagging is blocked
until it is green. Manual smoke on a real machine is encouraged but not a gate.

---

## Derived constraints

1. **One executor.** Only `init` runs code. The bank is data. Any bank artifact
   that would need shell logic is a design error.
2. **One catalog schema.** Bank entries are translated into `internal/catalog`
   types at load time; no parallel format survives.
3. **Two banks maximum by default.** Official plus optional user bank, ordered,
   with loud conflicts.
4. **Availability is explicit.** Every app can declare which families it exists
   on, and unavailable entries are dimmed with a reason, never silently missing.
5. **Idempotency everywhere.** Each task answers "already done?" before running.
6. **Opinions are labels, not gates.** Presets and dotfiles are bundles the user
   chooses; the flow never forces them.

## E. Settled supplementary decisions

### 21. Machine profiles — drop the index, save what detection found

`index.yaml` is not ported. Detection already resolves distro, family, platform
and GPU; `init` writes those plus the last chosen preset, session and shell to
`~/.config/init/profile.json` and offers to reuse them on the next run.

**Consequence:** nothing hand-maintained to rot. Two machines are described by
their own files rather than by a central list someone must remember to update.
If fleet documentation is ever wanted, it belongs in the bank as optional data,
not in the runtime path.

### 22. Bank authenticity — checksums now, signing when third parties exist

Hashes in `bank.json` prove the tarball was not corrupted or swapped in transit.
They do not prove who published it.

**Consequence:** acceptable while the official bank is the only bank and its
output is whatever you published. Signing becomes required before a bank other
than your own is trusted by default; until then, a user bank is trusted by the
act of the user adding it, and the run log records which bank each entry came
from.

### 23. Dotfile bundles — layered, chosen by platform and session

Not one bundle per machine combination. A run composes layers, later ones
winning on conflict:

| Order | Layer | Example content |
|---|---|---|
| 1 | `shared/` | git config, common shell rc fragments |
| 2 | `shells/<shell>/<profile>` | oh-my-zsh, p10k, spaceship, bash-it, tide |
| 3 | `session/<de-wm>` | hyprland, gnome, kde, i3 — the bulk of a desktop config |
| 4 | `platform/<desktop-laptop>` | small deltas: battery indicator, touchpad gestures, lid behaviour |
| 5 | `host/<name>` | optional, only for a specific machine |

Selection rules:
- Existing session detected via `XDG_CURRENT_DESKTOP` (fallback: installed
  session packages and the display manager in use). The matching session layer
  is offered first, so staying put is the easy path.
- If the user is installing a new DE/WM, the layer follows the new one, and any
  existing config directories it would touch are backed up before deploy.
- The platform layer is chosen by detected form factor, not guessed: desktop and
  laptop variants differ only in these small deltas, which is why they are a
  separate layer instead of duplicated bundles.

**Consequence:** each bundle carries a manifest declaring what it applies to
(`session`, `platform`, optional `distro_family`). The deployer resolves the
stack per run, records the resolved order, and skips layers that do not apply.
Adding a new combination means adding a small platform or session layer, not a
new full bundle.

### 24. Log retention — last ten runs

`~/.local/state/init/logs/`, pruned to the ten newest runs on each start.

**Consequence:** bounded disk use with enough history to compare a good run
against a bad one. Pruning is best-effort and never fails the run.

### 25. Preset grid — dimmed with a reason

Unavailable presets stay visible, dimmed, with the blocking reason ("needs a
desktop", "needs a discrete GPU"). Same rule as unavailable apps in §12.

**Consequence:** one consistent rule across both selection screens: nothing is
hidden, everything explains itself.

### 26. Build order — bank client first

Prove the contract against real data before any content moves.

**Consequence:** `internal/bank` lands while os-configs is still in its current
shape, reading the existing JSON through a generated manifest. The scaffolding
milestone then reorganises the repo to fit a contract that is already exercised.

## Milestones

| # | Milestone | Deliverable |
|---|---|---|
| M1 | Bank client | `internal/bank`: manifest fetch, sha256 verify, cache, precedence, pinning, conflict reporting — proven against current os-configs content |
| M2 | Bank scaffolding | os-configs reorganised to a `bank/` content root (`bank.json` + `presets/` + `catalog/` + `session/` + `dotfiles/`); bash flow reduced to the shim |
| M3 | Presets | preset model, platform/GPU filtering, grid screen with dimmed-unavailable behaviour, `--preset`/`--custom` |
| M4 | Dotfiles | layered resolution, backup + symlink deploy, session detection |
| M5 | Session | DE/WM + display manager screen and tasks |
| M6 | Arco | import + validation tooling, `Distros` gate, warning-coloured notices |
| M7 | Engine | collect-and-continue failures, single elevation with keepalive, `profile.json`, log retention, summary |
| M8 | Verification | container matrix per family, tag gate |
