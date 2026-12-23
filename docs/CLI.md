# Command-line interface

The command is `lsinst`. An installer script is conventionally `installer.lua`.
The normative contract is in [SPEC.md](SPEC.md), section 15.

## Commands

| Command | Purpose |
|---|---|
| `lsinst run SCRIPT` | Run the installer from source |
| `lsinst build SCRIPT -o OUT` | Bake a self-contained installer |
| `lsinst package SCRIPT` | Run the optional pipeline and produce application artifacts |
| `lsinst release SCRIPT` | Package, bake, and write checksums |
| `lsinst check --app ID` | Report available upgrades |
| `lsinst update --app ID` | Apply an upgrade when the policy allows it |
| `lsinst uninstall --app ID` | Uninstall when ownership allows it |
| `lsinst rollback --app ID` | Restore the previous version |
| `lsinst repair --app ID` | Repair recorded files |
| `lsinst record --app ID` | Print the recorded installation |
| `lsinst list` | List recorded installations |
| `lsinst doctor SCRIPT` | Detect the environment, shell/profile, PATH, and dependencies |
| `lsinst plan SCRIPT` | Print the resolved plan without acting |
| `lsinst version` | Print the version |
| `lsinst help [COMMAND]` | Show help |

## An app that is already installed

Run again, an installer (a baked one, or `lsinst run SCRIPT`) finds the install record of its app, in the person's own
state and then in the system's. Interactively, in every wizard (graphical, full-screen text, plain), the first page is
then **maintenance**, in place of the welcome page: it says what is installed (version, who for, where) and offers

| Action | What it does |
|---|---|
| Update to X (the installer is newer) / Repair (the same version) / Reinstall X (the installer is older) | Installs over it, keeping the choices the record holds (`selection`: components, options, PATH): no questions, only the review. An update also adds a component the new installer selects by default that the installed version did not offer (`selection.offered_components`; a record without it counts only what was installed as offered), with what it needs, unless it is unavailable here or needs something that was offered before and left out. The review lists these on a `New` line |
| Change what is installed | The wizard again, starting from those choices |
| Uninstall | Removes it, by the record (elevated for a global install); one confirmation |

An install a package manager owns is not offered any of these (the page says to use the package manager). Unattended,
`--yes` installs over it as a plain install from the flags and defaults, as before; to remove it:

```sh
installer uninstall [--yes] [--scope user|global]     # a baked installer needs no --app: it is for one app
lsinst uninstall --app ID [--yes] [--scope user|global]
```

Without `--scope` the app is looked for in the person's own state and then the system's. `--events json` reports
progress as JSON lines (the graphical wizard uses it). An uninstall removes the recorded files and the folders they
leave empty (never a shared folder such as `~/.local/bin`), the PATH blocks, and runs what the script registered with
`ctx:at_uninstall` first.

`lsinst build` bakes an installer. `installer.pipeline` is the optional source
build section used by `package` and `release`; the two are not the same thing.

## Common flags

| Flag | Meaning |
|---|---|
| `--scope user\|global` | Installation scope |
| `--method METHOD` | Force a method |
| `--layout KIND` | Layout preset: `xdg`, `home-bin`, `opt`, `fhs`, `native`, `staged`, `custom` |
| `--prefix DIR` | Override the prefix |
| `--bindir DIR`, `--libdir DIR`, `--datadir DIR`, `--configdir DIR`, `--statedir DIR`, `--cachedir DIR` | Override a purpose directory |
| `--add-path`, `--no-add-path` | Force or suppress user PATH integration |
| `--path-target login\|rc\|both\|file\|auto` | Choose the profile kind |
| `--path-profile FILE` | Edit a specific profile file |
| `--shell NAME` | Override shell detection |
| `--root DIR` | Staged installation root |
| `--channel NAME` | Release channel |
| `--version VERSION` | Install a specific version |
| `--front auto\|console\|gui\|silent` | Select the front |
| `--yes`, `-y` | Accept defaults; also adds the PATH block unless `--no-add-path` is given |
| `--dry-run` | Resolve and verify without changing anything |
| `--offline` | Use only verified cached artifacts |
| `--allow-unverified` | Permit a missing checksum; warns and records it |
| `--json` | Machine-readable output |
| `--log-file PATH` | Write a log |
| `--no-color` | Disable color |

Command-specific flags:

| Flag | Command | Meaning |
|---|---|---|
| `-o OUT` | `build` | Output path for the baked installer |
| `--format LIST` | `package`, `release` | Comma-separated artifacts: `tar`, `deb`, `rpm`, `pacman`, `apk` |
| `--out DIR` | `package`, `release` | Output directory for artifacts |
| `--skip-pipeline` | `package`, `release` | Use existing artifacts instead of running the pipeline |

## PATH integration

When a user-scope component installs a command into a bin directory that is not
on `PATH`, LSI offers a managed profile block. Interactive installs ask;
`--yes` uses the login profile; `--no-add-path` suppresses the change.
`--path-target` and `--path-profile` override the detected profile. See
[PATH.md](PATH.md).

## Front selection

`--front` overrides detection. With `auto`:

1. Use the GUI when a graphical session is available, an interactive launch is
   present, and the GUI front initializes.
2. Otherwise use the console.
3. Never prompt when `--yes`, `--front silent`, `CI`, or no terminal is present.

A GUI that cannot initialize falls back to the console with a diagnostic.

## Examples

```sh
# Development run
lsinst run installer.lua

# Force the console and a legacy layout
lsinst run --console --scope user --layout home-bin installer.lua

# Print shell/profile/PATH diagnostics
lsinst doctor installer.lua --json

# Bake an installer
lsinst build installer.lua -o MyApp-Setup

# Build and package application artifacts
lsinst package installer.lua --format tar,deb,rpm --out dist/

# Produce everything and checksums
lsinst release installer.lua

# Check, update, roll back
lsinst check --app com.example.app --json
lsinst update --app com.example.app --yes
lsinst rollback --app com.example.app

# Inspect
lsinst list --json
lsinst record --app com.example.app
lsinst doctor installer.lua --json
```

Read more: [SCRIPTING.md](SCRIPTING.md) for the script,
[PATH.md](PATH.md) for PATH behavior, and [UPGRADES.md](UPGRADES.md) for
check/update/rollback.

## Machine-readable output

`--json` emits a stable object for scripting:

```json
{
  "app": "com.example.app",
  "current": "1.2.3",
  "latest": "1.3.0",
  "update": true,
  "policy": "self",
  "action": "lsinst update --app com.example.app"
}
```

Read more: [UPGRADES.md](UPGRADES.md) and [RELEASES.md](RELEASES.md).

Errors with `--json` include:

```json
{
  "error": {
    "code": "verification",
    "message": "SHA256SUMS has no entry for app-1.3.0-linux-amd64.tar.gz",
    "step": "verify"
  }
}
```

Read more: [SECURITY.md](SECURITY.md) and [SPEC.md](SPEC.md) section 15.4.

## Environment

| Variable | Purpose |
|---|---|
| `LSINST_FRONT` | Default front |
| `LSINST_REPO` | Release repository override |
| `LSINST_API_BASE` | Release API base override |
| `LSINST_WEB_BASE` | Release feed base override |
| `LSINST_RELEASE_BASE` | Download base override |
| `LSINST_NO_UPDATE_CHECK` | Disable automatic checks |
| `NO_COLOR` | Disable color |
| `CI` | Force non-interactive behavior |

Mirror and test overrides are ignored in privileged contexts.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | General failure |
| 2 | Usage error |
| 3 | Cancelled |
| 4 | Verification failure |
| 5 | Permission or privilege failure |
| 6 | Unsupported platform, method, or payload |
| 7 | Missing dependency |
| 8 | Update policy forbids the operation |
| 9 | Rollback failure |
| 10 | Network failure |

## Selecting components and answering from flags

| Flag | Meaning |
|---|---|
| `--component ID[,ID]` | Install these components and what they depend on (repeatable). A group id means its members. |
| `--exclude ID[,ID]` | Leave these out unless another selected component needs them. |
| `--opt ID=VALUE` | Set an `installer.option` (repeatable). |
| `--source auto\|bundled\|fetch\|ask` | `ask` uses the copy inside the installer unless a newer release exists online, and asks (default no) whether to take it; without a way to ask it keeps the bundled copy and says how to take the newer one. An installer option with the id `source` (`--opt source=auto`) sets the same from an options page. Use the copy inside the installer, download the newest release, or use the newer of the two (falling back to the bundled copy when the network fails). The script may set the default in `installer.meta{ source = ... }`. |
| `--answers FILE` | Read `scope`, `prefix`, `components`, `exclude`, `options`, `add_path` and `source` from JSON; flags override it. |
| `--events json` | Print progress as JSON lines (`step`, `log`, `info`, `done`). The graphical front and elevated installs use this. |
| `--front tui\|plain\|silent` | Terminal wizard, one question per line, or no output but errors. |

`lsinst inspect --json SCRIPT` prints the wizard description: pages, options,
the component tree with availability reasons and defaults, theme and launch step.

`lsinst session SCRIPT` is the JSON-lines protocol behind the graphical wizard.

## Baked installers

A baked installer accepts the same runtime flags that make sense without a script
argument:

```sh
./MyApp-Setup                          # desktop: graphical wizard; terminal: full-screen wizard
./MyApp-Setup --gui                    # force the graphical wizard
./MyApp-Setup --front plain            # one question per line
./MyApp-Setup --yes --scope user --component gui --exclude libs-extra
sudo ./MyApp-Setup --yes --scope global
./MyApp-Setup --dry-run --json
```

Read more: [ARCHITECTURE.md](ARCHITECTURE.md) and [SPEC.md](SPEC.md) section 4.2.

The baked installer resolves its own embedded script. Pipeline steps are never
included by default.
