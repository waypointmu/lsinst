# Why LSI exists

Linux has excellent tools for installing software. Each solves a different
problem, and none covers the full developer-application lifecycle across
userland, global installs, and upgrades.

LSI does not replace these tools. It orchestrates them behind one scriptable
model.

## The gap

A developer application usually ships as a tarball with an `install.sh`, a
`.deb`, an `.rpm`, an AppImage, or a language-specific layout. The maintainer then
writes:

- one installer for the tarball;
- package metadata for `.deb`;
- package metadata for `.rpm`;
- an update checker;
- an uninstaller;
- desktop integration;
- documentation for each path.

Each path has a different upgrade story:

| Install path | Typical upgrade |
|---|---|
| Tarball plus `install.sh` | Re-run the script; no standard record |
| `.deb` | `apt upgrade` |
| `.rpm` | `dnf upgrade` |
| AppImage | Replace the file |
| Homebrew | `brew upgrade` |
| Source | Rebuild |

LSI gives one script and one record for all of them.

## Comparison

| Tool | What it does well | What it does not do | How LSI relates |
|---|---|---|---|
| **NSIS** | Scriptable Windows installer, wizard pages, bundled payloads | Linux, userland/global methods, native packages, GitHub discovery | LSI is the Linux equivalent with a Lua lifecycle |
| **`install.sh`** | Simple, universal, no dependencies | No standard record, upgrade, rollback, integration, or method choice | LSI can replace or wrap it |
| **Tino Wizard** | GUI/Tkinter wizard, single self-extracting executable, `/opt` and `/usr/local`, `.desktop` validation | GUI project tool, not a Lua lifecycle; no userland-first layouts, native package ownership, or GitHub release awareness | LSI covers those and adopts desktop validation |
| **`dpkg` / `rpm`** | System ownership, dependencies, distro upgrades | Userland installs, cross-distro behavior, developer app discovery | LSI prefers them for global installs and never overwrites them |
| **`pacman` / `apk`** | Native ownership on Arch/Alpine | Same as above | Same as above |
| **Homebrew** | Easy recipes, user-managed installs | Not distro-native; limited Linux integration | LSI can use it where present but prefers distro packages globally |
| **AppImage** | One self-contained file | Weak desktop integration, manual updates, no system ownership | LSI can install and integrate an AppImage |
| **Flatpak** | Sandboxed app distribution and runtimes | A different distribution model; not a general installer | LSI is not a replacement; it can install a Flatpak if scripted |
| **Snap** | Sandboxed distribution | Same as Flatpak | Same |
| **Nix** | Reproducible declarative environments | A different package model; not universal | Complementary; LSI can invoke it as an external tool |
| **Windows installers** | Bundle or fetch, wizard UX, uninstall entry | Linux | LSI brings the same UX model to Linux |

## What LSI adds

1. **One script, many methods.** The same `installer.lua` can produce a user
   tarball install, a global native package, and a staged CI tree.
2. **A standard record.** Every installation says what it is, where it came from,
   who owns it, and how it should be upgraded.
3. **A standard upgrade policy.** `self`, `package_manager`, `manual`, or `none`
   is recorded and enforced.
4. **Release awareness.** GitHub releases are understood by default: channels,
   assets, checksums, and rate-limit fallback.
5. **A real wizard.** The baked installer can run in a console, a go-fltk GUI, or
   silently, and falls back gracefully.
6. **Polyglot.** The installed application can be Go, Rust, C, Python, Node,
   Electron, Java, a game bundle, or anything else that resolves to files and
   commands.
7. **Optional bundling or fetching.** Ship an offline installer or a small
   installer that downloads the verified release at runtime.
8. **Optional CI build orchestration.** Move from source to artifacts without
   making the end user install a toolchain.
9. **Defined layouts.** XDG, `~/bin`, `opt`, FHS, native, and staged layouts are
   presets, not hard-coded paths.
10. **Smart PATH integration.** Detects the shell and profile, offers a reversible
    block, and records it for uninstall.

## The boundary

LSI is an **installer manager**, not a package manager.

- It does not own a package database; the distribution does.
- It does not resolve system dependencies; it reports them.
- It does not compile on the target machine by default.
- It does not replace official distro packaging policy.
- It does not sandbox the application.

Its job is to make the installation, integration, and upgrade path consistent
without taking ownership away from the tools that already do their job well.
