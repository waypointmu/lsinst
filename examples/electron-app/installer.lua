installer.meta{
  id = "com.example.electron",
  short = "electron-app",
  name = "Electron App",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/electron-app",
  capabilities = { "network", "filesystem", "process" },
}

installer.pipeline{
  steps = {
    { run = { "npm", "ci" }, workdir = "app" },
    { run = { "npm", "run", "build" }, workdir = "app" },
  },
  outputs = { "app/dist" },
}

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
    electron = {
      app_dir = "app",
      executable = "electron-app",
      desktop = "electron-app.desktop",
      icon = "electron-app.png",
    },
  },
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
