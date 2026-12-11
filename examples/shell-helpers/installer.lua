installer.meta{
  id = "com.example.shellhelpers",
  short = "shell-helpers",
  name = "Shell Helpers Example",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/shell-helpers",
  capabilities = { "network", "filesystem", "process" },
}

installer.layout{ kind = "xdg" }

installer.assets{
  { key = "pre-install-script", path = "scripts/pre-install.sh", mode = "0755" },
  { key = "post-install-script", path = "scripts/post-install.sh", mode = "0755" },
}

installer.on("pre_install", function(ctx)
  ctx:run{
    argv = { "/bin/sh", ctx:asset("pre-install-script") },
    capability = "process",
    env = { APP_ID = "com.example.shellhelpers" },
    timeout = "30s",
  }
end)

installer.on("post_install", function(ctx)
  ctx:run{
    argv = { "/bin/sh", ctx:asset("scripts/post-install.sh") },
    capability = "process",
    timeout = "30s",
  }
end)

installer.component{
  id = "app",
  title = "Shell helpers example",
  default = true,
  source = {
    provider = "github",
    repo = "example/shell-helpers",
    channels = { stable = "v*-rel" },
    asset = "shell-helpers-{version}-linux-{arch}.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = {
    binary = { from = "app", to = "bin/shell-helpers" },
    files = {
      {
        from = "scripts/maintenance.sh",
        to = "share/shell-helpers/maintenance.sh",
        mode = "0755",
      },
    },
    path = { dirs = { "bin" }, target = "auto" },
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
