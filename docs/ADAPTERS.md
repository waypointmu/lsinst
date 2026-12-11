# Polyglot adapters

LSI installs applications regardless of the language that produced them. The core
works with files, archives, and argv commands. Adapters turn a payload into the
right layout and integration for a kind of application.

Adapters are declarative or host-mediated. They never run shell strings, and they
never install runtime dependencies automatically.

The paths below assume the `xdg` or `opt` presets. A `home-bin` layout uses
`~/bin` and the app-specific home instead. See [METHODS.md](METHODS.md) for the
preset table.

## Catalog

| Adapter | Payload | User install | Global install |
|---|---|---|---|
| `binary` | archive, binary, files | selected bin directory, completion, man | `/usr/local/bin` or native package |
| `files` | files, dir, archive | explicit destinations | explicit destinations |
| `python` | wheel, sdist, archive | venv under the data directory, wrapper in the bin directory | native package with Python runtime dependency |
| `node` | archive, npm, dir | app under the data/opt directory, wrapper in the bin directory | `/opt/<id>` or native package |
| `electron` | archive, dir, AppImage | bundled app under `opt`, desktop entry | `/opt/<id>` or native package |
| `java` | jar, archive | JAR under the data directory, JRE-checking wrapper in the bin directory | native package with JRE dependency |
| `assets` | dir, archive | app tree under `opt` or data, launcher | `/opt/<id>` or native package |
| `libs` | files, archive | private libs plus loader wrapper | `ldconfig` or native package |
| `desktop` | file | applications menu entry | `/usr/share/applications` |
| `icon` | files | hicolor icon directories | `/usr/share/icons` |
| `man` | files | selected data directory's man tree | `/usr/share/man` |
| `completion` | files | shell completion directory | `/usr/share/bash-completion` and friends |
| `service` | unit files | `systemctl --user` | system systemd unit |
| `path` | n/a | reversible marked block in the user's profile | package-provided PATH |
| `env` | n/a | reversible environment entry | package-provided environment |
| `mime` | files | `update-mime-database` | same system-wide |
| `udev` | files | not typical | `/etc/udev/rules.d` |

## `binary`

```lua
install = {
  binary = { from = "app", to = "bin/app" },
  man = { "app.1" },
  completion = { bash = "completions/app.bash", zsh = "completions/_app" },
}
```

Read more: [METHODS.md](METHODS.md#layout-presets) and
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md#4-library-search-paths).

- Installs executable files with the recorded mode.
- Adds a symlink or wrapper when a different command name is needed.
- For bundled shared libraries, installs a wrapper that sets `LD_LIBRARY_PATH`
  instead of modifying system-wide loader configuration.
- Global native packages should use the distribution's shared-library dependency
  mechanisms where available.

## `files`

```lua
install = {
  files = {
    { from = "scripts/maintenance.sh", to = "share/app/maintenance.sh", mode = "0755" },
    { from = "data/default.conf", to = "share/app/default.conf" },
    { from = "licenses/NOTICE", to = "share/doc/app/NOTICE" },
  },
}
```

Read more: [SCRIPTING.md](SCRIPTING.md#install-actions) and
[UPGRADES.md](UPGRADES.md#path-integration-across-upgrades-and-uninstall).

- Installs arbitrary files or directories at explicit destinations.
- Destinations are relative to a purpose directory (`bin`, `lib`, `data`,
  `config`, `state`, `cache`, `opt`) or absolute within the selected prefix.
- The installed files are recorded and removed on uninstall.
- Use `installer.assets` with a stable `key` for files the installer itself runs;
  use `files` for files the application receives. `ctx:asset` accepts the key or
  the path.

## `python`

```lua
install = {
  python = {
    package = "dist/app-1.0.0-py3-none-any.whl",
    entry = "app",
    min = "3.10",
  },
}
```

Read more: [BUILD-PIPELINE.md](BUILD-PIPELINE.md) and
[SCRIPTING.md](SCRIPTING.md#install-actions).

- User scope: creates a virtual environment under the application data directory,
  installs the wheel or sdist, and writes a small wrapper into the selected bin
  directory.
- Never installs into the system Python for user scope.
- Global native packages declare a Python runtime dependency and install the
  application under a private prefix with a wrapper.
- Detects the interpreter and version; advises the distro package command.

## `node` and `electron`

```lua
install = {
  electron = {
    app_dir = "app",
    executable = "app",
    desktop = "app.desktop",
    icon = "app.png",
  },
}
```

Read more: [METHODS.md](METHODS.md#layout-presets) and
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md#4-library-search-paths).

- Node applications install their runtime layout under the application directory.
  A bundled Node runtime is an explicit component choice.
- Electron applications ship their runtime. The adapter installs the app
  directory, desktop entry, icons, and a wrapper.
- The adapter checks Linux user-namespace support and the Electron sandbox helper.
  It must not silently disable the sandbox. If the sandbox cannot work, it reports
  the issue and the available options.
- Global packages install under `/opt/<id>` with a symlink or launcher.

## `java`

```lua
install = {
  java = { jar = "app.jar", entry = "com.example.App", min_jre = "17" },
}
```

Read more: [DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md).

- Installs the JAR under the application data directory.
- Writes a wrapper that locates a suitable JRE and runs `java -jar`.
- Detects the Java version and advises the distro package command.
- Bundling a JRE is an explicit component choice.

## `assets` and game bundles

```lua
install = {
  assets = {
    dir = "game",
    launcher = "game.sh",
    data = "share/game",
  },
}
```

Read more: [METHODS.md](METHODS.md#layout-presets) and
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md#1-directory-roles).

- Installs a directory tree and a launcher.
- Keeps read-only application data separate from user data and saves.
- Supports large payloads through remote or embedded artifacts.
- Does not assume a particular engine.

## `libs`

```lua
install = {
  libs = { dir = "lib", ldconfig = false },
}
```

Read more: [DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md#4-library-search-paths).

- Installs shared libraries.
- For user scope, prefers a wrapper with a private library path over global loader
  configuration.
- For global packages, lets the distribution handle `ldconfig` and shared-library
  dependencies.

## Desktop integration

```lua
install = {
  desktop = { file = "app.desktop", icon = "app.png" },
  icon = { sizes = { "16", "32", "48", "64", "128", "256", "512" } },
}
```

Read more: [DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md#1-directory-roles) and
[PATH.md](PATH.md).

- Desktop files use an absolute `Exec` path unless the program is on PATH by
  design.
- Trailing `Exec` arguments and field codes (`%U`, `%F`, `%u`, `%f`) are
  preserved when the program path is rewritten.
- Desktop files are validated for the required keys and, when available, with
  `desktop-file-validate`. An invalid file fails installation.
- Desktop entries are read by desktop environments, application launchers, and
  file managers, not by window managers themselves. Bare WMs such as i3, sway,
  openbox, or fluxbox need a launcher (`dex`, `gtk-launch`, `gio launch`,
  rofi/wofi) or a key binding to use them.
- Icons go into `hicolor/<size>/apps`.
- `update-desktop-database`, `gtk-update-icon-cache`, and
  `update-mime-database` run when present; their absence is not fatal.

## Services

```lua
install = {
  service = { user = "app.service", system = nil },
}
```

Read more: [SPEC.md](SPEC.md) section 10.5 and [SECURITY.md](SECURITY.md).

- User services use `systemctl --user` and are enabled only when requested.
- System services require global scope and are enabled only with explicit consent.
- Uninstall stops and disables the unit before removing it.

## PATH and environment

```lua
install = {
  path = { "bin" },
  env = { APP_HOME = "{prefix}/share/app" },
}
```

Read more: [PATH.md](PATH.md) and [SECURITY.md](SECURITY.md#path-profile-editing).

- Modifications are recorded and reversible.
- Prefer application-private wrappers over editing shell startup files.
- Global changes use `/etc/profile.d` only when the distribution's package does
  not provide the entry.

## Dependencies: detect and advise

Adapters declare requirements:

```lua
requires = {
  commands = { "python3>=3.10" },
  libs = { "libgtk-3.so.0" },
  packages = {
    debian = { "python3", "libgtk-3-0" },
    fedora = { "python3", "gtk3" },
    arch = { "python", "gtk3" },
    alpine = { "python3", "gtk+3.0" },
  },
}
```

Read more: [METHODS.md](METHODS.md#failure-behavior) and
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md).

The runtime reports:

- what is missing;
- why the component needs it;
- the exact command for the detected distribution;
- whether the installation can continue with reduced functionality.

It does not install dependencies by default. A script may offer an explicit
optional action, which requires confirmation.

## Bundled runtimes

Bundling is a component decision:

- Electron always bundles its runtime.
- A Python application may bundle an interpreter for a self-contained install.
- A Java application may bundle a JRE.
- A Node application may bundle Node.

Bundled runtimes increase payload size and become the maintainer's responsibility
for security updates. The adapter must record the bundled runtime version in the
installation record.
