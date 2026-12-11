# Glossary

| Term | Meaning |
|---|---|
| **Adapter** | Declarative or host-mediated logic that installs a payload kind or language-specific layout. |
| **Artifact** | A concrete file or directory produced by a release or build: tarball, deb, rpm, AppImage, wheel, jar, directory. |
| **Asset key** | A stable installer-local name used by `ctx:asset`; unique within the installer and not containing `/`. |
| **Bake** | Produce a self-contained installer from a script, optionally with payloads and a GUI front. |
| **Channel** | A release filter: `stable`, `beta`, `alpha`, `newest`, or a script-defined pattern. |
| **Component** | A selectable unit of installation within a product. |
| **Installed file** | A file declared in an install action, copied into the target layout, and recorded for uninstall. |
| **Installer asset** | A script, binary, template, or data file embedded with the installer and referenced by key or path; not installed unless an install action says so. |
| **Desktop entry** | A freedesktop `.desktop` file read by desktop environments, launchers, and file managers, not by window managers directly. |
| **DESTDIR / staged** | An installation into a caller-specified root, used by CI and packaging. |
| **Front** | The user interface: console, GUI, silent, or test. |
| **Global scope** | An installation for every user; prefers native packages. |
| **Hook** | A script function that runs at a defined point in the lifecycle. |
| **Installer script** | The Lua 5.1 `installer.lua` file that declares a product and its lifecycle. |
| **Layout** | The resolved purpose directories (`bin`, `lib`, `data`, `config`, `state`, `cache`, `opt`) chosen by a preset or explicit override. |
| **LSI** | Linux Scriptable Installer Manager. |
| **`lsi-1`** | The version 1 installation record format. |
| **Managed block** | A marked, idempotent section added to a shell profile and recorded for removal. |
| **Managed copy** | An installation owned by a system package manager. |
| **Method** | The installation mechanism: tar, files, deb, rpm, pacman, apk, appimage, brew, native, auto. |
| **Native package** | A distribution package (`.deb`, `.rpm`, `.pkg.tar.zst`, `.apk`). |
| **PATH integration** | A reversible, marked block added to a user's shell profile so a bin directory is on `PATH`. |
| **Payload** | The artifact form the runtime consumes for a component. |
| **Pipeline** | Optional authoring/CI build steps declared in the script. |
| **Product** | The top-level thing an installer installs, containing one or more components. |
| **Provider** | A source of releases and assets: GitHub, URL, path, git, static. |
| **Record** | The `lsi-1` JSON document describing an installation. |
| **Registry** | An index of records used by `lsinst list`. |
| **RPATH / RUNPATH** | An ELF header path that tells the dynamic loader where to find private libraries. |
| **XDG Base Directory** | The freedesktop specification for per-user config, data, state, cache, and runtime directories. |
| **Scope** | `user`, `global`, or `staged`. |
| **Self-update** | An installation whose update policy is `self`. |
| **Source** | Where artifacts are discovered. |
| **Update policy** | `self`, `package_manager`, `manual`, or `none`. |
| **User scope** | An installation for the current user only, without root. |
