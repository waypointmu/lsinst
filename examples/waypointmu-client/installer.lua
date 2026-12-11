-- WaypointMU Client: a GUI application installed in the XDG layout.
-- This example shows desktop integration, icon installation, distro-specific
-- runtime requirements, and a components page for a product.
-- Read more: docs/METHODS.md (xdg layout), docs/ADAPTERS.md (desktop/icons),
-- docs/DEVELOPER-GUIDANCE.md (runtime config paths).

installer.meta{
  id = "org.waypointmu.client",
  short = "waypointmu-client",
  name = "WaypointMU Client",
  version = "0.2.0",
  license = "GPL-3.0-or-later",
  homepage = "https://github.com/waypointmu/waypointmu-client",
  summary = "A graphical MU*/MUSH client",
  -- Network for releases, filesystem for the install, process for helpers,
  -- package-manager for global native installs.
  capabilities = { "network", "filesystem", "process", "package-manager" },
}

-- New applications default to XDG: ~/.local/bin, ~/.local/share, ~/.config,
-- ~/.local/state, and ~/.cache.
installer.layout{ kind = "xdg" }

installer.component{
  id = "client",
  title = "Desktop client",
  default = true,

  -- The release provides a Linux tarball per architecture.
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
    -- The program goes into the selected bin directory.
    binary = { from = "waypointmu-client", to = "bin/waypointmu-client" },
    -- The desktop file and icon make it appear in the application menu.
    desktop = {
      file = "waypointmu-client.desktop",
      icon = "waypointmu-client.png",
    },
    -- Install the available icon sizes into hicolor.
    icon = { sizes = { "16", "32", "48", "64", "128", "256", "512", "1024" } },
    -- Also make the command reachable from a terminal if the user wants it.
    path = { dirs = { "bin" }, target = "auto" },
  },

  -- Runtime dependencies are detected and advised, not installed silently.
  -- Each distro maps to its own package names.
  requires = {
    packages = {
      debian = { "libgtk-3-0", "libwebkit2gtk-4.1-0" },
      fedora = { "gtk3", "webkit2gtk4.1" },
      arch = { "gtk3", "webkit2gtk-4.1" },
      alpine = { "gtk+3.0", "webkit2gtk-4.1" },
    },
  },

  -- User tarball installs self-update; deb/rpm installs defer to the package
  -- manager. The derived policy is recorded.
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
