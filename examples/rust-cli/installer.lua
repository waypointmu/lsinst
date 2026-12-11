-- Rust CLI: a compiled binary with manual pages and shell completion.
-- This example shows a locked Cargo pipeline and a native binary install.
-- Read more: docs/ADAPTERS.md (binary/man/completion),
-- docs/BUILD-PIPELINE.md (pipeline), docs/SCRIPTING.md (authoring model).

installer.meta{
  id = "com.example.rustcli",
  short = "rust-cli",
  name = "Rust CLI",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/rust-cli",
  capabilities = { "network", "filesystem", "process" },
}

-- Authoring-only build. `--locked` keeps the dependency set reproducible.
installer.pipeline{
  steps = {
    { run = { "cargo", "build", "--release", "--locked" }, workdir = "." },
  },
  outputs = { "target/release/rust-cli" },
}

-- A normal user application: XDG bin, data, config, state, and cache.
installer.layout{ kind = "xdg" }

installer.component{
  id = "cli",
  title = "Command-line tool",
  default = true,

  source = {
    provider = "github",
    repo = "example/rust-cli",
    channels = { stable = "v*-rel" },
    asset = "rust-cli-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },

  payload = { kind = "archive" },

  install = {
    -- The binary and its documentation.
    binary = { from = "rust-cli", to = "bin/rust-cli" },
    man = { "rust-cli.1" },
    -- Install completion files for each supported shell.
    completion = {
      bash = "completions/rust-cli.bash",
      zsh = "completions/_rust-cli",
      fish = "completions/rust-cli.fish",
    },
    -- Add the bin directory to PATH if needed, reversibly.
    path = { dirs = { "bin" }, target = "auto" },
  },

  requires = {
    -- The binary is self-contained, but the installer may use a shell.
    commands = { "sh" },
  },

  update = { policy = "auto" },
}

installer.pages{
  "welcome",
  "scope",
  "directory",
  "review",
  "progress",
  "finish",
}
