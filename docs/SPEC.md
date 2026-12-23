# LSI Specification 1.0 (Draft)

**LSI — Linux Scriptable Installer Manager**

Status: Draft
Specification version: 1.0
Record format: `lsi-1`
Script dialect: Lua 5.1
Editor: WaypointMU

This document is normative. Companion documents in `docs/` explain and
illustrate; they do not redefine the requirements here. The key words MUST,
MUST NOT, REQUIRED, SHOULD, SHOULD NOT, MAY, and OPTIONAL are to be interpreted
as described in RFC 2119 and RFC 8174.

---

## 1. Purpose and scope

### 1.1 Purpose

LSI defines a portable, scriptable installation lifecycle for Linux
applications. It allows an application author to describe, in one Lua script:

- where artifacts come from;
- which installation methods and scopes are supported;
- how files, desktop integration, services, and dependencies are installed;
- how the application is upgraded, repaired, rolled back, and uninstalled;
- how an installer is baked for offline or online use.

### 1.2 Scope

LSI defines:

- the authoring model (`installer.lua`);
- the runtime behavior of an installer;
- the installation record (`lsi-1`);
- method selection and update ownership;
- release discovery and artifact verification;
- the command-line and front-end contract;
- optional, authoring-only build orchestration.

LSI is Linux-first. The record and lifecycle are portable in principle, but
this version specifies Linux scopes, paths, methods, and package managers only.

### 1.3 Relationship to system package managers

LSI is an orchestration layer. It MUST NOT claim ownership of files owned by
`dpkg`, `rpm`, `pacman`, `apk`, `brew`, or another system package manager. When a
copy is package-managed, LSI MAY report available upgrades but MUST NOT modify
that copy.

### 1.4 Design principles

1. **Script once, install anywhere.** One script describes user, global, and
   staged installation.
2. **Prefer native.** Global installations prefer distribution packages over
   file copies.
3. **Userland first.** A user installation MUST NOT require root.
4. **No toolchains at install time.** The runtime installer MUST NOT require the
   application's compiler, interpreter, or build tools.
5. **Verified by default.** Artifacts are checked before installation.
6. **Ownership is explicit.** Every installation records its scope, method,
   owner, and update policy.
7. **Fail closed.** Ambiguity about ownership or integrity results in refusal,
   not silent modification.
8. **Idempotent.** Re-running an install or upgrade converges to the declared
   state.

---

## 2. Terminology

| Term | Meaning |
|---|---|
| **Installer script** | A Lua 5.1 file, conventionally `installer.lua`, that declares a product and its lifecycle. |
| **Product** | The top-level thing an installer installs. A product contains one or more components. |
| **Component** | A selectable unit of installation (for example a client, a TUI, or a library bundle). |
| **Source** | Where a component's artifacts are discovered (GitHub release, URL, path, git). |
| **Artifact** | A concrete downloadable or local file (tarball, deb, rpm, AppImage, wheel, jar, directory). |
| **Payload** | The artifact form the runtime consumes for a component. |
| **Scope** | `user`, `global`, or `staged`. |
| **Method** | The installation mechanism chosen for a scope: `tar`, `files`, `deb`, `rpm`, `pacman`, `apk`, `appimage`, `brew`, `native`, or `auto`. |
| **Adapter** | Declarative logic that installs a payload kind or language-specific layout. |
| **Record** | The `lsi-1` JSON document describing an installation. |
| **Registry** | An index of records for discovery, with locking. |
| **Update policy** | `self`, `package_manager`, `manual`, or `none`. |
| **Managed copy** | An installation owned by a system package manager. |
| **Front** | The user interface: console, GUI, silent, or test. |
| **Bake** | Producing a self-contained installer from a script. |
| **Pipeline** | Optional authoring/CI build steps declared in the script. |

---

## 3. Conformance

An implementation declares one or more conformance levels:

- **Core**: console front, `run`, `build`, user and staged scopes, tar payloads,
  GitHub provider, `lsi-1` record, self/manual/none update policy.
- **Native**: Core plus global scope, native package generation or installation,
  and package-manager ownership detection.
- **GUI**: Core plus a graphical front and automatic front selection.
- **Polyglot**: Core plus the adapters listed in section 8.
- **Pipeline**: Core plus authoring-only build orchestration.

An implementation MUST support the record format, method selection, verification,
and lifecycle semantics it claims. An implementation MAY add providers, methods,
adapters, and optional script constructs. Unknown record fields MUST be ignored.
Unknown methods MUST produce an error, not a silent fallback.

---

## 4. Architecture

### 4.1 Authoring and runtime

LSI has two distinct execution contexts:

1. **Authoring/CI.** `lsinst package` and `lsinst release` MAY run the optional
   pipeline, producing application artifacts.
2. **Runtime.** `lsinst run` and a baked installer execute the lifecycle against
   the target machine.

The runtime installer MUST NOT execute pipeline steps.

### 4.2 Compiler and launcher

`lsinst build` bakes a self-contained installer. The launcher is a static
executable that embeds, at minimum, the runtime and the script. A conforming
Linux build SHOULD embed:

- a console runtime (no cgo);
- a GUI runtime (go-fltk, cgo) when the implementation provides GUI;
- the Lua script and declared assets.

At launch the launcher selects a front. If GUI initialization fails, it MUST fall
back to the console front with a diagnostic.

### 4.3 Fronts

A front MUST provide:

- display of pages and fields;
- component selection;
- directory selection;
- confirmation and cancellation;
- progress and log display;
- errors and dependency advice.

The console front is REQUIRED. The GUI front is OPTIONAL. A silent front MUST
accept defaults and MUST NOT prompt.

### 4.4 Host and Lua

Lua scripts execute in a sandbox. The host mediates all network, filesystem,
process, and privilege operations. The runtime MUST NOT expose raw `io`, `os`,
`package`, `debug`, dynamic library loading, or unrestricted process execution to
scripts.

The reference implementation uses Lua 5.1 via `github.com/waypointmu/gopher-lua`.
A compatible implementation MAY use another Lua 5.1 runtime if observable
behavior matches this specification.

### 4.5 Capabilities

A script MUST declare the capabilities it uses before the lifecycle runs. The
host MUST refuse undeclared capabilities.

| Capability | Grants |
|---|---|
| `network` | Fetch release metadata and artifacts. |
| `filesystem` | Read/write within staging and declared install paths. |
| `process` | Run declared toolchain or helper commands as argv. |
| `privilege` | Request elevation for a declared privileged step. |
| `package-manager` | Invoke a supported package manager or generate native packages. |

Capabilities are declared in the script metadata or per component. A GUI front
MUST show elevated steps before they happen.

---

## 5. Script model

### 5.1 File and dialect

An installer script is a UTF-8 Lua 5.1 file. The conventional name is
`installer.lua`. The script MUST declare `installer.meta` and at least one
component.

### 5.2 Execution phases

A script executes in three phases:

1. **Declaration.** Top-level calls register metadata, components, pages, hooks,
   adapters, and capabilities. Declaration MUST NOT perform installation.
2. **Resolution.** Hooks and built-in logic select the release, artifact, scope,
   method, and target paths.
3. **Action.** Lifecycle hooks perform fetch, verify, install, upgrade, repair,
   uninstall, and migration.

The host MUST reject an action attempted during declaration except for pure
queries (for example reading the detected session kind).

### 5.3 Required declarations

```lua
installer.meta{
  id = "com.example.app",          -- stable, reverse-DNS or vendor/name
  name = "Example App",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com",
  capabilities = { "network", "filesystem", "process", "package-manager" },
}

installer.layout{ kind = "xdg" }   -- optional; the user-scope default
installer.component{ id = "app", source = {...}, payload = {...}, install = {...} }
```

Read more: [SCRIPTING.md](SCRIPTING.md) for the authoring model and
[METHODS.md](METHODS.md) for layout presets.

`installer.meta` fields:

| Field | Required | Meaning |
|---|---|---|
| `id` | MUST | Stable identifier used in the record and registry. |
| `name` | MUST | Human-readable name. |
| `version` | MUST | Version of the product described by this script. |
| `license` | SHOULD | SPDX expression for the installed application. |
| `homepage` | SHOULD | Project URL. |
| `summary` | MAY | One-line description. |
| `short` | MAY | Short application name used by `{app}` in layouts. |
| `capabilities` | MUST | Capabilities used by the script. |
| `platforms` | MAY | Supported OS/architecture pairs. |

### 5.4 Pages

Pages are declarative. The implementation provides standard pages and MAY allow
custom pages. Standard page identifiers:

`welcome`, `license`, `scope`, `components`, `directory`, `options`, `review`,
`progress`, `finish`, `uninstall`, `upgrade`.

The order declared by the script SHOULD be honored. A page MAY be skipped when
its information is already supplied by flags or unattended mode.

### 5.5 Hooks

Hooks are registered with `installer.on(name, function(ctx) ... end)`. Hooks MAY
be declared for the product or a component. A component hook runs within that
component's action; product hooks run once around the whole operation.

| Hook | Required | Default behavior |
|---|---|---|
| `probe` | MAY | Detect existing record and ownership. |
| `resolve` | MAY | Use declared source and channel. |
| `fetch` | MAY | Download the selected artifact. |
| `verify` | MAY | Check checksum and optional signature. |
| `pre_install` | MAY | No-op. |
| `install` | SHOULD | Apply declared file and integration actions. |
| `post_install` | MAY | No-op. |
| `pre_upgrade` | MAY | Warn about running processes. |
| `upgrade` | MAY | Same as install with upgrade context. |
| `post_upgrade` | MAY | No-op. |
| `migrate` | MAY | No-op; receives previous and next versions. |
| `repair` | MAY | Re-apply declared files. |
| `pre_uninstall` | MAY | No-op. |
| `uninstall` | SHOULD | Remove recorded files and integration. |
| `post_uninstall` | MAY | No-op. |
| `verify_install` | MAY | Check recorded files exist and match. |

A hook MUST be idempotent or MUST document why it is not. A hook that fails MUST
abort the operation unless the script explicitly marks it non-fatal.

### 5.6 Embedded assets and external commands

LSI's control language is Lua. It can embed arbitrary files and run external
tools, including shell scripts, at any lifecycle step. Shell is an optional tool,
not a second control language.

```lua
installer.assets{
  { key = "pre-install-script", path = "scripts/pre-install.sh", mode = "0755" },
  { key = "post-install-script", path = "scripts/post-install.sh", mode = "0755" },
  { key = "default-config", path = "data/default.conf" },
}

installer.on("pre_install", function(ctx)
  ctx:run{
    argv = { "/bin/sh", ctx:asset("pre-install-script") },
    capability = "process",
    timeout = "30s",
  }
end)

installer.component{
  id = "app",
  install = {
    binary = { from = "app", to = "bin/app" },
    files = {
      { from = "scripts/maintenance.sh", to = "share/app/maintenance.sh", mode = "0755" },
    },
  },
}
```

Read more: [SCRIPTING.md](SCRIPTING.md#embedded-assets-and-external-commands),
[SECURITY.md](SECURITY.md#external-commands-and-embedded-scripts), and
[ADAPTERS.md](ADAPTERS.md#files).

Installer assets are helper files used by the installer itself. They are not
installed into the target unless an install action says so. Files that should be
installed — maintenance scripts, wrappers, templates, data — are declared with
the `files` install action or another adapter. A package maker may ship both in
one installer.

- Assets MAY be scripts, binaries, templates, or data files.
- In `lsinst run`, assets resolve relative to the script directory. In a baked
  installer, they are embedded, hashed, and extracted to a private temporary
  directory with mode `0700`.
- An asset downloaded at runtime MUST be verified like any other artifact.
- `key` SHOULD be provided and MUST be unique within the installer. It MUST NOT
  contain `/`.
- If `key` is omitted, the asset path is used as its key.
- Asset paths SHOULD be unique within the installer.
- `ctx:asset(name)` returns the absolute path to the asset. It matches an exact
  key first, then an exact path.
- External commands MUST use argv arrays. Shell strings and interpolation are
  forbidden.
- Running a shell script MUST use an explicit interpreter (`/bin/sh`,
  `/bin/bash`, or another declared tool) or an executable asset with a shebang.
- The `process` capability is REQUIRED.
- A nonzero exit status MUST abort the step unless `allow_failure` is true.
- The host MUST enforce a timeout and bound captured output.
- Commands run as the invoking user. Privileged commands MUST use
  `ctx:elevate`.
- The runtime MUST NOT require a shell for its own operation.

---

## 6. Product and component model

A product contains one or more components. A component MUST have a stable `id`
and either a `source` or a local `payload`.

```lua
installer.component{
  id = "client",
  title = "Desktop client",
  default = true,
  source = {
    provider = "github",
    repo = "example/myapp",
    channels = { stable = "v*-rel", beta = "v*-beta*", alpha = "v*-alpha*" },
    asset = "myapp-%s-linux-%s.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = {
    binary = { from = "myapp", to = "bin/myapp" },
    desktop = { file = "myapp.desktop", icon = "myapp.png" },
  },
  requires = {
    commands = { "sh" },
    packages = { debian = { "libgtk-3-0" }, fedora = { "gtk3" } },
  },
  update = { policy = "auto" },
}
```

Read more: [SCRIPTING.md](SCRIPTING.md#components),
[RELEASES.md](RELEASES.md), and [ADAPTERS.md](ADAPTERS.md).

Components are selectable. Dependencies between components are expressed with
`requires_components`. The implementation MUST install selected components in
dependency order and MUST omit unselected components from the record.

---

## 7. Sources and release resolution

### 7.1 Providers

A conforming Core implementation MUST support `github`. Other provider names are
reserved: `gitlab`, `gitea`, `url`, `path`, `git`, `static`.

A provider definition MUST identify:

- the repository or location;
- the channel mapping;
- the asset naming rule (unless a direct URL is given);
- the checksum source;
- optional signature source.

### 7.2 Channels

Default channels:

| Channel | Meaning |
|---|---|
| `stable` | Final releases only. |
| `beta` | Beta and final releases. |
| `alpha` | Alpha, beta, and final releases. |
| `newest` | Newest, including prereleases. |

The script MAY define other channel patterns. For GitHub, final releases SHOULD
use a `-rel` suffix or a non-prerelease flag; prereleases use `alpha`, `beta`, or
another prerelease identifier. Version comparison MUST be semantic versioning.

### 7.3 Asset selection

The asset template MUST be deterministic for a platform and version. The
implementation MUST substitute at least:

- `%s` for version (first occurrence);
- `%s` for platform label (second occurrence), or named placeholders
  `{version}`, `{os}`, `{arch}`, `{libc}`, `{distro}`.

Named placeholders are RECOMMENDED. If no asset matches, the installer MUST fail
with an actionable message listing available assets.

### 7.4 Checksums and signatures

For a remote artifact, a checksum MUST be obtained from the release metadata or a
checksum file named by the script. The installer MUST verify the digest before
unpacking or installing. If no checksum is available, the installer MUST refuse
unless the user passes `--allow-unverified`; using that flag MUST produce a
warning and MUST be recorded.

An implementation MAY require a detached signature over the checksum file. A
required signature that fails MUST abort installation. Signatures are optional in
LSI 1.0.

### 7.5 Caching and offline operation

The implementation SHOULD cache release metadata and artifacts under the user
cache directory, keyed by origin and digest. `--offline` MUST prevent network
access and MUST use only cached artifacts that verify. Rate-limit responses MUST
fall back to the release feed where the provider supports it.

---

## 8. Payloads and adapters

### 8.1 Payload kinds

A payload MUST declare one of:

`archive`, `dir`, `files`, `binary`, `deb`, `rpm`, `pacman`, `apk`, `appimage`,
`wheel`, `npm`, `jar`, `git`.

### 8.2 Adapters

An adapter converts a payload into installed files and integration. A conforming
Polyglot implementation MUST provide the adapters it claims. The following
adapters are defined:

| Adapter | Purpose |
|---|---|
| `binary` | Install executables, completion, and manual pages. |
| `files` | Install arbitrary files or directories with explicit destinations and modes. |
| `python` | Create a virtual environment, install a wheel/sdist, install an entry wrapper. |
| `node` | Install a Node application layout and wrapper. |
| `electron` | Install a bundled Electron application and desktop integration. |
| `java` | Install a JAR and a JRE-checking wrapper. |
| `assets` | Install a directory tree, launcher, and data layout. |
| `libs` | Install shared libraries and run a loader cache update where appropriate. |
| `desktop` | Install `.desktop` files and refresh the desktop database. |
| `icon` | Install icons into the correct size directories and refresh the cache. |
| `man` | Install manual pages. |
| `completion` | Install shell completion. |
| `service` | Install and manage systemd user or system units. |
| `path` | Add or remove a managed PATH block in a user profile (section 10.4). |
| `env` | Add or remove environment variables in a shell profile. |
| `mime` | Install MIME definitions and refresh the database. |
| `udev` | Install udev rules and refresh. |

Adapters MUST be declarative or host-mediated. An adapter MUST NOT run a shell
string. A command it runs MUST be an argv array.

### 8.3 Runtime dependencies

Dependency handling is **detect and advise**. The installer MUST report missing
commands, runtime versions, shared libraries, and distro packages, with the exact
per-distro installation commands. The installer MUST NOT install dependencies by
default. A script MAY offer an explicit optional action to install packages; the
user MUST confirm it.

Bundled runtimes are permitted only as an explicit component choice.

---

## 9. Scope and method selection

### 9.1 Scopes

| Scope | Default layout | Privilege |
|---|---|---|
| `user` | `xdg` | none |
| `global` | `fhs` for files; `native` for packages | required for writes |
| `staged` | `--root` | none; produces a tree |

A user-scope installation MUST NOT require root and MUST NOT write outside the
user's home or directories explicitly selected by the user. The actual
directories are resolved by the layout model in section 10 and recorded in the
`lsi-1` record.

### 9.2 Methods

| Method | Meaning |
|---|---|
| `auto` | Let the implementation select by precedence. |
| `tar` | Unpack an archive and install files into the prefix. |
| `files` | Copy a staged tree into the prefix. |
| `deb` | Install a Debian package. |
| `rpm` | Install an RPM package. |
| `pacman` | Install an Arch package. |
| `apk` | Install an Alpine package. |
| `appimage` | Install a self-contained AppImage and integration. |
| `brew` | Use Homebrew on Linux. |
| `native` | Let the implementation build or select a native package. |

### 9.3 Precedence

When `method = "auto"`:

**User scope:**

1. `appimage` or another self-contained payload explicitly offered as default.
2. `tar`.
3. A language adapter (`python`, `node`, `java`) when the payload requires it.
4. `files`.

**Global scope:**

1. A published native package for the detected distribution
   (`deb` on Debian/Ubuntu, `rpm` on Fedora/RHEL/openSUSE, `pacman` on Arch,
   `apk` on Alpine).
2. `native`, meaning build a native package from the payload with the embedded
   package generator and install it.
3. `files` into `/usr/local`, only when explicitly selected or when native
   packaging is unavailable.

**Managed copies:** if ownership detection finds a system package manager, the
installer MUST NOT write files and MUST record `managed_by`.

### 9.4 Ownership detection

The implementation MUST detect ownership from both the record and the system
package database. At minimum:

- `dpkg-query -S` for Debian-family paths;
- `rpm -qf` for RPM-family paths;
- `pacman -Qo` for Arch paths;
- Homebrew Cellar paths;
- a record with `managed_by` set.

If detection is ambiguous, the implementation MUST refuse to overwrite and MUST
explain how to resolve it.

---

## 10. Installation layout

### 10.1 Layout model

A script SHOULD declare an installation layout with `installer.layout`. The
layout resolves purpose directories; every directory MAY be overridden by the
script or by CLI flags. The resolved absolute paths are recorded.

```lua
installer.layout{
  kind = "xdg",
  bin = "$XDG_BIN_HOME",
  data = "$XDG_DATA_HOME/example",
  lib = "$XDG_DATA_HOME/example/lib",
}
```

Read more: [METHODS.md](METHODS.md#layout-presets) and
[PATH.md](PATH.md) for PATH integration.

| Field | Meaning |
|---|---|
| `kind` | `xdg`, `home-bin`, `opt`, `fhs`, `native`, `staged`, or `custom`. |
| `home` | App-specific home, used by `home-bin`. |
| `prefix` | Prefix for `fhs` or custom layouts. |
| `bin`, `lib`, `data`, `config`, `state`, `cache`, `opt` | Purpose directories. |

Placeholders: `{app}`, `{home}`, `{prefix}`, `$HOME`, and the `$XDG_*`
variables. Expansion MUST NOT consult arbitrary environment variables. A path
that contains `:`, a newline, or a control character MUST be rejected. After
expansion a path MUST be absolute and MUST NOT contain `..`.

Preset defaults:

| Kind | `bin` | `data` | `config` | `state` | `cache` | `lib` | `opt` |
|---|---|---|---|---|---|---|---|
| `xdg` | `$XDG_BIN_HOME` or `~/.local/bin` | `$XDG_DATA_HOME/{app}` | `$XDG_CONFIG_HOME/{app}` | `$XDG_STATE_HOME/{app}` | `$XDG_CACHE_HOME/{app}` | `$XDG_DATA_HOME/{app}/lib` | `~/.local/opt/{app}` |
| `home-bin` | `~/bin` | `{home}` | `{home}` | `{home}` | `$XDG_CACHE_HOME/{app}` | `{home}/lib` | `{home}` |
| `opt` | `$XDG_BIN_HOME` or `~/.local/bin` (wrapper) | `$XDG_DATA_HOME/{app}` | `$XDG_CONFIG_HOME/{app}` | `$XDG_STATE_HOME/{app}` | `$XDG_CACHE_HOME/{app}` | `$XDG_DATA_HOME/{app}/lib` | `~/.local/opt/{app}` |
| `fhs` | `/usr/local/bin` | `/usr/local/share/{app}` | `/usr/local/etc/{app}` | `/var/lib/{app}` | `/var/cache/{app}` | `/usr/local/lib/{app}` | `/opt/{app}` |
| `native` | `/usr/bin` | `/usr/share/{app}` | `/etc/{app}` | `/var/lib/{app}` | `/var/cache/{app}` | `/usr/lib/{app}` | `/opt/{app}` |
| `staged` | under `--root` | under `--root` | under `--root` | under `--root` | under `--root` | under `--root` | under `--root` |
| `custom` | explicit | explicit | optional | optional | optional | optional | optional |

`{app}` is `installer.meta.short` when set, else the last component of
`installer.meta.id` (the part after the last `.` or `/`).

Precedence:

1. CLI directory flags (`--bindir`, `--libdir`, `--datadir`, `--configdir`,
   `--statedir`, `--cachedir`, `--prefix`, `--layout`).
2. Explicit directories in `installer.layout`.
3. The selected preset.
4. The built-in default: `xdg` for user scope, `fhs`/`native` for global.

A `custom` layout MUST provide `bin` and `data`; other directories default to the
`xdg` preset.

### 10.2 User layouts

| Kind | Typical use |
|---|---|
| `xdg` | New CLI and GUI applications. Binaries in `$XDG_BIN_HOME` or `~/.local/bin`; data/config/state/cache under XDG. |
| `home-bin` | Existing tools that use `~/bin` and an app-specific home, such as mytool's `~/bin/mytool` and `~/.mytool/lib/mytool`. |
| `opt` | Self-contained applications, Electron apps, and games under `~/.local/opt/{app}` with a small wrapper in the bin directory. |
| `custom` | Anything else, with explicit directories. |

`home-bin` does not imply that `~/bin` is on `PATH`. Section 10.4 and
[PATH.md](PATH.md) define the detection and offer.

### 10.3 Global layouts

| Kind | Use |
|---|---|
| `fhs` | File installs under `/usr/local`. |
| `native` | Distribution packages under `/usr`; the package manager owns the files. |
| `staged` | CI and packaging into `--root`. |

A global native install MUST be owned by the distribution package manager. A
global file install MUST use `fhs` and MUST NOT claim ownership of native
package paths.

### 10.4 User PATH integration

When a user-scope component installs a command into a `bin` directory, the
runtime MUST determine whether that directory is reachable on `PATH`.

- It MUST check the current `PATH` and the content of the target profile.
- If the directory is absent, it MUST offer to add a managed block to the
  appropriate user profile.
- In unattended mode (`--yes`), it MUST add the block unless `--no-add-path` is
  given. `--add-path` forces the offer/action; `--no-add-path` suppresses it.
- It MUST detect the login shell from the user database and the current shell
  from the parent process or `$SHELL`. Target shell precedence is `--shell`, then
  the current shell, then the login shell.
- It MUST select a profile appropriate to the shell, as defined in
  [PATH.md](PATH.md).
- It MUST NOT edit `/etc` or any file not owned by the user for a user-scope
  installation.
- It MUST use a marked, idempotent block; MUST preserve the file mode and
  newline style; MUST write atomically; and MUST quote the directory safely.
- It MUST follow a symlinked profile to its target and keep the symlink.
- It MUST record each change in `integration.path_entries` with the directory,
  shell, profile, marker, digest, whether it created the file, a backup path, and
  a status.
- It MUST NOT source the user's profile automatically during installation.
- If the shell is unknown, the profile is not writable, or the directory is
  already present, it MUST NOT fail the installation; it MUST report the result
  and print the exact line to add.
- Uninstall MUST remove only the managed block. If the runtime created the file
  and it contains nothing else, it MAY remove the file. If the user edited the
  block, the runtime MUST leave it and report the lines.
- `--dry-run` MUST print the block and target profile without writing.

### 10.5 Integration rules

- Desktop files MUST set an absolute `Exec` path unless the program is on PATH
  by design.
- Desktop files MUST have `Type=Application`, `Name`, and `Exec`. The runtime
  MUST validate those keys and SHOULD run `desktop-file-validate` when it is
  available. An invalid desktop file MUST fail installation.
- When rewriting `Exec`, the runtime MUST preserve trailing arguments and field
  codes such as `%U`, `%F`, `%u`, and `%f`.
- Icon caches and desktop databases MUST be refreshed when their tools exist;
  missing tools MUST NOT fail installation.
- Service installation MUST use `systemctl --user` for user scope and the system
  manager for global scope. Unit files MUST use absolute executable paths.
- PATH and environment modifications MUST be reversible and recorded.

---

## 11. LSI Record v1

### 11.1 Requirement

Every successful installation, upgrade, repair, or rollback MUST write an
`lsi-1` record atomically before it is reported as complete. The record MUST be
removed only after a successful uninstall or rollback.

### 11.2 Locations

| Scope | Canonical record | Registry |
|---|---|---|
| `user` | `$XDG_STATE_HOME/lsinst/records/<app>.json` | `$XDG_STATE_HOME/lsinst/registry.json` |
| `global` | `/var/lib/lsinst/records/<app>.json` | `/var/lib/lsinst/registry.json` |
| `staged` | `<root>/var/lib/lsinst/records/<app>.json` | `<root>/var/lib/lsinst/registry.json` |

`<app>` is a filesystem-safe encoding of the application identifier. The registry
MUST be protected by a lock and replaced atomically. A record MAY also be
published in the installation prefix for the application to read, but the
canonical copy is above. The user state directory MAY be overridden with
`LSINST_STATE_HOME`; the default is the XDG state location.

### 11.3 Schema

```json
{
  "format": "lsi-1",
  "app": "com.example.app",
  "name": "Example App",
  "version": "1.2.3",
  "scope": "user",
  "method": "tar",
  "managed_by": null,
  "update_policy": "self",
  "channel": "stable",
  "prefix": "/home/user/.local",
  "layout": "xdg",
  "paths": {
    "bin": "/home/user/.local/bin",
    "data": "/home/user/.local/share/example",
    "config": "/home/user/.config/example",
    "state": "/home/user/.local/state/example",
    "cache": "/home/user/.cache/example",
    "lib": "/home/user/.local/share/example/lib"
  },
  "source": {
    "provider": "github",
    "repo": "example/app",
    "tag": "v1.2.3-rel",
    "asset": "app-1.2.3-linux-amd64.tar.gz",
    "sha256": "..."
  },
  "components": [
    { "id": "app", "version": "1.2.3" }
  ],
  "files": [
    {
      "type": "file",
      "path": "/home/user/.local/bin/app",
      "sha256": "...",
      "mode": "0755",
      "size": 12345
    }
  ],
  "integration": {
    "desktop": ["/home/user/.local/share/applications/app.desktop"],
    "icons": ["/home/user/.local/share/icons/hicolor/256x256/apps/app.png"],
    "services": [],
    "path_entries": [
      {
        "dir": "/home/user/.local/bin",
        "shell": "zsh",
        "profile": "/home/user/.zprofile",
        "marker": "lsinst path",
        "digest": "sha256:...",
        "created_file": false,
        "backup": "/home/user/.local/state/lsinst/backups/example.zprofile.bak",
        "status": "added"
      }
    ],
    "env": []
  },
  "created_at": "2026-12-11T00:00:00Z",
  "updated_at": "2026-12-11T00:00:00Z",
  "generator": "lsinst 1.0.0"
}
```

Read more: [METHODS.md](METHODS.md#method-layout-and-ownership-in-the-record),
[UPGRADES.md](UPGRADES.md), and [PATH.md](PATH.md) for the PATH fields.

Fields:

| Field | Required | Notes |
|---|---|---|
| `format` | MUST | Exactly `lsi-1`. |
| `app` | MUST | Matches `installer.meta.id`. |
| `name` | MUST | Human-readable name. |
| `version` | MUST | Installed version. |
| `scope` | MUST | `user`, `global`, or `staged`. |
| `method` | MUST | The method actually used. |
| `managed_by` | MUST | `null` or a package manager identifier. |
| `update_policy` | MUST | `self`, `package_manager`, `manual`, or `none`. |
| `channel` | SHOULD | Channel used for the installation. |
| `selection` | MAY | The choices made: `components`, `options`, `add_path`, and `offered_components` (ids of the components the installer offered then, chosen or not; an update adds new defaults not listed there, and when absent only `components` count as offered). Readers MUST ignore fields they do not know. |
| `prefix` | MUST | Installation prefix for file methods. |
| `layout` | SHOULD | Layout preset used (`xdg`, `home-bin`, `opt`, `fhs`, `native`, `staged`, `custom`). |
| `paths` | MUST | Resolved purpose directories. |
| `source` | SHOULD | Provenance of the installed artifact. |
| `components` | MUST | Selected components and versions. |
| `files` | MUST for file methods | Absolute paths, digests, modes. MAY be omitted for package-managed copies. |
| `integration` | SHOULD | Installed integration entries. |
| `created_at` | MUST | RFC 3339 timestamp. |
| `updated_at` | MUST | RFC 3339 timestamp. |
| `generator` | SHOULD | Implementation and version. |
| `previous` | MAY | Previous version and source for rollback. |

`files[].type` is `file`, `symlink`, or `dir`. A symlink MUST include `target`.
Paths MUST be absolute and normalized. File digests MUST be SHA-256.

`integration.path_entries[]` entries MUST include `dir`, `shell`, `profile`,
`marker`, `digest`, `created_file`, and `status`. `backup` is RECOMMENDED.
`status` is one of `added`, `already_present`, `declined`, `unsupported`, or
`failed`.

### 11.4 Atomicity

A record write MUST use a temporary file in the same directory, flush it, and
rename it over the destination. A registry update MUST hold an exclusive lock.

---

## 12. Lifecycle

### 12.1 Operation mode

The context exposes `ctx.mode`:

`install`, `upgrade`, `downgrade`, `repair`, `uninstall`, `check`, `rollback`.

### 12.2 Fresh install

1. `probe`: detect existing record and ownership.
2. Show pages and collect scope, components, directory, and options.
3. `resolve`: select release, artifact, method, and paths.
4. `fetch` and `verify`.
5. `pre_install`.
6. `install`: apply files and integration.
7. `post_install`.
8. `verify_install`.
9. Write the record and registry.
10. Finish page.

### 12.3 Upgrade

1. `probe` and compare versions.
2. If policy is `package_manager`, report and stop.
3. `resolve`, `fetch`, `verify`.
4. `pre_upgrade`: warn about or stop running processes.
5. Stage the new tree. Do not delete the old tree yet.
6. Apply the upgrade; replace files atomically where possible.
7. `migrate` when the previous version differs.
8. `post_upgrade`.
9. `verify_install`.
10. Write the new record, keeping `previous` for rollback.
11. Finish or restart notice.

A running executable SHOULD be replaceable by rename on Linux. The script SHOULD
declare whether a restart is required.

### 12.4 Repair

`repair` verifies recorded files and re-applies missing or modified ones from the
recorded source when available. It MUST NOT silently install a different version.

### 12.5 Uninstall

1. `pre_uninstall`.
2. Refuse when `managed_by` is set; advise the package manager command.
3. Remove managed PATH blocks recorded in `integration.path_entries`, leaving
   user edits and any block whose digest no longer matches.
4. Remove recorded files and integration, in reverse dependency order.
5. Remove empty directories created by the installation.
6. `post_uninstall`.
7. Remove the record and registry entry.
8. User data and configuration MUST be preserved unless the user explicitly
   requests removal.

### 12.6 Rollback

The implementation MUST keep enough information to restore the previous version
after an upgrade (`previous` in the record, or a kept tree). Rollback MUST be
refused when the current copy is package-managed. Rollback MUST write a new record
with the restored version.

### 12.7 Idempotency

Re-running `install` with the same version and options SHOULD verify and converge,
not duplicate. Re-running `uninstall` on an absent record SHOULD succeed with a
clear message.

---

## 13. Update policy

### 13.1 Values

| Policy | Who may change the installation |
|---|---|
| `self` | The application or `lsinst update`. |
| `package_manager` | Only the owning package manager. |
| `manual` | The user, by downloading and running the installer. |
| `none` | Nobody; pinned. |

### 13.2 Derivation

When `update.policy = "auto"` or omitted:

1. If `managed_by` is not null, use `package_manager`.
2. Else if scope is `user`, use `self`.
3. Else if scope is `global` and method is a native package method, use
   `package_manager`.
4. Else if scope is `global` and method is `files`, use `manual` unless the script
   explicitly sets `self`.
5. Else use `manual`.

A script MAY choose a stricter policy but SHOULD NOT choose `self` for a
package-managed copy.

### 13.3 Checking

`lsinst check` MUST:

- read the record;
- refuse `none`;
- resolve the newest release for the recorded channel;
- compare semantically;
- return current version, latest version, whether an update exists, the policy,
  and the exact next action.

It MUST NOT modify the installation.

### 13.4 Applying

`lsinst update` MUST:

- refuse when policy is `package_manager`, `manual`, or `none`, printing the
  correct action;
- require `--yes` or interactive confirmation;
- fetch and verify before changing anything;
- follow the upgrade lifecycle;
- update the record.

For `package_manager`, the reported action MUST use the correct command for the
detected manager (for example `sudo apt install --only-upgrade <name>`,
`sudo dnf upgrade <name>`, `sudo pacman -Syu <name>`, `brew upgrade <name>`).

For `manual`, the reported action MUST include the release page and artifact name.

---

## 14. Optional pipeline

### 14.1 Purpose

`installer.pipeline` describes authoring/CI build steps. It is not part of the
runtime installer.

### 14.2 Rules

- Pipeline steps MUST run only for `lsinst package` and `lsinst release`.
- A baked installer MUST NOT contain pipeline steps by default.
- Steps MUST be argv arrays. Shell strings are forbidden. To run a shell script,
  invoke the interpreter explicitly, for example
  `{ "run": { "/bin/sh", "scripts/build.sh" } }`.
- `workdir` MUST be within the script directory or a declared source checkout.
- `outputs` MUST exist after the steps and MUST be hashed and recorded.
- `--offline` MUST prevent network access.
- Failures MUST abort packaging.

Example:

```lua
installer.pipeline{
  steps = {
    { run = { "cargo", "build", "--release" }, workdir = "src" },
    { run = { "npm", "ci" }, workdir = "ui" },
  },
  outputs = { "src/target/release/app", "ui/dist" },
}
```

Read more: [BUILD-PIPELINE.md](BUILD-PIPELINE.md) and
[SECURITY.md](SECURITY.md#external-commands-and-embedded-scripts).

---

## 15. CLI contract

### 15.1 Commands

| Command | Purpose |
|---|---|
| `lsinst run SCRIPT` | Run the installer from source. |
| `lsinst build SCRIPT -o OUT` | Bake a self-contained installer. |
| `lsinst package SCRIPT` | Run the pipeline and produce application artifacts. |
| `lsinst release SCRIPT` | Package, bake, and write checksums. |
| `lsinst check --app ID` | Report available upgrades. |
| `lsinst update --app ID` | Apply an upgrade when policy allows. |
| `lsinst uninstall --app ID` | Uninstall when ownership allows. |
| `lsinst rollback --app ID` | Restore the previous version. |
| `lsinst repair --app ID` | Repair recorded files. |
| `lsinst record --app ID` | Print the record. |
| `lsinst list` | List recorded installations. |
| `lsinst doctor SCRIPT` | Detect dependencies and environment. |
| `lsinst plan SCRIPT` | Print the resolved plan without acting. |
| `lsinst version` | Print the version. |

### 15.2 Common flags

`--scope user|global`, `--method METHOD`, `--prefix DIR`, `--root DIR`,
`--channel NAME`, `--version VERSION`, `--front auto|console|gui|silent`,
`--yes`, `--dry-run`, `--offline`, `--allow-unverified`, `--json`, `--log-file`,
`--no-color`.

Layout flags: `--layout KIND`, `--bindir DIR`, `--libdir DIR`, `--datadir DIR`,
`--configdir DIR`, `--statedir DIR`, `--cachedir DIR`.

PATH flags: `--add-path`, `--no-add-path`,
`--path-target login|rc|both|file|auto`, `--path-profile FILE`, `--shell NAME`.

For baking and packaging: `-o OUT` names a baked installer; `--format LIST`
selects outputs such as `tar`, `deb`, `rpm`, `pacman`, or `apk`; `--out DIR`
selects the output directory; `--skip-pipeline` uses existing artifacts without
running the optional pipeline.

### 15.3 Front selection

`--front` overrides detection. `auto` MUST select GUI when:

- an interactive terminal or desktop launch is present;
- a graphical session is available (`DISPLAY` or `WAYLAND_DISPLAY`, with a
  graphical logind session where available);
- a GUI front is available and initializes.

Otherwise `auto` MUST select console. Non-interactive, `--yes`, or `CI` MUST NOT
prompt.

### 15.4 Exit codes

| Code | Meaning |
|---|---|
| 0 | Success. |
| 1 | General failure. |
| 2 | Usage error. |
| 3 | Cancelled by the user. |
| 4 | Verification failure. |
| 5 | Permission or privilege failure. |
| 6 | Unsupported platform, method, or payload. |
| 7 | Missing dependency. |
| 8 | Update policy forbids the operation. |
| 9 | Rollback failure. |
| 10 | Network failure. |

---

## 16. Errors, logs, and privacy

- Errors MUST name the failed step and the useful next action.
- Logs SHOULD be written to the user cache or a path requested with `--log-file`.
- Logs MUST redact secrets, tokens, passwords, and private keys.
- `--json` output MUST be machine-readable and stable within a major version.
- `--dry-run` MUST perform resolution and verification without modifying the
  installation.

---

## 17. Security requirements

1. Remote artifacts MUST use HTTPS. Plain HTTP is permitted only for loopback or
   with an explicit override.
2. Checksums MUST be verified before use.
3. Archive extraction MUST reject absolute paths, `..` traversal, symlink
   escapes, hardlink escapes, and device nodes. Size and entry counts MUST be
   bounded.
4. Lua MUST run sandboxed with declared capabilities and instruction, memory, and
   wall-clock limits.
5. Privileged actions MUST use argv arrays, never shell strings. The implementation
   MUST NOT run the Lua interpreter as root.
6. Global writes MUST use the system package manager or an explicit elevation
   helper (`sudo` or `pkexec`). Elevation MUST be requested for the smallest
   possible action.
7. A managed copy MUST NOT be overwritten.
8. Records and registries MUST be written atomically under a lock.
9. The implementation SHOULD support detached signatures over checksum files and
   MUST fail closed when a required signature is invalid.
10. Environment variables that change trust boundaries MUST be ignored in
    privileged contexts.
11. PATH integration MUST edit only user-owned profiles, use a marked atomic
    block, quote the directory safely, follow symlinks to their target, and
    MUST NOT run with elevated privileges.
12. External commands and embedded scripts MUST use argv arrays, run as the
    invoking user, and come from a verified installer or a verified artifact.
    Output MUST be bounded and timeouts enforced. Shell scripts MUST be invoked
    through an explicit interpreter or a shebang.

---

## 18. Extensibility

An implementation MAY support:

- additional providers;
- additional payload kinds and adapters;
- compiled-in host modules;
- external helper tools declared by name, argv, and expected digest;
- custom pages and fields.

Extensions MUST NOT weaken the security requirements. Dynamic native plugins
loaded from an installer script are forbidden in LSI 1.0.

---

## 19. Compatibility

- LSI 1.x implementations MUST read `lsi-1` records and MUST ignore unknown
  fields.
- A breaking record change requires `lsi-2`.
- New hooks, pages, and adapters are additive; their absence MUST fall back to
  specified defaults.
- A script SHOULD declare the minimum implementation version it requires.

---

## Appendix A. Record JSON Schema

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://waypointmu.github.io/lsinst/lsi-1.schema.json",
  "title": "LSI Record v1",
  "type": "object",
  "required": ["format", "app", "name", "version", "scope", "method", "managed_by", "update_policy", "prefix", "paths", "components", "created_at", "updated_at"],
  "properties": {
    "format": { "const": "lsi-1" },
    "app": { "type": "string", "minLength": 1 },
    "name": { "type": "string", "minLength": 1 },
    "version": { "type": "string", "minLength": 1 },
    "scope": { "enum": ["user", "global", "staged"] },
    "method": { "enum": ["tar", "files", "deb", "rpm", "pacman", "apk", "appimage", "brew", "native"] },
    "managed_by": { "type": ["string", "null"] },
    "update_policy": { "enum": ["self", "package_manager", "manual", "none"] },
    "channel": { "type": "string" },
    "prefix": { "type": "string" },
    "layout": { "enum": ["xdg", "home-bin", "opt", "fhs", "native", "staged", "custom"] },
    "paths": { "type": "object", "additionalProperties": { "type": "string" } },
    "source": { "type": "object" },
    "components": { "type": "array", "items": { "type": "object" } },
    "files": { "type": "array", "items": { "type": "object" } },
    "integration": {
      "type": "object",
      "properties": {
        "path_entries": { "type": "array", "items": { "type": "object" } }
      }
    },
    "created_at": { "type": "string", "format": "date-time" },
    "updated_at": { "type": "string", "format": "date-time" },
    "generator": { "type": "string" },
    "previous": { "type": "object" }
  }
}
```

Read more: [SPEC.md](SPEC.md) section 11, [METHODS.md](METHODS.md#method-layout-and-ownership-in-the-record),
and [UPGRADES.md](UPGRADES.md).

## Appendix B. Hook context

| Field | Meaning |
|---|---|
| `ctx.mode` | Operation mode. |
| `ctx.scope` | `user`, `global`, or `staged`. |
| `ctx.method` | Selected method. |
| `ctx.managed_by` | Package manager that owns the copy, or nil. |
| `ctx.prefix` | Install prefix. |
| `ctx.layout` | Resolved layout kind. |
| `ctx.paths` | Resolved purpose directories. |
| `ctx.shell` | Target shell for PATH integration. |
| `ctx.path_profile` | Target profile for PATH integration, when resolved. |
| `ctx.version` | Version being installed. |
| `ctx.channel` | Channel being followed. |
| `ctx.previous` | Previous record, when upgrading. |
| `ctx.component` | Current component. |
| `ctx.front` | `console`, `gui`, `silent`, or `test`. |
| `ctx.dry_run` | Whether changes are suppressed. |

Context methods:

| Method | Purpose |
|---|---|
| `ctx:log(level, message)` | Emit a log line. |
| `ctx:ui()` | Front-specific prompts. |
| `ctx:asset(name)` | Return the absolute path to an embedded asset, matched by key first, then by path. |
| `ctx:download(spec)` | Fetch and verify an artifact. |
| `ctx:unpack(spec)` | Extract an archive into staging. |
| `ctx:install_files(actions)` | Apply file and integration actions. |
| `ctx:integrate_path(spec)` | Detect the shell/profile and add or remove a managed PATH block. |
| `ctx:remove_files(actions)` | Remove recorded files. |
| `ctx:run(spec)` | Run an argv command with declared capability. |
| `ctx:elevate(spec)` | Run one action with elevation. |
| `ctx:advise_dependencies(list)` | Report missing dependencies and commands. |
| `ctx:record()` | Read the current record. |

`ctx:run` accepts `argv` (required), `workdir`, `env`, `stdin`, `timeout`,
`allow_failure`, and `capability`. It runs the command as the invoking user and
returns its exit status and captured output.

## Appendix C. Method precedence

| Scope | Order |
|---|---|
| User | explicit method → appimage → tar → language adapter → files |
| Global | explicit method → published native package → native build → files |
| Managed | no writes; package manager only |

## Appendix D. Exit codes

See section 15.4.

## Appendix E. Minimal script

```lua
installer.meta{
  id = "com.example.hello",
  name = "Hello",
  version = "1.0.0",
  license = "MIT",
  capabilities = { "network", "filesystem" },
}

installer.component{
  id = "hello",
  source = {
    provider = "github",
    repo = "example/hello",
    channels = { stable = "v*-rel" },
    asset = "hello-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = { binary = { from = "hello", to = "bin/hello" } },
  update = { policy = "auto" },
}

installer.pages{ "welcome", "scope", "directory", "review", "progress", "finish" }
```

Read more: [SCRIPTING.md](SCRIPTING.md), [ADAPTERS.md](ADAPTERS.md), and
[METHODS.md](METHODS.md).

## Appendix F. Informative developer guidance

Application authors should read [DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md)
for recommended configuration, data, state, cache, plugin, and library search
paths. It is informative and does not change the normative requirements above.
