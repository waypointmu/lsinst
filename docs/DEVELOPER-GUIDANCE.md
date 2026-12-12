# Developer guidance: configuration and library paths

This document is for application authors. It recommends where an application
should read configuration, store state, and search for libraries and plugins.
The installer can place files, but the application owns its runtime search order.
These are recommendations, not LSI-enforced behavior.

## 1. Directory roles

| Purpose | Install-time location | Runtime meaning |
|---|---|---|
| `bin` | programs and wrappers | executables on `PATH` |
| `lib` | private shared libraries | libraries the application loads itself |
| `data` | read-only application data | templates, assets, help, default config |
| `config` | not used for user data | user-editable configuration |
| `state` | not used for user data | logs, history, databases, cookies |
| `cache` | not used for user data | regenerable data |
| `opt` | self-contained application tree | Electron/game/self-contained apps |

Installations MUST NOT write user configuration, state, or cache into the
install prefix. The prefix is read-only in the ideal case.

## 2. Desktop entries

Desktop entries are freedesktop `.desktop` files, not a window-manager feature.

- Desktop environments and launchers read them: GNOME Shell, KDE Plasma, XFCE,
  MATE, Cinnamon, LXQt, Budgie, and others.
- File managers can launch them: Nautilus, Dolphin, Thunar, PCManFM, Nemo.
- Launchers can read them: rofi, wofi, ulauncher, Albert, Plank, and
  `j4-dmenu-desktop`.
- Bare window managers such as i3, sway, openbox, fluxbox, and bspwm do not
  launch desktop files directly. Use `dex`, `gtk-launch`, `gio launch`, a
  launcher, or a key binding to the absolute executable.

Rules:

- Use `Type=Application`, `Name`, and `Exec`.
- Use an absolute `Exec` path for user installs.
- Preserve file and URL field codes: `%f`, `%F`, `%u`, `%U`.
- Put icons in `hicolor/<size>/apps` under `$XDG_DATA_HOME` or `/usr/share`.
- Validate with `desktop-file-validate` during packaging and installation.
- Do not rely on a window manager to provide a menu.

## 3. Configuration search order

Use this precedence, highest first:

1. command-line flags;
2. application environment variables;
3. user configuration;
4. system configuration;
5. built-in defaults.

Resolve the directories from XDG variables, not hard-coded paths:

| Variable | Default |
|---|---|
| `XDG_CONFIG_HOME` | `~/.config` |
| `XDG_CONFIG_DIRS` | `/etc/xdg` |
| `XDG_DATA_HOME` | `~/.local/share` |
| `XDG_DATA_DIRS` | `/usr/local/share:/usr/share` |
| `XDG_STATE_HOME` | `~/.local/state` |
| `XDG_CACHE_HOME` | `~/.cache` |
| `XDG_RUNTIME_DIR` | set by the session; may be absent |

Recommended layout:

```
$XDG_CONFIG_HOME/<app>/config.toml       user configuration
$XDG_CONFIG_DIRS/<app>/config.toml       system defaults or administrator overrides
$XDG_DATA_HOME/<app>/                    user-installed data, plugins, themes
$XDG_DATA_DIRS/<app>/                    system data, plugins, themes
$XDG_STATE_HOME/<app>/                   history, databases, logs
$XDG_CACHE_HOME/<app>/                   caches
$XDG_RUNTIME_DIR/<app>/                  sockets, locks, short-lived files
```

Read more: [SPEC.md](SPEC.md) section 10 and [METHODS.md](METHODS.md#layout-presets).

Rules:

- Read every location in order and merge, or use the first that exists, but
  document which behavior the application uses.
- Do not write to `$XDG_CONFIG_DIRS` or `$XDG_DATA_DIRS`.
- Do not assume `~/.config` if `XDG_CONFIG_HOME` is set.
- Do not use the current working directory for configuration unless the user
  explicitly asks for it.
- If an app-specific environment variable is supported, document its precedence
  and keep it above the user configuration.
- Preserve unknown keys when rewriting a configuration file.
- Write configuration atomically: temporary file in the same directory, flush,
  rename.
- Put secrets in the OS keyring, not in a world-readable config file. If a secret
  must be stored, use mode `0600`.

## 4. Legacy and app-specific homes

Some applications already use a dedicated home such as `~/.mytool`. That is valid
and fully supported by the `home-bin` layout.

When an application moves to XDG paths:

- Read the legacy location first for compatibility.
- Prefer the XDG location when both exist, or follow a documented migration rule.
- Never delete the legacy data without explicit consent.
- Offer a migration during install or upgrade, and record what was moved.
- Keep the old path readable for at least one release cycle.

## 5. Library search paths

### Application-private libraries

Prefer one of:

1. an `RPATH`/`RUNPATH` relative to the executable, for example
   `$ORIGIN/../lib` or `$ORIGIN/../lib/<app>`;
2. a small wrapper that sets `LD_LIBRARY_PATH` only for the child process;
3. an explicit absolute path passed to `dlopen`.

Rules:

- Do not set a global `LD_LIBRARY_PATH`.
- Do not modify `/etc/ld.so.conf` or run `ldconfig` for a user installation.
- Do not rely on the current working directory.
- `RPATH`/`RUNPATH` is preferred over `LD_LIBRARY_PATH`; inspect it with
  `readelf -d <binary>`.
- A setuid or setgid binary ignores `LD_LIBRARY_PATH`; do not depend on it there.
- For global native packages, let the distribution handle `ldconfig` and
  shared-library dependencies.

### Plugins and extensions

Use a documented search order, highest priority first:

1. user plugin directory (`$XDG_DATA_HOME/<app>/plugins`);
2. system plugin directories (`$XDG_DATA_DIRS/<app>/plugins`);
3. bundled plugins in the install prefix.

Rules:

- Validate the plugin ABI and version before loading.
- Do not load plugins from the current working directory.
- Record the source of a loaded plugin in diagnostics.
- Allow the user to disable a plugin directory.

### Language runtimes

| Runtime | Recommendation |
|---|---|
| Python | Install into a private virtual environment; do not modify the system interpreter. |
| Node | Keep `node_modules` inside the application tree; avoid global `NODE_PATH`. |
| Java | Pass the JAR and classpath explicitly in the wrapper; do not rely on `CLASSPATH`. |
| Go/Rust/C/C++ | Use `$ORIGIN`-relative libraries or a private loader wrapper. |

## 6. Environment variables

Respect these variables when present:

- `XDG_CONFIG_HOME`, `XDG_CONFIG_DIRS`
- `XDG_DATA_HOME`, `XDG_DATA_DIRS`
- `XDG_STATE_HOME`, `XDG_CACHE_HOME`, `XDG_RUNTIME_DIR`
- `HOME`
- `PATH`

Application-specific overrides are useful, but document them and give them a
clear precedence. Do not read arbitrary environment variables as paths without
validation.

## 7. Installer implications

The installer should:

- place read-only files under `data` and executables under `bin`;
- never install into the user's `config`, `state`, or `cache` directories;
- seed default configuration on first run, not by overwriting an existing file;
- preserve user configuration and state on upgrade and uninstall;
- record actual `paths` in the `lsi-1` record;
- use `RPATH`/wrapper rules when bundling libraries;
- use absolute paths in desktop entries and systemd units;
- offer PATH integration only when a command is installed.

The application should:

- locate its own data relative to the executable or the installed prefix;
- prefer the XDG locations above legacy paths;
- expose a diagnostic command or log line that prints the resolved config,
  data, state, and plugin paths.

## 8. Checklist for application authors

- [ ] Configuration resolves from XDG variables with documented precedence.
- [ ] No configuration or state is written into the install prefix.
- [ ] Legacy paths are read, not silently abandoned.
- [ ] Writes are atomic and preserve unknown keys.
- [ ] Secrets go to the keyring or a `0600` file.
- [ ] Private libraries use `RPATH` or a wrapper, not global `LD_LIBRARY_PATH`.
- [ ] Plugins have a documented search order and validation.
- [ ] Desktop entries use absolute paths, preserve field codes, and validate.
- [ ] A diagnostic command prints every resolved path.
- [ ] Uninstall leaves user data and configuration alone.

## 9. Anti-patterns

- Writing config next to the binary in `/usr`.
- Writing into `$HOME` without respecting `XDG_*`.
- Assuming `~/.config` when `XDG_CONFIG_HOME` is set.
- Adding a global `LD_LIBRARY_PATH` for a user install.
- Loading plugins from the current directory.
- Relying on `CLASSPATH` or `NODE_PATH` set outside the application.
- Deleting legacy data during a migration without asking.
- Storing secrets in `config.toml` with mode `0644`.
- Using the current working directory as a data directory.
