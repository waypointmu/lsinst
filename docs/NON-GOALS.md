# Non-goals

LSI is deliberately narrow. These boundaries keep it interoperable with the
tools Linux already has.

## LSI is not a package manager

- It does not maintain a system package database.
- It does not resolve distribution dependencies.
- It does not own files owned by `dpkg`, `rpm`, `pacman`, `apk`, or Homebrew.
- It does not replace official distribution packaging.

It orchestrates package managers for global installs and records ownership.

## LSI is not a build system

- It does not compile applications for end users.
- It does not replace Cargo, npm, pip, CMake, Make, Gradle, or Meson.
- Its optional pipeline delegates to those tools and runs only during packaging
  or CI.
- A baked installer never requires a compiler or application toolchain.

## LSI is not a shell framework

- Installer control flow is Lua.
- Shell scripts can be embedded as assets and run as explicit external commands.
- LSI does not interpret shell syntax, interpolate shell strings, or replace
  `/bin/sh`.
- Shell scripts that become part of the installed application are ordinary
  installed files.

## LSI is not an application runtime

- It does not launch or manage the application after installation.
- It does not sandbox the application.
- It does not provide a runtime for Python, Node, Java, or Electron; it can install
  or detect one.

## LSI is not a container or sandbox

- It is not a replacement for Flatpak, Snap, or containers.
- It does not isolate an application from the system.
- If an application needs sandboxing, it should be distributed with a tool that
  provides it.

## LSI is not a package repository or app store

- It does not host a catalog of third-party applications.
- It does not provide discovery, ratings, or payments.
- It reads releases from a source the installer script declares.

## LSI does not install dependencies by default

- It detects missing commands, runtimes, libraries, and distro packages.
- It prints the exact commands for the detected distribution.
- Installing those packages is the user's or administrator's choice.
- A script may offer an optional action, but it requires confirmation.

## LSI does not modify the system PATH

- User PATH integration edits only user-owned profiles.
- It never edits `/etc/profile`, `/etc/profile.d`, or a system-wide shell file.
- Global installs rely on the package manager or the standard `/usr/local/bin`
  and `/usr/bin` directories already being on `PATH`.

## LSI does not silently manage user data

- Uninstall preserves user data and configuration unless explicitly requested.
- Migrations must be declared and idempotent.
- Logs must not contain secrets.

## LSI is Linux-first

This version specifies Linux scopes, paths, methods, package managers, and
desktop integration. The model may be extended to other systems, but that is not a
goal for LSI 1.0.

## LSI does not replace the application's own updater

Applications such as `mytool` may keep their own `/update` command. The `lsi-1`
record and update policy tell that updater whether it is allowed to act. For a
package-managed copy, it is not.
