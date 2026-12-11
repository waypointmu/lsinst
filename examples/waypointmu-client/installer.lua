installer.meta{
  id = "org.waypointmu.client",
  short = "waypointmu-client",
  name = "WaypointMU Client",
  version = "0.2.0",
  license = "GPL-3.0-or-later",
  homepage = "https://github.com/waypointmu/waypointmu-client",
  summary = "A graphical MU*/MUSH client",
  capabilities = { "network", "filesystem", "process", "package-manager" },
}

installer.layout{ kind = "xdg" }

installer.component{
  id = "client",
  title = "Desktop client",
  default = true,
  source = {
    provider = "github",
    repo = "waypointmu/waypointmu-client",
    channels = {
      stable = "v*-rel",
      beta = "v*-beta*",
      alpha = "v*-alpha*",
    },
    asset = "waypointmu-client-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = {
    binary = { from = "waypointmu-client", to = "bin/waypointmu-client" },
    desktop = {
      file = "waypointmu-client.desktop",
      icon = "waypointmu-client.png",
    },
    icon = { sizes = { "16", "32", "48", "64", "128", "256", "512", "1024" } },
    path = { dirs = { "bin" }, target = "auto" },
  },
  requires = {
    packages = {
      debian = { "libgtk-3-0", "libwebkit2gtk-4.1-0" },
      fedora = { "gtk3", "webkit2gtk4.1" },
      arch = { "gtk3", "webkit2gtk-4.1" },
      alpine = { "gtk+3.0", "webkit2gtk-4.1" },
    },
  },
  update = { policy = "auto" },
}

installer.pages{
  "welcome",
  "scope",
  "components",
  "directory",
  "options",
  "review",
  "progress",
  "finish",
}
