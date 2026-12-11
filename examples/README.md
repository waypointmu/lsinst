# Examples

These are illustrative installer scripts. They show the intended shape of the
authoring model while the runtime is being implemented. Each file starts with a
`Read more` line pointing at the relevant specification and guides.

| Example | Shows | Read more |
|---|---|---|
| [wpmu](wpmu/installer.lua) | A Go terminal application, user and global tar/native installs | [METHODS](../docs/METHODS.md), [PATH](../docs/PATH.md), [SCRIPTING](../docs/SCRIPTING.md) |
| [waypointmu-client](waypointmu-client/installer.lua) | A GUI application with desktop integration and GTK/WebKit requirements | [METHODS](../docs/METHODS.md), [ADAPTERS](../docs/ADAPTERS.md), [DEVELOPER-GUIDANCE](../docs/DEVELOPER-GUIDANCE.md) |
| [python-cli](python-cli/installer.lua) | A Python wheel, virtual environment, and entry wrapper | [ADAPTERS](../docs/ADAPTERS.md), [BUILD-PIPELINE](../docs/BUILD-PIPELINE.md), [SCRIPTING](../docs/SCRIPTING.md) |
| [rust-cli](rust-cli/installer.lua) | A compiled binary with completion and manual pages | [ADAPTERS](../docs/ADAPTERS.md), [BUILD-PIPELINE](../docs/BUILD-PIPELINE.md), [SCRIPTING](../docs/SCRIPTING.md) |
| [electron-app](electron-app/installer.lua) | A bundled Electron application and runtime dependencies | [ADAPTERS](../docs/ADAPTERS.md), [METHODS](../docs/METHODS.md), [DEVELOPER-GUIDANCE](../docs/DEVELOPER-GUIDANCE.md) |
| [java-app](java-app/installer.lua) | A JAR, JRE detection, and a wrapper | [ADAPTERS](../docs/ADAPTERS.md), [DEVELOPER-GUIDANCE](../docs/DEVELOPER-GUIDANCE.md), [SCRIPTING](../docs/SCRIPTING.md) |
| [game-bundle](game-bundle/installer.lua) | A directory payload, launcher, saves, and graphics libraries | [ADAPTERS](../docs/ADAPTERS.md), [METHODS](../docs/METHODS.md), [DEVELOPER-GUIDANCE](../docs/DEVELOPER-GUIDANCE.md) |
| [shell-helpers](shell-helpers/installer.lua) | Installer helper scripts versus scripts installed into the application | [SPEC §5.6](../docs/SPEC.md), [SCRIPTING](../docs/SCRIPTING.md), [SECURITY](../docs/SECURITY.md) |

The scripts are not executed yet. They are contracts for the implementation and
tests for the specification.
