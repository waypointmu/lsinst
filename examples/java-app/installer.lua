installer.meta{
  id = "com.example.javaapp",
  short = "java-app",
  name = "Java App",
  version = "1.0.0",
  license = "MIT",
  homepage = "https://example.com/java-app",
  capabilities = { "network", "filesystem", "process" },
}

installer.pipeline{
  steps = {
    { run = { "./gradlew", "assemble" }, workdir = "." },
  },
  outputs = { "build/libs/java-app.jar" },
}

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
  payload = { kind = "jar" },
  install = {
    java = {
      jar = "java-app-{version}.jar",
      entry = "com.example.App",
      min_jre = "17",
    },
    desktop = {
      file = "java-app.desktop",
      icon = "java-app.png",
    },
    path = { dirs = { "bin" }, target = "auto" },
  },
  requires = {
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
