# Writing an installer

An installer script describes a product, its components, where artifacts come
from, how they are installed, and how they are upgraded. Maintainers write the
script. End users never write Lua or need a Lua runtime; the runtime is embedded
in `lsinst` and in baked installers.

The normative rules are in [SPEC.md](SPEC.md).

## A minimal script

```lua
installer.meta{
  id = "com.example.hello",
  name = "Hello",
  version = "1.0.0",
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
  update = { policy = "auto" },
}

installer.pages{ "welcome", "scope", "directory", "review", "progress", "finish" }
```

Read more: [SPEC.md](SPEC.md), [METHODS.md](METHODS.md),
[RELEASES.md](RELEASES.md), and [ADAPTERS.md](ADAPTERS.md).

## Metadata

`installer.meta` identifies the product:

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | Stable identifier; reverse-DNS or `vendor/name` |
| `name` | yes | Human-readable name |
| `version` | yes | Product version described by this script |
| `license` | recommended | SPDX expression |
| `homepage` | recommended | Project URL |
| `summary` | optional | One-line description |
| `short` | optional | Short name used by `{app}` in layout paths |
| `capabilities` | yes | Capabilities the script uses |
| `platforms` | optional | Supported OS/architecture pairs |

## Capabilities

Scripts declare what they need:

| Capability | Grants |
|---|---|
| `network` | Fetch release metadata and artifacts |
| `filesystem` | Read/write within staging and declared paths |
| `process` | Run declared tools as argv |
| `privilege` | Request elevation for a declared step |
| `package-manager` | Invoke a package manager or generate packages |

The host refuses anything not declared. Raw `io`, `os`, `package`, `debug`, and
dynamic library loading are never available.

## Layout

The layout resolves the purpose directories. The user-scope default is `xdg`.

```lua
installer.layout{ kind = "xdg" }

installer.layout{
  kind = "home-bin",
  home = "$HOME/.wpmu",
  bin = "$HOME/bin",
  lib = "$HOME/.wpmu/lib/wpmu",
}

installer.layout{
  kind = "opt",
  opt = "$HOME/.local/opt/example",
}
```

Presets: `xdg`, `home-bin`, `opt`, `fhs`, `native`, `staged`, `custom`.
Every directory can be overridden. CLI flags win over the script.

Read more: [METHODS.md](METHODS.md#layout-presets) for the preset table,
[PATH.md](PATH.md) for PATH integration, and
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md) for runtime paths.

## Components

A product contains one or more components. Each component has a source or a local
payload, an install layout, and optional requirements.

```lua
installer.component{
  id = "client",
  title = "Desktop client",
  default = true,
  source = {
    provider = "github",
    repo = "waypointmu/waypointmu-client",
    channels = { stable = "v*-rel", beta = "v*-beta*", alpha = "v*-alpha*" },
    asset = "waypointmu-client-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = {
    binary = { from = "waypointmu-client", to = "bin/waypointmu-client" },
    desktop = { file = "waypointmu-client.desktop", icon = "waypointmu-client.png" },
  },
  requires = {
    commands = { "sh" },
    packages = {
      debian = { "libgtk-3-0", "libwebkit2gtk-4.1-0" },
      fedora = { "gtk3", "webkit2gtk4.1" },
    },
  },
  update = { policy = "auto" },
}
```

Components can depend on each other:

```lua
installer.component{ id = "client", requires_components = { "libs" }, ... }
```

Read more: [RELEASES.md](RELEASES.md) and [ADAPTERS.md](ADAPTERS.md).

## Sources and payloads

```lua
source = {
  provider = "github",              -- github, url, path, git, static
  repo = "owner/name",
  channels = { stable = "v*-rel" },
  asset = "app-{version}-linux-{arch}.tar.gz",
  checksums = "SHA256SUMS",
}

payload = { kind = "archive" }      -- archive, dir, files, binary, deb, rpm,
                                    -- pacman, apk, appimage, wheel, npm, jar, git
```

Read more: [RELEASES.md](RELEASES.md) for sources and
[ADAPTERS.md](ADAPTERS.md) for payload adapters.

A local payload is useful for CI and tests:

```lua
source = { provider = "path", path = "dist/artifact.tar.gz" }
payload = { kind = "archive" }
```

Read more: [RELEASES.md](RELEASES.md) for direct URL and path sources.

## Install actions

Install actions are declarative. The runtime turns them into file operations and
integration steps.

```lua
install = {
  binary = { from = "app", to = "bin/app" },
  man = { "app.1" },
  completion = { bash = "completions/app.bash" },
  desktop = { file = "app.desktop", icon = "app.png" },
  service = { user = "app.service" },
  path = { dirs = { "bin" }, target = "auto" },
  files = {
    { from = "scripts/maintenance.sh", to = "share/app/maintenance.sh", mode = "0755" },
  },
  env = { APP_HOME = "{prefix}/share/app" },
}
```

`path` adds a managed block to the user's shell profile when the directory is not
already on `PATH`. `target` is `auto`, `login`, `rc`, `both`, or `file`.
Interactive installs ask; `--yes` uses the login profile; `--no-add-path`
suppresses it. See [PATH.md](PATH.md).

Language adapters:

```lua
install = {
  python = { package = "dist/app-1.0.0-py3-none-any.whl", entry = "app" },
}

install = {
  electron = { app_dir = "app", executable = "app" },
}

install = {
  java = { jar = "app.jar", entry = "com.example.App", min_jre = "17" },
}

install = {
  assets = { dir = "game", launcher = "game.sh" },
}
```

Read more: [ADAPTERS.md](ADAPTERS.md) for the full catalog,
[PATH.md](PATH.md) for PATH integration, and [METHODS.md](METHODS.md) for
layouts.

## Application paths

The installer chooses the install layout. The application chooses its runtime
configuration, data, state, cache, plugin, and library search paths. Follow
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md) for the recommended order and
XDG behavior.

## Requirements and dependency advice

```lua
requires = {
  commands = { "python3>=3.10", "git" },
  libs = { "libgtk-3.so.0" },
  packages = {
    debian = { "python3" },
    fedora = { "python3" },
    arch = { "python" },
    alpine = { "python3" },
  },
}
```

LSI detects and advises. It prints the exact commands for the detected
distribution. It does not install dependencies unless the script offers an
explicit optional action and the user confirms it.

Read more: [METHODS.md](METHODS.md#failure-behavior) and
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md).

## Pages

Pages are declarative identifiers:

```lua
installer.pages{
  "welcome",
  "license",
  "scope",
  "components",
  "directory",
  "options",
  "review",
  "progress",
  "finish",
}
```

The console, GUI, and silent fronts render the same pages. Flags and unattended
mode may supply answers and skip pages.

Read more: [SPEC.md](SPEC.md) section 5.4 and [CLI.md](CLI.md) for front
selection.

## Hooks

```lua
installer.on("probe", function(ctx)
  ctx:log("info", "checking for an existing installation")
end)

installer.on("pre_upgrade", function(ctx)
  if ctx:ui():confirm("Close the running application before upgrading?") then
    ctx:run{ argv = { "pkill", "-x", "app" }, capability = "process" }
  end
end)

installer.on("migrate", function(ctx)
  if ctx.previous and ctx.previous.version == "1.0.0" then
    -- idempotent data migration
  end
end)
```

Hook names: `probe`, `resolve`, `fetch`, `verify`, `pre_install`, `install`,
`post_install`, `pre_upgrade`, `upgrade`, `post_upgrade`, `migrate`, `repair`,
`pre_uninstall`, `uninstall`, `post_uninstall`, `verify_install`.

Hooks must be idempotent and must fail closed.

Read more: [SPEC.md](SPEC.md) section 12 and [UPGRADES.md](UPGRADES.md).

## Embedded assets and external commands

The control language is Lua, but an installer can embed any file and run any
external tool. Shell scripts are supported as assets run through an explicit
interpreter.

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
```

Read more: [SPEC.md](SPEC.md) section 5.6,
[SECURITY.md](SECURITY.md#external-commands-and-embedded-scripts), and
[BUILD-PIPELINE.md](BUILD-PIPELINE.md).

Rules:

- `key` is a stable, installer-local name. It should be unique and must not
  contain `/`. If omitted, the asset path is the key.
- `ctx:asset(name)` returns the absolute path to an embedded asset, matching an
  exact key first, then an exact path.
- Assets can be scripts, binaries, templates, or data files.
- External commands are argv arrays. Never pass a shell string.
- Run a shell script with `/bin/sh`, `/bin/bash`, or another declared tool, or
  execute an asset that has a shebang and mode `0755`.
- Declare the `process` capability.
- A nonzero exit aborts unless `allow_failure = true`.
- Commands run as the invoking user; use `ctx:elevate` for a privileged action.
- `ctx:run` supports `workdir`, `env`, `stdin`, `timeout`, and `allow_failure`.
- Assets fetched at runtime must be verified like any artifact.
- The installer runtime does not require a shell for its own operation.

### Installer helpers vs installed files

A package maker may ship two kinds of scripts:

| Kind | Declared with | Installed? |
|---|---|---|
| Installer helper | `installer.assets` and `ctx:asset` | No; extracted to a private temp directory and run by the installer |
| Application file | `install.files` or an adapter | Yes; copied into the target layout |

Example:

```lua
installer.assets{
  { key = "pre-install-script", path = "scripts/pre-install.sh", mode = "0755" },
}

install = {
  files = {
    { from = "scripts/maintenance.sh", to = "share/app/maintenance.sh", mode = "0755" },
  },
}
```

The helper runs during installation. The maintenance script becomes part of the
installed application and is removed on uninstall because it is recorded.

Read more: [ADAPTERS.md](ADAPTERS.md#files) and
[UPGRADES.md](UPGRADES.md#path-integration-across-upgrades-and-uninstall).

## Context

`ctx.mode` is one of `install`, `upgrade`, `downgrade`, `repair`, `uninstall`,
`check`, or `rollback`.

Useful fields and methods:

| Name | Meaning |
|---|---|
| `ctx.scope` | `user`, `global`, or `staged` |
| `ctx.method` | Selected method |
| `ctx.managed_by` | Package manager owner, or nil |
| `ctx.prefix` | Install prefix |
| `ctx.layout` | Resolved layout kind |
| `ctx.paths` | Resolved purpose directories |
| `ctx.shell` / `ctx.path_profile` | Detected shell and profile for PATH integration |
| `ctx.version` / `ctx.channel` | Target version and channel |
| `ctx.previous` | Previous record during upgrade |
| `ctx.front` | `console`, `gui`, `silent`, or `test` |
| `ctx:log(level, message)` | Emit a log line |
| `ctx:asset(name)` | Absolute path to an embedded asset, by key or path |
| `ctx:run(spec)` | Run an argv command |
| `ctx:download(spec)` | Fetch and verify an artifact |
| `ctx:unpack(spec)` | Extract into staging |
| `ctx:install_files(actions)` | Apply install actions |
| `ctx:remove_files(actions)` | Remove recorded files |
| `ctx:advise_dependencies(list)` | Report missing dependencies |

## Optional pipeline

The optional pipeline runs only for `lsinst package` and `lsinst release`. It is
never part of the runtime installer.

```lua
installer.pipeline{
  steps = {
    { run = { "cargo", "build", "--release" }, workdir = "src" },
    { run = { "npm", "ci" }, workdir = "ui" },
    { run = { "npm", "run", "build" }, workdir = "ui" },
  },
  outputs = { "src/target/release/app", "ui/dist" },
}
```

Read more: [BUILD-PIPELINE.md](BUILD-PIPELINE.md) and
[RELEASES.md](RELEASES.md).

Rules:

- `run` is an argv array, never a shell string.
- To run a shell script, invoke the interpreter explicitly, for example
  `{ run = { "/bin/sh", "scripts/build.sh" } }`.
- `workdir` stays within the script directory or a declared checkout.
- `outputs` must exist and are hashed.
- `--offline` disables network access.
- Failures abort packaging.

## Style

- Keep the script deterministic.
- Prefer declarative install actions over custom file code.
- Put one concern in each component.
- Do not embed secrets.
- Pin checksums for offline or test payloads.
- Test `user`, `global` (or `staged`), `check`, `update`, and `uninstall`.
