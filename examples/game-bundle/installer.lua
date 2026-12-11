-- Game bundle: a directory payload installed under the opt layout.
-- This example shows a large asset tree, a launcher, desktop integration, and
-- graphics-library requirements.
-- Read more: docs/ADAPTERS.md (assets/libs), docs/METHODS.md (opt layout),
-- docs/DEVELOPER-GUIDANCE.md (data versus save paths).

installer.meta{
  id = "com.example.game",
  short = "game",
  name = "Example Game",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/game",
  -- A game does not need process capability unless its installer runs helpers.
  capabilities = { "network", "filesystem" },
}

-- Self-contained game tree under ~/.local/opt/<app>.
installer.layout{ kind = "opt" }

installer.component{
  id = "game",
  title = "Game and data",
  default = true,

  source = {
    provider = "github",
    repo = "example/game",
    channels = { stable = "v*-rel" },
    asset = "game-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },

  payload = { kind = "archive" },

  install = {
    -- Install the game tree, a launcher, and the read-only data directory.
    -- User saves should live under the app's state/data directory, not here.
    assets = {
      dir = "game",
      launcher = "game.sh",
      data = "share/game",
    },
    -- Desktop entry and icon.
    desktop = {
      file = "game.desktop",
      icon = "game.png",
    },
  },

  -- Detect and advise. SDL2 and OpenGL are common game runtime libraries.
  requires = {
    libs = { "libSDL2-2.0.so.0", "libGL.so.1" },
    packages = {
      debian = { "libsdl2-2.0-0", "libgl1" },
      fedora = { "SDL2", "mesa-libGL" },
      arch = { "sdl2", "mesa" },
      alpine = { "sdl2", "mesa" },
    },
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
