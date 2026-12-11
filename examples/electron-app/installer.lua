-- Electron app: a bundled desktop application under the opt layout.
-- This example shows a Node build pipeline, the electron adapter, and the
-- runtime libraries Electron expects on Linux.
-- Read more: docs/ADAPTERS.md (electron), docs/METHODS.md (opt layout),
-- docs/DEVELOPER-GUIDANCE.md (runtime paths).

installer.meta{
  id = "com.example.electron",
  short = "electron-app",
  name = "Electron App",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/electron-app",
  -- No package-manager capability here: the user install is self-contained.
  capabilities = { "network", "filesystem", "process" },
}

-- Authoring-only build. The app and its assets are prepared before packaging.
installer.pipeline{
  steps = {
    { run = { "npm", "ci" }, workdir = "app" },
    { run = { "npm", "run", "build" }, workdir = "app" },
  },
  outputs = { "app/dist" },
}

-- Self-contained apps keep their tree under ~/.local/opt/<app> and put a small
-- wrapper in the bin directory.
installer.layout{ kind = "opt" }

installer.component{
  id = "app",
  title = "Desktop application",
  default = true,

  source = {
    provider = "github",
    repo = "example/electron-app",
    channels = { stable = "v*-rel" },
    asset = "electron-app-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },

  payload = { kind = "archive" },

  install = {
    -- The adapter installs the app tree, a launcher, a desktop entry, and icons.
    -- Electron ships its own runtime; only Linux integration libraries are
    -- external.
    electron = {
      app_dir = "app",
      executable = "electron-app",
      desktop = "electron-app.desktop",
      icon = "electron-app.png",
    },
  },

  -- Detect and advise; never install these silently.
  requires = {
    packages = {
      debian = { "libgtk-3-0", "libnss3", "libasound2", "libgbm1" },
      fedora = { "gtk3", "nss", "alsa-lib", "mesa-libgbm" },
      arch = { "gtk3", "nss", "alsa-lib", "mesa" },
      alpine = { "gtk+3.0", "nss", "alsa-lib", "mesa-gbm" },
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
