installer.meta{
  id = "com.example.pythoncli",
  short = "python-cli",
  name = "Python CLI",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/python-cli",
  capabilities = { "network", "filesystem", "process" },
}

installer.pipeline{
  steps = {
    { run = { "python3", "-m", "build", "--wheel" }, workdir = "." },
  },
  outputs = { "dist" },
}

installer.layout{ kind = "xdg" }

installer.component{
  id = "cli",
  title = "Command-line tool",
  default = true,
  source = {
    provider = "github",
    repo = "example/python-cli",
    channels = { stable = "v*-rel" },
    asset = "python_cli-{version}-py3-none-any.whl",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "wheel" },
  install = {
    python = {
      package = "python_cli-{version}-py3-none-any.whl",
      entry = "python-cli",
      min = "3.10",
    },
    path = { dirs = { "bin" }, target = "auto" },
  },
  requires = {
    commands = { "python3>=3.10" },
    packages = {
      debian = { "python3" },
      fedora = { "python3" },
      arch = { "python" },
      alpine = { "python3" },
    },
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
