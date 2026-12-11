installer.meta{
  id = "com.example.rustcli",
  short = "rust-cli",
  name = "Rust CLI",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/rust-cli",
  capabilities = { "network", "filesystem", "process" },
}

installer.pipeline{
  steps = {
    { run = { "cargo", "build", "--release", "--locked" }, workdir = "." },
  },
  outputs = { "target/release/rust-cli" },
}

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
    binary = { from = "rust-cli", to = "bin/rust-cli" },
    man = { "rust-cli.1" },
    completion = {
      bash = "completions/rust-cli.bash",
      zsh = "completions/_rust-cli",
      fish = "completions/rust-cli.fish",
    },
    path = { dirs = { "bin" }, target = "auto" },
  },
  requires = {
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
