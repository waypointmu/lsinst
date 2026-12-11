installer.meta{
  id = "com.example.game",
  short = "game",
  name = "Example Game",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/game",
  capabilities = { "network", "filesystem" },
}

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
    assets = {
      dir = "game",
      launcher = "game.sh",
      data = "share/game",
    },
    desktop = {
      file = "game.desktop",
      icon = "game.png",
    },
  },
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
