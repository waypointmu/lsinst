# Optional build pipeline

LSI is not a build system. It can, however, drive one during authoring or CI so a
maintainer can go from source to artifacts and installer with one script.

The pipeline is optional and authoring-only. It is never part of the runtime
installer.

## Distinction

| Command | Runs the pipeline? | Purpose |
|---|---|---|
| `lsinst run` | No | Run an installer from source |
| `lsinst build` | No | Bake an installer from a script and artifacts |
| `lsinst package` | Yes | Run pipeline steps and produce application artifacts |
| `lsinst release` | Yes | Package, bake, and write checksums |

## Declaration

```lua
installer.pipeline{
  steps = {
    { run = { "cargo", "build", "--release" }, workdir = "src" },
    { run = { "npm", "ci" }, workdir = "ui" },
    { run = { "npm", "run", "build" }, workdir = "ui" },
  },
  outputs = {
    "src/target/release/app",
    "ui/dist",
  },
}
```

Read more: [SCRIPTING.md](SCRIPTING.md#optional-pipeline) and
[SECURITY.md](SECURITY.md#external-commands-and-embedded-scripts).

## Rules

- `run` is an argv array. Shell strings are forbidden. To run a shell script,
  invoke the interpreter explicitly, for example
  `{ run = { "/bin/sh", "scripts/build.sh" } }`.
- `workdir` stays inside the script directory or a declared source checkout.
- `outputs` must exist after the steps. They are hashed and recorded.
- `env` may add variables for a step; secrets must not be written to logs.
- `--offline` prevents network access.
- A failing step aborts packaging.
- Pipeline steps are not embedded in a baked installer by default.

## Examples

### Rust

```lua
installer.pipeline{
  steps = {
    { run = { "cargo", "build", "--release", "--locked" }, workdir = "src" },
  },
  outputs = { "src/target/release/app" },
}
```

Read more: [ADAPTERS.md](ADAPTERS.md#binary) and
[SCRIPTING.md](SCRIPTING.md#components).

### Python

```lua
installer.pipeline{
  steps = {
    { run = { "python3", "-m", "build", "--wheel" }, workdir = "." },
  },
  outputs = { "dist" },
}
```

Read more: [ADAPTERS.md](ADAPTERS.md#python).

### Node or Electron

```lua
installer.pipeline{
  steps = {
    { run = { "npm", "ci" }, workdir = "app" },
    { run = { "npm", "run", "build" }, workdir = "app" },
  },
  outputs = { "app/dist" },
}
```

Read more: [ADAPTERS.md](ADAPTERS.md#node-and-electron).

### Java

```lua
installer.pipeline{
  steps = {
    { run = { "./gradlew", "assemble" }, workdir = "." },
  },
  outputs = { "build/libs/app.jar" },
}
```

Read more: [ADAPTERS.md](ADAPTERS.md#java).

### C or C++

```lua
installer.pipeline{
  steps = {
    { run = { "cmake", "-S", ".", "-B", "build", "-DCMAKE_BUILD_TYPE=Release" } },
    { run = { "cmake", "--build", "build" } },
  },
  outputs = { "build/app" },
}
```

Read more: [ADAPTERS.md](ADAPTERS.md#libs) and
[DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md#5-library-search-paths).

### A shell build script

```lua
installer.pipeline{
  steps = {
    { run = { "/bin/sh", "scripts/build.sh" }, workdir = "." },
  },
  outputs = { "dist/app.tar.gz" },
}
```

The script is an ordinary project file at authoring time. It is not embedded in a
runtime installer unless the installer explicitly declares it as an asset.

Read more: [SCRIPTING.md](SCRIPTING.md#embedded-assets-and-external-commands)
and [SECURITY.md](SECURITY.md#external-commands-and-embedded-scripts).

## Outputs and provenance

Each output is hashed with SHA-256 and recorded. The record includes:

- the source repository and ref, when known;
- the pipeline steps that produced the artifact;
- the output digests;
- the tool versions reported by the build, when available.

This lets a release be traced back to source and steps.

## Security

- Never run pipeline steps from an untrusted script on a developer workstation
  without review; they are arbitrary commands.
- CI should run with a minimal token and no secrets in the environment unless the
  step needs them.
- `--offline` and a locked dependency set are recommended for reproducibility.
- Build outputs are untrusted until verified and packaged.

## CI sketch

```yaml
steps:
  - run: lsinst package installer.lua --format tar,deb,rpm --out dist
  - run: lsinst build installer.lua -o dist/Setup
  - run: lsinst release installer.lua
```

Read more: [CLI.md](CLI.md) and [RELEASES.md](RELEASES.md).

`lsinst release` is the convenience path: pipeline, packages, installer, and
checksums.
