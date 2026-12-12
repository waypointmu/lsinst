# Methods, scopes, and ownership

This document explains how LSI chooses an installation method and where files go.
The normative rules are in [SPEC.md](SPEC.md), sections 9, 10, and 13.

## Scopes

| Scope | Default layout | Root | Record location |
|---|---|---|---|
| `user` | `xdg` | Never | `$XDG_STATE_HOME/lsinst/records/<app>.json` |
| `global` | `fhs` files, `native` packages | For writes | `/var/lib/lsinst/records/<app>.json` |
| `staged` | layout under `--root DIR` | Never | `<root>/var/lib/lsinst/records/<app>.json` |

User scope MUST NOT require elevation. Global scope uses the least privilege
needed for each action. Staged scope produces a tree for CI or packaging.

The user state directory may be overridden with `LSINST_STATE_HOME`.

## Layout presets

The script chooses a preset; every directory can be overridden.

| Preset | `bin` | `data` / `config` / `state` | `lib` | `opt` |
|---|---|---|---|---|
| `xdg` | `$XDG_BIN_HOME` or `~/.local/bin` | XDG dirs under `{app}` | `$XDG_DATA_HOME/{app}/lib` | `~/.local/opt/{app}` |
| `home-bin` | `~/bin` | `{home}` | `{home}/lib` | `{home}` |
| `opt` | wrapper in the XDG bin dir | XDG dirs under `{app}` | `$XDG_DATA_HOME/{app}/lib` | `~/.local/opt/{app}` |
| `fhs` | `/usr/local/bin` | `/usr/local/{share,etc}/{app}`, `/var/lib/{app}` | `/usr/local/lib/{app}` | `/opt/{app}` |
| `native` | `/usr/bin` | `/usr/{share,lib}/{app}`, `/etc/{app}` | `/usr/lib/{app}` | `/opt/{app}` |
| `staged` | under `--root` | under `--root` | under `--root` | under `--root` |
| `custom` | explicit | explicit | optional | optional |

`{app}` is `installer.meta.short` or the last component of the application ID.
`{home}` is the app-specific home used by `home-bin`.

Precedence:

1. CLI flags: `--layout`, `--bindir`, `--libdir`, `--datadir`, `--configdir`,
   `--statedir`, `--cachedir`, `--prefix`.
2. Explicit directories in `installer.layout`.
3. The selected preset.
4. The built-in default: `xdg` for user scope; `fhs`/`native` for global.

### Choosing a preset

| App | Preset | Why |
|---|---|---|
| New CLI or GUI app | `xdg` | Standard user data and desktop integration. |
| `mytool` | `home-bin` | Preserves `~/bin/mytool` and `~/.mytool/lib/mytool`. |
| MyApp | `xdg` | Matches its current `~/.local` layout. |
| Electron, game, self-contained app | `opt` | Keeps the app tree together. |
| Global file install | `fhs` | `/usr/local` convention. |
| deb/rpm/pacman/apk | `native` | The package manager owns `/usr`. |

## Distributions and userland paths

| Distro | `~/bin` on PATH | `~/.local/bin` on PATH | Typical userland choice |
|---|---|---|---|
| Debian | yes, if it exists | yes, if it exists | `~/.local/bin` or `~/bin` |
| Ubuntu | yes, if it exists | yes, if it exists | `~/.local/bin` or `~/bin` |
| Fedora | yes | yes | `~/.local/bin` |
| openSUSE | yes | yes | `~/.local/bin` |
| Arch | no | no | `~/.local/bin`, added by the user |
| Alpine | no | no | `~/.local/bin`, added by the user |

On Arch and Alpine the installer offers PATH integration. See
[PATH.md](PATH.md) for shell detection, profiles, and the managed block.

## Methods

| Method | Use | Notes |
|---|---|---|
| `auto` | Default | Select by precedence. |
| `tar` | Userland archive | The default user method. |
| `files` | Copy a staged tree | Used for `/usr/local` global fallback and CI. |
| `appimage` | Self-contained payload | Install and integrate the file. |
| `deb` | Debian-family global | Prefer a published artifact. |
| `rpm` | RPM-family global | Prefer a published artifact. |
| `pacman` | Arch global | Prefer a published artifact. |
| `apk` | Alpine global | Prefer a published artifact. |
| `brew` | Homebrew on Linux | Only where Homebrew is present. |
| `native` | Build or select a native package | Uses the embedded package generator when no published artifact exists. |

## Precedence

### User scope

1. An explicit method from `--method` or the script.
2. A self-contained payload (AppImage or equivalent) offered as the default.
3. A tarball.
4. A language adapter that requires a runtime layout (Python venv, Node app,
   JAR plus wrapper).
5. Plain files.

The layout is resolved separately: `xdg` by default, `home-bin` or `opt` when the
script chooses them.

### Global scope

1. An explicit method.
2. A published native package for the detected distribution.
3. `native`: build a native package from the payload and install it.
4. `files` into `/usr/local`, only when selected explicitly or when native
   packaging is unavailable.

### Managed copies

If the copy is owned by `dpkg`, `rpm`, `pacman`, `apk`, or Homebrew, LSI MUST NOT
write files. It records `managed_by` and uses update policy `package_manager`.

## Detection

LSI detects ownership from two sources:

1. The canonical `lsi-1` record.
2. The system package database.

| Family | Probe |
|---|---|
| Debian/Ubuntu | `dpkg-query -S <path>` |
| Fedora/RHEL/openSUSE | `rpm -qf <path>` |
| Arch | `pacman -Qo <path>` |
| Alpine | `apk info --who-owns <path>` |
| Homebrew | a resolved path containing `/Cellar/` |

If the two disagree, the system package database wins for ownership. If
ownership is ambiguous, LSI refuses to modify files and explains how to resolve
it.

## Selecting a method and layout in a script

```lua
installer.meta{
  id = "org.example.mytool",
  short = "mytool",
  -- ...
}

installer.layout{
  kind = "home-bin",
  home = "$HOME/.mytool",
  bin = "$HOME/bin",
  lib = "$HOME/.mytool/lib/mytool",
}

installer.component{
  id = "mytool",
  source = { provider = "github", repo = "example/mytool",
             asset = "mytool-{version}-linux-{arch}.tar.gz",
             checksums = "SHA256SUMS" },
  payload = { kind = "archive" },
  install = {
    binary = { from = "bin/mytool", to = "bin/mytool" },
    path = { dirs = { "bin" }, target = "auto" },
  },
  update = { policy = "auto" },
}
```

Read more: [SCRIPTING.md](SCRIPTING.md), [PATH.md](PATH.md), and
[RELEASES.md](RELEASES.md).

The script normally leaves `method` as `auto`. It can force one:

```lua
installer.component{ id = "mytool", method = "tar", ... }
```

Read more: [SCRIPTING.md](SCRIPTING.md#components).

## Global native preference

When the global method is `auto`:

1. Detect the distribution and package manager.
2. Look for a matching published asset (`.deb`, `.rpm`, `.pkg.tar.zst`, `.apk`).
3. If present and verified, install with the native package manager.
4. If absent, generate a native package from the payload with `nfpm` or an
   equivalent embedded generator.
5. If native packaging is unavailable, fall back to `files` only with an explicit
   choice.

Published native packages are preferred because they participate in the
distribution's ownership, dependency, and upgrade systems.

Read more: [SPEC.md](SPEC.md) section 9.3 and [RELEASES.md](RELEASES.md).

## Method, layout, and ownership in the record

The record stores the result, not the intention:

```json
{
  "scope": "global",
  "method": "deb",
  "layout": "native",
  "managed_by": "deb",
  "update_policy": "package_manager"
}
```

Read more: [SPEC.md](SPEC.md) section 11 and [UPGRADES.md](UPGRADES.md).

A user tarball install looks like:

```json
{
  "scope": "user",
  "method": "tar",
  "layout": "xdg",
  "managed_by": null,
  "update_policy": "self"
}
```

Read more: [SPEC.md](SPEC.md) section 11 and [PATH.md](PATH.md).

A mytool-style install looks like:

```json
{
  "scope": "user",
  "method": "tar",
  "layout": "home-bin",
  "managed_by": null,
  "update_policy": "self",
  "paths": {
    "bin": "/home/u/bin",
    "lib": "/home/u/.mytool/lib/mytool",
    "data": "/home/u/.mytool"
  }
}
```

Read more: [SPEC.md](SPEC.md) section 11 and [UPGRADES.md](UPGRADES.md).

An operator can inspect and change the policy only where the method allows it.
A package-managed copy can never be switched to `self`.

## Failure behavior

| Situation | Behavior |
|---|---|
| No matching asset | Fail with the list of available assets. |
| Checksum missing | Refuse unless `--allow-unverified`. |
| Package manager unavailable | Try the declared fallback; otherwise fail with advice. |
| Ownership ambiguous | Refuse to write; explain the probe result. |
| Global write without privilege | Fail with the exact elevation command. |
| User install would write outside home or selected directories | Refuse. |
| Chosen bin directory is not on PATH | Offer a managed PATH profile block (see [PATH.md](PATH.md)). |
| Profile is not writable | Warn, record `failed`, continue the install. |
