<div align="center">

# init

**Set up a fresh Linux machine without the busywork.**

Detects your distribution and package manager, starts from a preset (or a fully custom selection), optionally sets up your shell and prompt, desktop session and dotfiles, and installs the selection with a live task list. A framed TUI for terminals and a minimal inline CLI for scripts.

[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go)](https://go.dev/)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20arm64-FCC624?style=for-the-badge&logo=linux&logoColor=black)](https://kernel.org/)
[![Bubble Tea](https://img.shields.io/badge/Bubble%20Tea-TUI-FF75B7?style=for-the-badge)](https://github.com/charmbracelet/bubbletea)

[Quick start](#quick-start) · [Usage](#usage) · [Technical documentation](TECHNICAL.md)

</div>

---

## Contents

- [Why init?](#why-init)
- [Features](#features)
- [Quick start](#quick-start)
- [Usage](#usage)
- [Documentation](#documentation)

---

## Why init?

A fresh Linux install is a good moment to set up the machine, not to hunt through wikis for package names. `init` turns that into one short pass:

| Detect, don't guess | One list, every source | Safe to try | Easy to extend |
| :--- | :--- | :--- | :--- |
| Reads `os-release` and finds the real package manager, with a manual fallback when detection fails. | First-party packages, GitHub releases, install scripts, AppImages and AUR tools live in the same review list. | `--dry-run` prints every command first; archives are checked against path traversal and installs are logged. | Catalogs are embedded JSON. Add an app without touching Go, or drop an override in `~/.config/init/catalog/`. |

---

## Features

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>Two interfaces</strong><br />
      A framed full-screen TUI for a normal terminal and a minimal inline CLI for scripts, pipes and remote sessions.
    </td>
    <td width="50%" valign="top">
      <strong>Honest detection</strong><br />
      Distribution, family and package manager detection, a confirmation step, and a manual picker when nothing matches.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Useful catalogs</strong><br />
      Native packages mapped per package manager, plus third-party apps installed from their upstream release, installer or distro package. Categories cover development, AI, editors, media, gaming, security, OSINT and more; press <code>?</code> for the legend. Names share a fixed 12-cell column, scrolling with soft fades when they overflow.
    </td>
    <td width="50%" valign="top">
      <strong>Live install view</strong><br />
      Dependencies, shell setup, repositories, package refreshes, session, dotfiles and app installs run in order, with a spinner, per-task status, and retry or skip when something fails. The optional shell step installs fish, zsh, bash or PowerShell, adds a prompt framework and theme, and sets the default. The completion screen summarises what was installed and lets you add more before quitting.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Presets, not a workflow</strong><br />
      A preset grid right after detection preselects apps, shell, prompt, session and dotfiles. Presets that do not fit this machine stay visible but dimmed with the reason. Custom is one key away, and nothing a preset chooses is locked.
    </td>
    <td width="50%" valign="top">
      <strong>Content you can change</strong><br />
      Catalogs, presets, session data and dotfiles can come from a content bank (a checksummed tarball) instead of the binary. The official bank is pinned per machine, user banks stack on top, and a bank that cannot be fetched is a warning, never a dead end. It all works offline from the embedded copy.
    </td>
  </tr>
</table>

---

## Quick start

Requires Linux and Go 1.27 or newer.

```sh
# from this repository
go build -o init ./cmd/init
./init
```

Prefer a minimal interface?

```sh
./init --cli
# or the shorter alias
./init mini
```

See the full flow, keybindings and catalog format in [TECHNICAL.md](TECHNICAL.md).

---

## Usage

| Flag | What it does |
| --- | --- |
| `--cli` | Use the minimal inline interface |
| `--mini` | Same as `--cli`; also available as `init mini` |
| `--tui` | Use the framed full-screen interface |
| `--dry-run` | Print commands instead of running them |
| `--theme MODE` | Force `dark`, `light` or `auto` |
| `--config PATH` | Use a different config file |
| `--preset ID` | Start from a preset |
| `--bank DIR` | Add a content bank directory (repeatable) |
| `--no-bank` | Ignore content banks and use the embedded data |
| `--list` | Print the catalogs and exit |
| `--detect` | Print the detected distro, package manager and platform, then exit |
| `--version` | Print the version and exit |

When stdout is not a terminal, or `TERM=dumb`, `auto` mode chooses the CLI.
Set `NO_COLOR=1` for plain text.

---

## Documentation

- [TECHNICAL.md](TECHNICAL.md) — requirements, build and cross-compile, keys, configuration, catalog format and install methods.
- [DECISIONS.md](DECISIONS.md) — the design contract: every decision and the milestone it belongs to.
- [examples/config.json](examples/config.json) — annotated-by-example configuration file.

<div align="center">

Built for fresh installs and the first ten minutes after them.

</div>
