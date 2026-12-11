# Examples

These are illustrative installer scripts. They show the intended shape of the
authoring model while the runtime is being implemented.

| Example | Shows |
|---|---|
| [wpmu](wpmu/installer.lua) | A Go terminal application, user and global tar/native installs |
| [waypointmu-client](waypointmu-client/installer.lua) | A GUI application with desktop integration and GTK/WebKit requirements |
| [python-cli](python-cli/installer.lua) | A Python wheel, virtual environment, and entry wrapper |
| [rust-cli](rust-cli/installer.lua) | A compiled binary with completion and manual pages |
| [electron-app](electron-app/installer.lua) | A bundled Electron application and runtime dependencies |
| [java-app](java-app/installer.lua) | A JAR, JRE detection, and a wrapper |
| [game-bundle](game-bundle/installer.lua) | A directory payload, launcher, saves, and graphics libraries |
| [shell-helpers](shell-helpers/installer.lua) | Installer helper scripts versus scripts installed into the application |

The scripts are not executed yet. They are contracts for the implementation and
tests for the specification.
