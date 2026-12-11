-- wpmu: a terminal application installed in the legacy ~/bin layout.
-- This example shows a GitHub release source, a home-bin layout, manual pages,
-- and reversible PATH integration.
-- Read more: docs/METHODS.md (layouts), docs/PATH.md (PATH integration),
-- docs/RELEASES.md (GitHub sources), docs/ADAPTERS.md (binary/man).

installer.meta{
  -- Stable identifier used by the record and registry.
  id = "org.waypointmu.wpmu",
  -- Short name used by {app} in layout paths.
  short = "wpmu",
  name = "WaypointMU (wpmu)",
  version = "0.2.0",
  license = "GPL-3.0-or-later",
  homepage = "https://github.com/waypointmu/wpmu",
  summary = "A TinyFugue-compatible terminal MU* client",
  -- The installer may use the network, write files, run tools, and ask the
  -- package manager about ownership.
  capabilities = { "network", "filesystem", "process", "package-manager" },
}

-- Preserve wpmu's existing layout: ~/bin/wpmu and ~/.wpmu/lib/wpmu.
-- The home-bin preset supports apps that already use an app-specific home.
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

  -- GitHub releases are discovered by channel. The asset template uses the
  -- release version and the target architecture.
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

  -- The release asset is a tarball.
  payload = { kind = "archive" },

  install = {
    -- Install the binary relative to the layout's bin directory.
    binary = { from = "bin/wpmu", to = "bin/wpmu" },
    -- Install the manual page into the layout's man tree.
    man = { "wpmu.1" },
    -- Offer to add the bin directory to PATH if it is missing.
    path = { dirs = { "bin" }, target = "auto" },
  },

  requires = {
    -- A POSIX shell is needed for the installer's helper paths.
    commands = { "sh" },
  },

  -- Derive self/package_manager/manual from scope, method, and ownership.
  update = { policy = "auto" },
}

-- Pages are declarative. The console, GUI, and silent fronts render the same
-- page sequence.
installer.pages{
  "welcome",
  "scope",
  "directory",
  "options",
  "review",
  "progress",
  "finish",
}
