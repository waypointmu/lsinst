# Methods, scopes, and ownership

This document explains how LSI chooses an installation method. The normative
rules are in [SPEC.md](SPEC.md), sections 9 and 13.

## Scopes

| Scope | Default prefix | Root | Record location |
|---|---|---|---|
| `user` | `$HOME/.local` (XDG) | Never | `$XDG_STATE_HOME/lsinst/records/<app>.json` |
| `global` | `/usr/local` files, `/usr` packages | For writes | `/var/lib/lsinst/records/<app>.json` |
| `staged` | `--root DIR` | Never | `<root>/var/lib/lsinst/records/<app>.json` |

User scope MUST NOT require elevation. Global scope uses the least privilege
needed for each action. Staged scope produces a tree for CI or packaging.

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

## Selecting a method in a script

```lua
installer.component{
  id = "client",
  source = { provider = "github", repo = "waypointmu/waypointmu-client",
             asset = "waypointmu-client-{version}-linux-{arch}.tar.gz",
             checksums = "SHA256SUMS" },
  payload = { kind = "archive" },
  install = {
    binary = { from = "waypointmu-client", to = "bin/waypointmu-client" },
    desktop = { file = "waypointmu-client.desktop", icon = "waypointmu-client.png" },
  },
  update = { policy = "auto" },
}
```

The script normally leaves `method` as `auto`. It can force one:

```lua
installer.component{ id = "client", method = "tar", ... }
```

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

## Method and ownership in the record

The record stores the result, not the intention:

```json
{
  "scope": "global",
  "method": "deb",
  "managed_by": "deb",
  "update_policy": "package_manager"
}
```

A user tarball install looks like:

```json
{
  "scope": "user",
  "method": "tar",
  "managed_by": null,
  "update_policy": "self"
}
```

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
| User install would write outside XDG/home | Refuse. |
