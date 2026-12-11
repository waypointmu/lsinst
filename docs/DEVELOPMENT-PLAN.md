# LSI development plan

This is the implementation plan for `lsinst`, the Linux Scriptable Installer
Manager. The normative behavior is in [SPEC.md](SPEC.md). This document turns the
specification into development milestones, package boundaries, interfaces, tests,
and release criteria.

## 1. Goal

Ship a general-purpose, scriptable installer for Linux that can:

- install a developer application for one user or for every user;
- prefer tarballs for user installs and native packages for global installs;
- discover the maintainer's latest GitHub release and verify its checksum;
- run the same install, upgrade, rollback, and uninstall lifecycle everywhere;
- embed helper scripts and payloads or fetch them at runtime;
- use a console front or a go-fltk wizard from one baked installer;
- install Go, Rust, C/C++, Python, Node/Electron, Java, and asset-bundle apps;
- leave package-managed files to `dpkg`, `rpm`, `pacman`, `apk`, or Homebrew.

### Definition of done for 1.0

- `lsinst` installs `wpmu` and `waypointmu-client` from their real GitHub
  releases, user and global, with verified downloads.
- The installed record, update policy, PATH integration, and uninstall work.
- Package-managed copies are detected and never overwritten.
- The console and GUI fronts run the same script and fall back cleanly.
- The repo passes unit, integration, container, and end-to-end tests in CI.
- The release artifacts are reproducible, checksummed, and documented.

## 2. Non-negotiable constraints

1. **Lua is the control language.** Installer lifecycle logic is Lua 5.1.
   Shell and other tools are external commands invoked as argv.
2. **No toolchains on the target.** The runtime installer never needs a compiler
   or the application's build system.
3. **Verified before use.** Remote artifacts are checksummed; extraction is
   bounded and safe.
4. **Ownership is explicit.** A package-managed copy is never modified by
   `lsinst`.
5. **Layouts are definable.** XDG, `~/bin`, `opt`, FHS, native, staged, and custom
   layouts are presets, not hard-coded paths.
6. **Helper scripts are assets.** Installer scripts are embedded, hashed, run as
   argv, and not installed unless an install action says so.
7. **One installer.** A baked installer embeds console and GUI runtimes and
   selects one at run time, with console fallback.
8. **No gmcpkg coupling.** OS installation is separate from the signed in-app
   `.mudcpk` package system.
9. **Docs and tests are part of the feature.** A behavior change updates the spec
   and its tests.

## 3. Strategy

Build in vertical slices that can be demonstrated:

1. Console runtime and Lua host.
2. Real `wpmu` user tar installation, with parity against `install.sh`.
3. PATH integration and record/update behavior.
4. Global native packages and ownership detection.
5. GUI front and baked launcher.
6. Polyglot adapters.
7. Packaging, pipeline, and release tooling.
8. Security hardening, signing, and migration.

Each slice has a fake-host test path so it can run offline and without root.

## 4. Repository layout

```
cmd/
  lsinst/                 console CLI and launcher
  lsinst-gui/             go-fltk front (cgo, gui build tag)
internal/
  version/                version, commit, build date
  cli/                    command dispatch, flags, exit codes
  model/                  products, components, sources, payloads, actions
  script/                 Lua loading, validation, capability checks
  lua/                    gopher-lua host and installer.* modules
  front/                  front interface
  front/console/          console front
  front/silent/           unattended front
  front/test/             scripted front for golden tests
  front/gui/              go-fltk front
  layout/                 presets, overrides, path resolution
  record/                 lsi-1 record, validation, atomic writes
  registry/               installation index and locking
  release/                providers, semver, channels, asset selection
  fetch/                  HTTP downloads, cache, size caps
  archive/                tar/zip extraction with safety checks
  checksum/               SHA-256 and checksum-file parsing
  method/                 method selection and precedence
  ownership/              package database detection
  shellpath/              shell/profile detection and managed blocks
  pkg/                    nfpm generation and package-manager commands
  adapter/                files, binary, python, node, electron, java, assets, libs
  integration/            desktop, icon, man, completion, service, env
  lifecycle/              install, upgrade, repair, uninstall, rollback
  pipeline/               authoring-only build steps
  detect/                 distro, arch, libc, session, package manager
  log/                    structured logging, redaction
  lock/                   file locks and atomic replacements
lua/                      prelude modules and adapter helpers
schema/                   JSON schemas for the record and plan
testdata/                 fake releases, archives, fixtures
examples/                 illustrative installer scripts
docs/                     specification and guides
```

## 5. Key interfaces

```go
type Front interface {
    Info(InfoPage) error
    SelectScope(ScopePage) (Scope, error)
    SelectComponents(ComponentPage) ([]string, error)
    SelectDirectory(DirectoryPage) (string, error)
    Confirm(ConfirmPage) (bool, error)
    Progress(ProgressEvent)
    Message(level Level, text string)
}

type Provider interface {
    Releases(ctx context.Context, channel string) ([]Release, error)
    Asset(r Release, platform Platform) (Asset, error)
    Checksums(ctx context.Context, r Release) (map[string]string, error)
}

type CommandRunner interface {
    Run(ctx context.Context, spec CommandSpec) (CommandResult, error)
}

type AssetStore interface {
    Path(name string) (string, error) // key first, then path
    Close() error
}

type Adapter interface {
    Plan(ctx Context) ([]FileAction, error)
    Install(ctx Context) error
    Remove(ctx Context) error
}

type Method interface {
    Name() MethodName
    Available(ctx Context) error
    Install(ctx Context) error
    Remove(ctx Context) error
}
```

Core data:

```go
type Plan struct {
    App        string
    Scope      Scope
    Method     MethodName
    Layout     Layout
    Components []ComponentPlan
    Release    *Release
    Assets     []AssetRef
    Paths      PathEntryPlan
    DryRun     bool
}

type Record struct {
    Format       string       `json:"format"`
    App          string       `json:"app"`
    Name         string       `json:"name"`
    Version      string       `json:"version"`
    Scope        Scope        `json:"scope"`
    Method       MethodName   `json:"method"`
    Layout       LayoutKind   `json:"layout"`
    ManagedBy    string       `json:"managed_by"`
    UpdatePolicy UpdatePolicy `json:"update_policy"`
    // ... paths, source, components, files, integration, timestamps
}
```

Design rules:

- The lifecycle receives a resolved `Plan`; it does not re-interpret the script.
- All mutation goes through the lifecycle engine and the record.
- The Lua host exposes only declared capabilities.
- Tests inject fake providers, fronts, command runners, and asset stores.

## 6. Milestones

### M0 — Foundation

Deliverables:

- `go.mod` (`github.com/waypointmu/lsinst`, Go 1.27) with `GOWORK=off` builds.
- `cmd/lsinst` with `version` and `help`.
- `internal/version`, `internal/semver`, `internal/layout`,
  `internal/record`.
- Unit tests for semver comparison, layout presets/overrides, record
  validation/atomic save.
- `Makefile` (`build`, `test`, `vet`, `fmt`, `check`).
- CI workflow for test, vet, format, and console build.
- JSON schema for `lsi-1` under `schema/`.

Acceptance:

- `GOWORK=off go test ./...` passes.
- `GOWORK=off go vet ./...` passes.
- `gofmt -l .` is empty.
- `lsinst version` prints version, commit, and date.
- CI is green on Linux.

### M1 — Console runtime and Lua host

Deliverables:

- `internal/script`: load and validate `installer.lua`, declaration phase.
- `internal/lua`: gopher-lua fork, capabilities, budgets, `installer.meta`,
  `installer.layout`, `installer.component`, `installer.pages`,
  `installer.assets`, `installer.on`, `ctx:asset`, `ctx:run`,
  `ctx:download`, `ctx:unpack`, `ctx:install_files`, `ctx:record`.
- `internal/front/console`, `silent`, and `test` fronts.
- `internal/model` for products, components, sources, payloads, actions.
- `internal/detect` for distro, arch, libc, session, package manager.
- `internal/log` with redaction.
- `lsinst plan` and `lsinst doctor` with `--json`.
- Golden tests for console pages, prompts, and plan output.

Acceptance:

- A minimal script resolves a plan and emits JSON.
- Capability violations and instruction/time limits abort cleanly.
- `ctx:run` uses argv only and enforces timeout/output caps.
- `ctx:asset` resolves keys first, then paths.

### M2 — wpmu user tar parity and PATH integration

Deliverables:

- GitHub provider with API-to-feed fallback, channel selection, asset matching,
  checksum verification, cache, and `--offline`.
- `internal/fetch`, `internal/checksum`, `internal/archive`.
- `internal/layout` presets including `home-bin`.
- `internal/lifecycle` fresh install and uninstall for user tar installs.
- `internal/registry` and record writes.
- `internal/shellpath`: login/current shell detection, profile selection,
  managed blocks, key/path assets.
- `examples/wpmu/installer.lua` executed by the runtime.
- Parity harness against `wpmu/install.sh` behavior: default paths, checksum
  refusal, atomic replace, install record, uninstall, PATH advice.

Acceptance:

- `lsinst run examples/wpmu/installer.lua --scope user --yes` installs a real
  release into a disposable HOME.
- `lsinst record`, `lsinst check`, `lsinst update --yes`, and
  `lsinst uninstall --yes` behave per policy.
- The PATH block is added only when needed and removed cleanly.
- Offline install works from a verified cache.
- Archive traversal and symlink-escape tests fail closed.

### M3 — Global native installs and ownership

Deliverables:

- `internal/ownership`: `dpkg`, `rpm`, `pacman`, `apk`, Homebrew detection.
- `internal/pkg`: nfpm generation for deb/rpm, local install commands, APK where
  supported.
- Global method selection: published native asset, build native, files fallback.
- Managed-copy update policy and refusal tests.
- Container tests for Debian/Ubuntu/Fedora/Arch/Alpine.

Acceptance:

- A published `.deb`/`.rpm` installs through the package manager.
- If no native asset exists, `lsinst package` builds one and installs it.
- A package-managed copy is detected by both record and package database.
- `lsinst update` prints the correct package-manager command and does not write.

### M4 — Client, GUI, and baked launcher

Deliverables:

- `examples/waypointmu-client/installer.lua` executed end to end.
- `internal/front/gui` with go-fltk pages, progress, cancel, and diagnostics.
- `cmd/lsinst-gui` built with cgo.
- RDP/window-manager validation harness using maintained distro+WM images and
  FreeRDP, with temporary containers removed after each validation.
- Launcher that embeds console and GUI runtimes, the Lua script, and optional
  assets; extracts to a private temp dir; selects a front; falls back to console.
- `--front auto|console|gui|silent`, DISPLAY/Wayland/logind detection.
- Xvfb/Weston smoke tests and first-start screenshots for docs.

Acceptance:

- A terminal in a desktop session gets the GUI; SSH/no TTY gets the console.
- A GUI initialization failure falls back to console with a diagnostic.
- The client installs user and global, with desktop and icon integration.
- The baked installer works offline with embedded assets.
- One RDP session is verified and the results are recorded in
  [VALIDATION.md](VALIDATION.md).

### M5 — Polyglot adapters

Deliverables:

- `internal/adapter` and `internal/integration` for:
  `files`, `binary`, `python`, `node`, `electron`, `java`, `assets`, `libs`,
  `desktop`, `icon`, `man`, `completion`, `service`, `path`, `env`, `mime`,
  `udev`.
- Dependency detection and advice per adapter.
- Examples for Python, Rust, Electron, Java, game bundle, shell helpers.
- Cross-language fixture tests that do not require the language at runtime.

Acceptance:

- Each example resolves and installs into a disposable HOME.
- Missing runtimes produce actionable commands, not silent installs.
- Installed files are recorded and removed on uninstall.
- Bundled runtimes are explicit and recorded.

### M6 — Pipeline, packaging, and release tooling

Deliverables:

- `installer.pipeline` runner (authoring only).
- `lsinst package` for tar/deb/rpm/pacman/apk artifacts.
- `lsinst release` for pipeline + packages + installer + SHA256SUMS.
- Version injection, provenance output, and release checks.
- CI workflows for artifacts and checksums.
- Reproducibility notes and offline/cache behavior.

Acceptance:

- One `installer.lua` emits tar, deb, and rpm with correct metadata.
- Pipeline steps never appear in the runtime installer.
- Release artifacts are checksummed and installable.

### M7 — Hardening, migration, and 1.0

Deliverables:

- Archive fuzzing, record fuzzing, and shell-quoting tests.
- Optional detached signatures over `SHA256SUMS` with pinned keys.
- Migration from `wpmu` `install.json` and the client's existing layout.
- `wpmu`/client thin bootstraps using `lsinst` while preserving `curl | sh`.
- Full docs, man page, and `lsinst help` topics.
- Container matrix and E2E suite green.
- 1.0 release checklist.

Acceptance:

- All security tests pass.
- Existing installs upgrade in place without losing data.
- `wpmu` `/update` and `/restart` behave correctly under `self` policy.
- Package-managed copies never self-update.
- 1.0 artifacts are signed or checksummed and documented.

## 7. Package work breakdown

### `internal/version`

- Version, commit, date variables set with `-ldflags`.
- `String()` and JSON output.

### `internal/cli`

- Command registry and flag parsing.
- Exit-code mapping.
- `--json`, `--dry-run`, `--yes`, `--front`.
- No business logic.

### `internal/model`

- Product, component, source, payload, install actions, requirements, update
  policy.
- Validation errors with field paths.
- Stable JSON tags for plan output.

### `internal/script`

- Lua 5.1 loader.
- Declaration-only phase enforcement.
- Capability collection and validation.
- Hook registration.
- Asset declaration and key uniqueness.
- Reject unknown adapters, methods, layouts, and providers with actionable errors.

### `internal/lua`

- One runtime per operation.
- Instruction, memory, and wall-clock budgets.
- Host-mediated I/O only.
- Modules: `installer`, `ctx`, `sys`, `fs`, `archive`, `net`, `release`, `layout`,
  `path`, `pkg`, `semver`, `json`.
- `ctx:run` uses `CommandRunner`; `ctx:asset` uses `AssetStore`.
- `ctx:elevate` uses a dedicated helper; never root Lua.

### `internal/layout`

- Presets: `xdg`, `home-bin`, `opt`, `fhs`, `native`, `staged`, `custom`.
- Variable expansion for `$HOME`, `$XDG_*`, `{app}`, `{home}`, `{prefix}`.
- Reject `..`, `:`, newlines, and control characters.
- Precedence: CLI > explicit > preset > default.
- Tests for every preset and override order.

### `internal/record` and `internal/registry`

- `lsi-1` schema and validation.
- User/global/staged locations.
- `LSINST_STATE_HOME` override.
- Atomic write, backup, and lock.
- Registry index, list, and repair.
- Path entries and digests.

### `internal/release`

- Semver parse, compare, channel filtering.
- GitHub API provider and atom-feed fallback.
- Asset templates (`{version}`, `{arch}`, `{os}`, `{libc}`, `{distro}`).
- Checksum file parsing and verification.
- Cache with ETag/Last-Modified where practical.
- Test server with fake releases and rate-limit fallback.

### `internal/fetch` and `internal/archive`

- HTTPS, redirects, size caps, timeouts, user agent.
- Cache by SHA-256.
- `--offline` and cache-only mode.
- Tar/tar.gz/zip extraction with traversal, symlink, hardlink, device-node, and
  size protections.
- Atomic staging.

### `internal/method` and `internal/ownership`

- Precedence rules from SPEC section 9.3.
- Platform and package-manager detection.
- `dpkg-query -S`, `rpm -qf`, `pacman -Qo`, `apk info --who-owns`, Homebrew
  Cellar.
- Refuse ambiguity.

### `internal/shellpath`

- Login shell from the user database; current shell from parent/`$SHELL`.
- Profile matrix for bash, zsh, fish, sh/dash/ash, ksh, csh/tcsh.
- Marked blocks, atomic write, symlink handling, backup.
- `--add-path`, `--no-add-path`, `--path-target`, `--path-profile`, `--shell`.
- Uninstall removes only managed blocks.

### `internal/pkg`

- nfpm generation for deb/rpm.
- Package metadata from the layout and record.
- Pre/post install scripts only when necessary and declared.
- Install/upgrade/remove through the detected manager.
- No root Lua; explicit elevation only.

### `internal/adapter` and `internal/integration`

- One package per adapter or a small set of files.
- Adapter plan and apply phases.
- Declarative actions, no shell strings.
- Desktop/icon cache refresh when tools exist.
- Service management with absolute paths.
- Language adapters detect runtimes and advise.

### `internal/lifecycle`

- Mode transitions and hook order.
- Staging, atomic replacement, rollback metadata.
- Record write/remove.
- Idempotency and repair.
- Dry-run plan output.

### `internal/pipeline`

- Authoring-only runs.
- argv arrays, workdir, env, outputs, hashing.
- No embedding in runtime installers by default.

## 8. Testing strategy

| Layer | Tests |
|---|---|
| Unit | semver, layouts, record validation, checksum parsing, asset keys, shell quoting |
| Golden | console pages, prompts, plan JSON, doctor output |
| Fake host | fake provider, fetch server, archive fixtures, command runner, asset store |
| Safety | archive traversal, symlink escape, size bomb, malformed checksum, record fuzz |
| Integration | user install, staged install, PATH block, uninstall, rollback |
| Global | deb/rpm generation and package-manager ownership in containers |
| GUI | Xvfb/Weston smoke tests; screenshot capture for docs |
| E2E | real `wpmu` and client releases in a disposable HOME |
| Race | `go test -race ./...` |
| CI | Linux amd64/arm64 console; GUI on a baseline distro |

Use `GOWORK=off` for all `lsinst` builds and tests.

## 9. CI and releases

Workflows:

- `ci.yml`: gofmt check, go vet, go test, console build, GUI build on Ubuntu
  22.04 with FLTK dependencies.
- `containers.yml`: Debian, Ubuntu, Fedora, Arch, Alpine; user/staged/global;
  no-root and sudo.
- `release.yml`: tag `v*`; build console and GUI, package, checksums, optional
  signatures, upload assets.

Artifacts:

- `lsinst-VERSION-linux-amd64.tar.gz`
- `lsinst-VERSION-linux-arm64.tar.gz`
- optional `lsinst-gui-VERSION-linux-amd64.tar.gz`
- `SHA256SUMS`
- optional detached signature over `SHA256SUMS`

Release checklist:

- `go test -race ./...` green.
- Container matrix green.
- E2E installs of wpmu and client green.
- Docs updated.
- Checksums published.
- Migration notes present.

## 10. Security implementation

- HTTPS and checksum verification before use.
- Archive extraction rejects absolute paths, `..`, symlink escapes, hardlinks,
  device nodes, and over-size entries.
- Lua sandbox with declared capabilities, instruction/memory/wall-clock limits.
- External commands are argv arrays; explicit interpreter for shell scripts.
- User installs never elevate. Global actions use the package manager or a
  smallest-action sudo/pkexec helper.
- PATH integration edits only user-owned profiles, uses a marked block, writes
  atomically, and records a backup.
- Package-managed copies are detected and never written.
- Logs redact secrets and tokens.
- Signatures over `SHA256SUMS` are optional in the first release and required
  before a later 1.x hardening release if the project adopts a key.

## 11. Migration plan

1. Keep `wpmu/install.sh` working during development.
2. Implement `examples/wpmu/installer.lua` and a parity harness.
3. Read an existing `lib/wpmu/install.json` and map it to `lsi-1`.
4. Preserve `~/bin`, `~/.wpmu`, and the existing update policy.
5. Add a thin `install.sh` bootstrap that downloads `lsinst` and runs the Lua
   script once the runtime is stable.
6. Repeat for `waypointmu-client`, preserving its XDG layout.
7. Update `wpmu` `/update` to read `lsinst check --json` or link the shared
   `record` package.
8. Never move user data without explicit consent.

## 12. Risks and mitigations

| Risk | Mitigation |
|---|---|
| FLTK cgo build/runtime complexity | Console-first; static launcher; GUI sidecar; automated fallback; baseline-distro CI |
| GitHub rate limits | API-to-atom fallback, cache, ETag, offline |
| Distro dependency naming | Per-distro mapping, detect-and-advise, container tests |
| Privilege prompts in GUI | pkexec helper for minimal actions; console fallback |
| Shell profile damage | Marked block, backup, digest, user-only files, no root |
| nfpm metadata drift | Generate from layout and record; tests for each format |
| Adapter scope creep | Adapters behind a narrow interface; ship in milestones |
| Pipeline mixing with runtime | Separate package and CI-only execution; tests assert absence in baked installers |
| Migration breaking existing installs | Parity harness, record migration, preserve paths, no data moves without consent |
| Security of embedded scripts | Assets hashed, argv-only, reviewer notes, sandbox boundaries |

## 13. First sprint (M0)

- [x] Write the development plan.
- [x] Create `go.mod` and `Makefile` with `GOWORK=off`.
- [x] Add `cmd/lsinst` with `version` and `help`.
- [x] Add `internal/version`.
- [x] Add `internal/semver` with tests.
- [x] Add `internal/layout` with preset and override tests.
- [x] Add `internal/record` with validation and atomic save tests.
- [x] Add `schema/lsi-1.schema.json`.
- [x] Add `.github/workflows/ci.yml`.
- [x] Run `gofmt`, `go vet`, and `go test`.
- [x] Commit and push M0.

## 14. Open decisions

1. The exact FLTK static-linking strategy for the release GUI binary.
2. The first signing mechanism (minisign, GPG, or distro repository keys) and
   whether it becomes required in 1.x.
3. Whether `lsi-1` records are also published in the install prefix by default,
   or only on request.
4. The initial arm64 GUI build path (native runner vs cross toolchain).
5. Whether `lsinst` itself is distributed as a native package in addition to the
   tarball.
