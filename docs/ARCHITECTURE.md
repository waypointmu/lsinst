# Architecture

This document describes the reference architecture. The normative behavior is in
[SPEC.md](SPEC.md).

## Two execution contexts

```
AUTHORING / CI                              END-USER MACHINE
──────────────                              ────────────────
lsinst package / release                    lsinst run
  optional installer.pipeline                 resolve release
  native toolchains                           fetch + verify
  stage outputs                               install / upgrade
  generate tar/deb/rpm                        integrate
  lsinst build -> baked installer             write lsi-1 record
```

Read more: [SPEC.md](SPEC.md) section 4.1 and
[BUILD-PIPELINE.md](BUILD-PIPELINE.md).

The runtime never runs pipeline steps and never needs an application toolchain.

## Components

| Component | Responsibility |
|---|---|
| Script loader | Parse and validate `installer.lua`; reject actions during declaration |
| Lua host | Sandboxed Lua 5.1, capability enforcement, budgets |
| Asset store | Embeds, hashes, and extracts declared assets for `ctx:asset` |
| Command runner | Runs argv commands as the invoking user with timeouts and output caps |
| Lifecycle engine | Hooks, mode transitions, staging, atomic swap, rollback |
| Front interface | Console, GUI, silent, test |
| Launcher | Static binary that selects and starts a front |
| Release providers | GitHub and future providers; channels, assets, checksums |
| Method selector | Scope, method precedence, ownership detection |
| Layout resolver | Resolves `bin`, `lib`, `data`, `config`, `state`, `cache`, and `opt` from presets and overrides |
| Shell/profile detector | Login/current shell, profile selection, PATH check, managed block |
| Adapters | Payload and language-specific installation |
| Native packaging | Generate `.deb`/`.rpm`/`.pkg.tar.zst`/`.apk` from a staged tree |
| Record store | `lsi-1` records, registry, locking, atomic writes |
| Detection | Distro, package manager, session, GUI availability, architecture |
| Pipeline runner | Authoring-only build steps and output hashing |

## Launcher and fronts

`lsinst build` produces a self-contained launcher. The launcher is a static,
CGO-free executable that embeds:

- the console runtime;
- the GUI runtime when available;
- the Lua script and declared assets;
- an optional payload for offline installers.

At startup the launcher chooses a front. The GUI runtime may be a cgo binary
built with `github.com/pwiecz/go-fltk`. If GUI initialization fails, the launcher
falls back to the console runtime.

The front interface is shared:

```
Info(page)
SelectScope()
SelectComponents()
SelectDirectory()
Confirm()
Progress(step, done)
Message(level, text)
```

Read more: [SPEC.md](SPEC.md) section 4.3,
[SCRIPTING.md](SCRIPTING.md#pages), and [CLI.md](CLI.md#front-selection).

The console front uses the terminal. The GUI front renders the same pages with
FLTK widgets. The test front records answers for golden tests.

## Lua host and sandbox

- Lua 5.1 via `github.com/waypointmu/gopher-lua` in the reference implementation.
- No raw `io`, `os`, `package`, `debug`, or dynamic library loading.
- Capabilities are declared and enforced by the host.
- Instruction, memory, and wall-clock limits bound every hook.
- All network, filesystem, process, and privilege operations are host methods.
- Secrets are redacted from logs and errors.

## Assets and external commands

`installer.assets` declares files that travel with the installer: shell scripts,
helper binaries, templates, or data. Each asset has a stable `key` and a `path`;
`ctx:asset(name)` matches the key first, then the path. In `run` mode paths
resolve relative to the script; in a baked installer assets are embedded, hashed,
and extracted to a private temporary directory. These helpers are not installed
unless an `install.files` action says so; installed scripts are ordinary recorded
files.

Lua invokes tools with `ctx:run{ argv = {...} }`. There is no shell-string API.
A shell script is run by naming its interpreter in `argv`, for example
`{ "/bin/sh", ctx:asset("pre-install-script") }`. The command runner checks the
exit status, enforces a timeout, bounds captured output, and runs as the invoking
user.

## Lifecycle engine

The engine owns:

- mode selection (`install`, `upgrade`, `downgrade`, `repair`, `uninstall`,
  `check`, `rollback`);
- staging on the target filesystem;
- atomic file replacement where possible;
- integration steps and their reversal;
- rollback metadata;
- the record write.

Hooks are called in the order defined by the specification. A failing hook aborts
the operation unless it is explicitly non-fatal.

## Record store

- Canonical records live under the XDG state directory (or
  `LSINST_STATE_HOME`) for user installs and under `/var/lib/lsinst` for global
  installs.
- A registry indexes records for `lsinst list`.
- Writes use a temporary file, flush, and rename.
- Registry updates take an exclusive lock.
- Records are versioned (`lsi-1`); unknown fields are ignored.

## Release providers

A provider implements:

```
Releases(channel) -> []Release
Asset(release, platform) -> Asset
Checksums(release) -> map[string]string
```

Read more: [RELEASES.md](RELEASES.md).

The GitHub provider uses the API with an atom-feed fallback. Caching is keyed by
origin and digest.

## Method selection and ownership

The method selector combines:

- requested scope and method;
- detected distribution and package manager;
- existing record;
- package database ownership;
- available assets.

It returns a method and an ownership result. The lifecycle never writes to a
managed copy.

## Layout and PATH integration

1. The script declares a layout preset or explicit purpose directories.
2. The resolver applies CLI overrides and produces absolute paths.
3. The application files are installed relative to those paths.
4. If a command lands in a bin directory, the shell/profile detector checks the
   current `PATH` and the target profile.
5. If needed, it offers (or, with `--yes`, adds) a marked block and records the
   directory, shell, profile, digest, and status.
6. Uninstall removes only the managed block.

The shell/profile detector never sources user profiles during install. `doctor`
may verify the login `PATH` with a timeout.

## Native packaging

When a global install has no published native artifact, the packaging component
stages the payload and generates a package with `nfpm` or an equivalent embedded
generator. The generated package is then installed with the distribution's
package manager. Package metadata records the same provenance as the `lsi-1`
record.

## Data flow

```
installer.lua
   │  declaration
   ▼
validated product model
   │  pages + answers
   ▼
resolution (provider, channel, asset, scope, method)
   │
   ▼
fetch → verify → stage → hooks → install/upgrade → integrate
   │
   ▼
lsi-1 record + registry
```

Read more: [SPEC.md](SPEC.md) section 12 and [UPGRADES.md](UPGRADES.md).

## Implementation layout (planned)

```
cmd/lsinst/            launcher and CLI
cmd/lsinst-gui/        go-fltk front
internal/script/       script loading and validation
internal/lua/          Lua host and modules
internal/front/        console, gui, silent, test
internal/lifecycle/    hooks and operations
internal/record/       record and registry
internal/release/      providers, semver, checksums
internal/method/       precedence and ownership
internal/adapter/      polyglot adapters
internal/nfpmx/        native package generation
internal/detect/       distro and session detection
lua/                   prelude and adapter modules
```

Read more: [SPEC.md](SPEC.md) section 4 and [CONTRIBUTING.md](../CONTRIBUTING.md).

## Build constraints

- Console: `CGO_ENABLED=0`.
- GUI: cgo, FLTK 1.4, X11/Wayland/dbus/GL runtime libraries.
- CI builds the GUI on a baseline distribution (Ubuntu 22.04 or similar) for a
  conservative glibc requirement.
- The launcher stays pure Go; the GUI runtime is embedded as a separate binary.

## Testing

- Unit tests for semver, assets, checksums, record and registry atomicity.
- Archive-safety tests for traversal, symlink, and size limits.
- Golden console transcripts for pages, prompts, and dependency advice.
- Provider tests with a fake release API and atom feed.
- Container tests for user, staged, and global installs.
- GUI smoke tests under Xvfb or a headless compositor.
- End-to-end tests against real WaypointMU releases in a disposable HOME.
