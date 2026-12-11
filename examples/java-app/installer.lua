-- Java app: a JAR installed with a JRE-checking wrapper.
-- This example shows a Gradle pipeline, the java adapter, desktop integration,
-- and a minimum JRE requirement.
-- Read more: docs/ADAPTERS.md (java), docs/BUILD-PIPELINE.md (pipeline),
-- docs/DEVELOPER-GUIDANCE.md (runtime paths).

installer.meta{
  id = "com.example.javaapp",
  short = "java-app",
  name = "Java App",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/java-app",
  capabilities = { "network", "filesystem", "process" },
}

-- Authoring-only build; not part of the runtime installer.
installer.pipeline{
  steps = {
    { run = { "./gradlew", "assemble" }, workdir = "." },
  },
  outputs = { "build/libs/java-app.jar" },
}

-- The JAR and wrapper live in XDG paths.
installer.layout{ kind = "xdg" }

installer.component{
  id = "app",
  title = "Java application",
  default = true,

  source = {
    provider = "github",
    repo = "example/java-app",
    channels = { stable = "v*-rel" },
    asset = "java-app-{version}.jar",
    checksums = "SHA256SUMS",
  },

  -- The payload is a single JAR.
  payload = { kind = "jar" },

  install = {
    -- The adapter installs the JAR and writes a wrapper that locates a JRE and
    -- runs `java -jar`.
    java = {
      jar = "java-app-{version}.jar",
      entry = "com.example.App",
      min_jre = "17",
    },
    -- Menu entry and icon for desktop users.
    desktop = {
      file = "java-app.desktop",
      icon = "java-app.png",
    },
    -- Add the wrapper directory to PATH if needed.
    path = { dirs = { "bin" }, target = "auto" },
  },

  requires = {
    -- Detect and advise; do not install a JRE silently.
    commands = { "java>=17" },
    packages = {
      debian = { "default-jre-headless" },
      fedora = { "java-17-openjdk-headless" },
      arch = { "jre17-openjdk-headless" },
      alpine = { "openjdk17-jre-headless" },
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
