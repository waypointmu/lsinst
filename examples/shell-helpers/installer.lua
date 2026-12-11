-- Shell helpers: installer helper scripts versus scripts installed into the app.
-- This example shows embedded assets, key-or-path lookup, lifecycle hooks, and
-- the files install action.
-- Read more: docs/SPEC.md section 5.6, docs/SCRIPTING.md (assets/commands),
-- docs/SECURITY.md (argv-only execution), docs/ADAPTERS.md (files).

installer.meta{
  id = "com.example.shellhelpers",
  short = "shell-helpers",
  name = "Shell Helpers Example",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/shell-helpers",
  -- process is required to run the helper scripts.
  capabilities = { "network", "filesystem", "process" },
}

-- A normal user application layout.
installer.layout{ kind = "xdg" }

-- Assets travel with the installer. They are extracted to a private temporary
-- directory and are NOT installed unless an install action says so.
-- The key is stable and unique; the path is the file in the project.
installer.assets{
  { key = "pre-install-script", path = "scripts/pre-install.sh", mode = "0755" },
  { key = "post-install-script", path = "scripts/post-install.sh", mode = "0755" },
}

-- Run the helper before files are installed. ctx:asset matches the key first,
-- then the path. The script is invoked through /bin/sh with an argv array.
installer.on("pre_install", function(ctx)
  ctx:run{
    argv = { "/bin/sh", ctx:asset("pre-install-script") },
    capability = "process",
    env = { APP_ID = "com.example.shellhelpers" },
    timeout = "30s",
  }
end)

-- The same behavior using the asset path instead of the key. Both are valid.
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
    -- The application command.
    binary = { from = "app", to = "bin/shell-helpers" },
    -- A script that becomes part of the installed application. It is copied
    -- into the target layout, recorded, and removed on uninstall.
    files = {
      {
        from = "scripts/maintenance.sh",
        to = "share/shell-helpers/maintenance.sh",
        mode = "0755",
      },
    },
    -- Add the bin directory to PATH if needed.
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
