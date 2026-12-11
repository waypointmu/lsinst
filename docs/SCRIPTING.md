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
Every directory can be overridden. CLI flags win over the script. See
[METHODS.md](METHODS.md) for the preset table and [PATH.md](PATH.md) for PATH
integration.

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

A local payload is useful for CI and tests:

```lua
source = { provider = "path", path = "dist/artifact.tar.gz" }
payload = { kind = "archive" }
```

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

See [ADAPTERS.md](ADAPTERS.md) for the full catalog.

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
| `ctx.paths` | Resolved standard paths |
| `ctx.version` / `ctx.channel` | Target version and channel |
| `ctx.previous` | Previous record during upgrade |
| `ctx.front` | `console`, `gui`, `silent`, or `test` |
| `ctx:log(level, message)` | Emit a log line |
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

Rules:

- `run` is an argv array, never a shell string.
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
