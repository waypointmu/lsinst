-- Python CLI: a wheel installed into a private virtual environment.
-- This example shows an optional authoring pipeline, the python adapter, and a
-- per-distro runtime requirement.
-- Read more: docs/ADAPTERS.md (python), docs/BUILD-PIPELINE.md (pipeline),
-- docs/SCRIPTING.md (authoring model).

installer.meta{
  id = "com.example.pythoncli",
  short = "python-cli",
  name = "Python CLI",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/python-cli",
  -- Network, filesystem, and process are enough; no package-manager calls.
  capabilities = { "network", "filesystem", "process" },
}

-- The pipeline runs only for `lsinst package` and `lsinst release`.
-- It never runs on the end user's machine and is not embedded in the installer.
installer.pipeline{
  steps = {
    { run = { "python3", "-m", "build", "--wheel" }, workdir = "." },
  },
  outputs = { "dist" },
}

-- The app lives in XDG paths; the venv lives under its data directory.
installer.layout{ kind = "xdg" }

installer.component{
  id = "cli",
  title = "Command-line tool",
  default = true,

  -- A wheel is the payload, but the release could also ship an sdist.
  source = {
    provider = "github",
    repo = "example/python-cli",
    channels = { stable = "v*-rel" },
    asset = "python_cli-{version}-py3-none-any.whl",
    checksums = "SHA256SUMS",
  },

  payload = { kind = "wheel" },

  install = {
    -- The adapter creates a venv, installs the wheel, and writes an entry
    -- wrapper into the selected bin directory.
    python = {
      package = "python_cli-{version}-py3-none-any.whl",
      entry = "python-cli",
      min = "3.10",
    },
    -- Offer the PATH block if the wrapper directory is not on PATH.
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
