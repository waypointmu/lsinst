installer.meta{
  id = "org.waypointmu.wpmu",
  short = "wpmu",
  name = "WaypointMU (wpmu)",
  version = "0.2.0",
  license = "GPL-3.0-or-later",
  homepage = "https://github.com/waypointmu/wpmu",
  summary = "A TinyFugue-compatible terminal MU* client",
  capabilities = { "network", "filesystem", "process", "package-manager" },
}

installer.layout{
  kind = "home-bin",
  home = "$HOME/.wpmu",
  bin = "$HOME/bin",
  lib = "$HOME/.wpmu/lib/wpmu",
  data = "$HOME/.wpmu",
  config = "$HOME/.wpmu",
  state = "$HOME/.wpmu",
  cache = "$XDG_CACHE_HOME/wpmu",
}

installer.component{
  id = "wpmu",
  title = "wpmu terminal client",
  default = true,
  source = {
    provider = "github",
    repo = "waypointmu/wpmu",
    channels = {
      stable = "v*-rel",
      beta = "v*-beta*",
      alpha = "v*-alpha*",
    },
    asset = "wpmu-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = {
    binary = { from = "bin/wpmu", to = "bin/wpmu" },
    man = { "wpmu.1" },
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
  "options",
  "review",
  "progress",
  "finish",
}
