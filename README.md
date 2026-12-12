# LSI — Linux Scriptable Installer Manager

**Install anywhere. Upgrade the same way. Script it once.**

LSI is a scriptable installer compiler and runtime for Linux. It installs
developer applications for a single user or for the whole machine, chooses the
best available installation method for that target, and applies one scriptable
upgrade model everywhere.

The command is `lsinst`. An installer is written as `installer.lua`.

## Why LSI exists

Linux has excellent package managers for distribution-owned software, and
tarballs or `install.sh` scripts for developer software. What it lacks is an
easy, universal installer that can:

- install for one user or for every user;
- install from a tarball, an AppImage, or a language-specific layout as
  appropriate;
- discover the maintainer's latest release without a hand-written updater;
- upgrade, roll back, and uninstall through the same lifecycle everywhere;
- bundle artifacts into an installer or fetch them at runtime;
- be scripted once by the application author and reused across projects.

LSI fills that gap.

## What LSI is not

LSI does **not** replace `dpkg`, `rpm`, `pacman`, `apk`, Homebrew, AppImage,
Flatpak, Snap, or tarballs. It orchestrates them. It does not replace a build
system. It does not compile an application on the end user's machine. It does
not own packages that the system package manager owns.

| LSI is | LSI is not |
|---|---|
| A scriptable installer compiler and runtime | A package manager |
| A polyglot orchestration layer | A replacement for distro packaging policy |
| A method selector for userland and global installs | A build system |
| A universal install/upgrade/uninstall lifecycle | An application runtime |
| GitHub-release-aware by default | A package repository or app store |

## The model

### Scope

- **User**: installs into a user layout without root. The default is XDG
  (`~/.local/bin`, `~/.local/share`, and friends); legacy `~/bin` and
  app-specific homes such as `~/.mytool` are first-class layouts.
- **Global**: installs for every user, under `/usr/local` by default.
- **Staged**: installs into a `DESTDIR`/`--root` tree for CI.

### Method

The same application can be delivered as several artifacts. LSI selects one:

| Target | Method |
|---|---|
| User | Files into the selected user layout, from the bundled copy or a downloaded release |
| Global | Files under `/usr/local` (or the script's layout), tracked by an install record |
| Managed copy | Left to `dpkg`/`rpm`/`pacman`/brew; LSI never overwrites it |

The selected method and its owner are recorded so future upgrades behave
correctly.

### Layout

The script chooses a layout preset and may override any directory:

| Preset | Use |
|---|---|
| `xdg` | New apps; `$XDG_BIN_HOME` or `~/.local/bin`, plus XDG data/config/state/cache. |
| `home-bin` | Legacy tools; `~/bin` and an app-specific home such as `~/.mytool`. |
| `opt` | Self-contained apps, Electron, and games under `~/.local/opt/<app>`. |
| `fhs` | Global file installs under `/usr/local`. |
| `native` | Files under `/usr`, for packagers. |
| `staged` | CI and packaging under `--root`. |
| `custom` | Explicit directories. |

If the chosen bin directory is not on `PATH`, LSI detects the user's shell and
offers a reversible, marked profile block. Interactive installs ask; `--yes`
adds it and reports the change.

### Artifacts

An installer can **bundle** its payload for offline use, or **fetch** the
maintainer's release at runtime. Both paths use the same verification and record
format.

### Releases

GitHub releases are the default source. LSI reads the release list, falls back
to the release feed when the API is rate-limited, selects a version by channel,
matches the platform asset, and verifies checksums before anything is installed.
Other providers are defined by the specification and can be added without
changing the application script.

### Upgrades

Every installation records an update policy:

- `self` — the application or `lsinst update` may replace it.
- `package_manager` — only `dpkg`/`rpm`/`pacman`/`brew` may update it.
- `manual` — the user downloads a new release.
- `none` — pinned.

A user-local tarball install is normally `self`. A `.deb` or `.rpm` install is
always `package_manager` and is never overwritten by `lsinst`.

## Polyglot by design

The installed application may be written in any language. LSI works with files,
archives, and commands.

First-class adapters are planned for:

- Go, Rust, C, C++ binaries
- Python applications and CLIs (virtualenv and wrapper)
- Node and Electron applications
- Java applications (JAR plus JRE detection)
- Games and asset bundles
- Shared libraries, desktop entries, icons, manual pages, shell completion,
  and systemd units

The control language is Lua. Installers can embed helper shell scripts, binaries,
templates, and data, and run any external tool as argv during installation.
Shell scripts can also be installed as ordinary application files.

The optional build pipeline delegates to the native toolchain (`cargo`, `npm`,
`pip`, `make`, `cmake`, `gradle`, and so on) and runs only during
`lsinst package` or `lsinst release`, never on the end user's machine.

## A 60-second installer

```lua
installer.meta{
  id = "com.example.hello",
  name = "Hello",
  version = "1.2.3",
  license = "MIT",
  homepage = "https://example.com/hello",
  capabilities = { "network", "filesystem" },
}

installer.layout{ kind = "xdg" }

installer.component{
  id = "hello",
  source = {
    provider = "github",
    repo = "example/hello",
    channels = { stable = "v*-rel", beta = "v*-beta*", alpha = "v*-alpha*" },
    asset = "hello-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = {
    binary = { from = "hello", to = "bin/hello" },
  },
}

installer.pages{ "welcome", "scope", "directory", "review", "progress", "finish" }
```

Read more: [SPEC.md](docs/SPEC.md), [SCRIPTING.md](docs/SCRIPTING.md),
[METHODS.md](docs/METHODS.md), [PATH.md](docs/PATH.md), and
[ADAPTERS.md](docs/ADAPTERS.md).

```sh
# Run the installer from source (development)
lsinst run installer.lua

# Bake a self-contained installer with console and GUI fronts
lsinst build installer.lua -o Hello-Setup

# Produce distributable application artifacts
lsinst package installer.lua --format tar

# Check for and apply an update using the recorded policy
lsinst check --app com.example.hello
lsinst update --app com.example.hello
```

Read more: [CLI.md](docs/CLI.md) for commands and flags,
[UPGRADES.md](docs/UPGRADES.md) for update behavior, and
[RELEASES.md](docs/RELEASES.md) for release discovery.

## One installer, four ways to run it

`lsinst build` bakes a package directory (the script, its assets, an optional
graphical wizard) into one self-contained executable. The same file:

| Started from | What happens |
|---|---|
| A desktop, by double-click | The graphical wizard opens. If it cannot start, the terminal wizard opens in a terminal window; failing that, a dialog says why. |
| A terminal | The full-screen terminal wizard (`--front tui`), or one question per line (`--front plain`). |
| A script or CI | `--yes` plus flags: `--scope`, `--prefix`, `--component`, `--exclude`, `--opt id=value`, `--answers FILE`, `--events json`. |
| `ssh` without a display | The terminal wizard. |

The wizard is driven by the script: a tree of components with dependencies and
conflicts, options, a theme, and a launch step are all declared in Lua, and the
graphical, terminal, plain and unattended fronts offer exactly the same choices
because they share one resolver. See [SCRIPTING.md](docs/SCRIPTING.md) and
[ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Status

The console, terminal-UI and graphical fronts, the component resolver, bundled
and downloaded sources, tools bundled with an installer, and the baked
installer are implemented. See [VALIDATION.md](docs/VALIDATION.md) for what has
been tested, and for what has not.

## Documentation

Start with [the specification](docs/SPEC.md), then read the
[documentation index](docs/README.md).

| Document | Purpose |
|---|---|
| [SPEC.md](docs/SPEC.md) | Normative LSI 1.0 specification |
| [DEVELOPMENT-PLAN.md](docs/DEVELOPMENT-PLAN.md) | Milestones, package breakdown, tests, and release criteria |
| [COMPARISON.md](docs/COMPARISON.md) | LSI compared with NSIS, package managers, tarballs, and app formats |
| [METHODS.md](docs/METHODS.md) | Scopes, layouts, methods, precedence, and ownership |
| [PATH.md](docs/PATH.md) | Shell detection and reversible user PATH integration |
| [DEVELOPER-GUIDANCE.md](docs/DEVELOPER-GUIDANCE.md) | Recommended configuration, data, and library search paths |
| [UPGRADES.md](docs/UPGRADES.md) | Update policy, upgrades, rollback, and migrations |
| [RELEASES.md](docs/RELEASES.md) | Release discovery, channels, assets, and verification |
| [SCRIPTING.md](docs/SCRIPTING.md) | Authoring model and Lua API |
| [CLI.md](docs/CLI.md) | Commands, flags, exit codes, and plan output |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | Compiler, runtime, fronts, and launcher |
| [ADAPTERS.md](docs/ADAPTERS.md) | Polyglot installation adapters |
| [BUILD-PIPELINE.md](docs/BUILD-PIPELINE.md) | Optional CI-only build orchestration |
| [SECURITY.md](docs/SECURITY.md) | Verification, sandboxing, and privilege |
| [NON-GOALS.md](docs/NON-GOALS.md) | Explicit boundaries |
| [VALIDATION.md](docs/VALIDATION.md) | Distro and window-manager validation report |
| [GLOSSARY.md](docs/GLOSSARY.md) | Terms used by the specification |

## License

MIT. See [LICENSE](LICENSE).
