# User PATH integration

LSI only offers PATH integration when a user-scope component installs a command
into a `bin` directory. The goal is to make the command reachable without
silently rewriting shell configuration.

The normative rules are in [SPEC.md](SPEC.md), section 10.4.

## Why it matters

Some distributions add `~/.local/bin` and `~/bin` to `PATH`; others do not.

| Distro | `~/bin` | `~/.local/bin` |
|---|---|---|
| Debian | yes, if it exists | yes, if it exists |
| Ubuntu | yes, if it exists | yes, if it exists |
| Fedora | yes | yes |
| openSUSE | yes | yes |
| Arch | no by default | no by default |
| Alpine | no by default | no by default |

On Arch and Alpine the user must add the directory manually. LSI detects that and
offers the change.

## Detection

1. **Login shell** from the user database (`getent passwd "$USER"` or
   `/etc/passwd`).
2. **Current shell** from the parent process when `lsinst` runs from a terminal,
   else `$SHELL`, else the login shell.
3. **Target shell** precedence: `--shell`, then the current shell, then the
   login shell.
4. **PATH check**: is the selected bin directory already in the current `PATH`?
5. **Profile check**: does the target profile already contain the directory or an
   LSI block?

LSI does not source user profiles during installation. `lsinst doctor` may run a
login shell with a timeout, clearly labeled, to verify the login `PATH`.

## Profile selection

| Shell | File to edit |
|---|---|
| bash | first existing of `~/.bash_profile`, `~/.bash_login`, `~/.profile`; create `~/.profile` if none |
| zsh | `~/.zprofile` if present, else `~/.zshrc` if present, else create `~/.zprofile` |
| fish | `~/.config/fish/config.fish`; create the directory |
| sh / dash / ash | `~/.profile`; create if none |
| ksh / mksh | `~/.profile`; create if none |
| csh / tcsh | `~/.tcshrc` if present, else `~/.cshrc`; create `~/.cshrc` if none |
| nushell / elvish / xonsh | not edited in v1; print the line |

If the login and current shells differ, interactive mode shows both. Unattended
mode uses the target shell with the profile above.

## Target choices

| Target | Meaning |
|---|---|
| `login` | The login profile for the shell. Recommended. |
| `rc` | The interactive startup file (`.bashrc`, `.zshrc`, fish config). |
| `both` | Both, with the same idempotent block. |
| `file` | The file given by `--path-profile`. |
| `auto` | `login`, or `file` when a profile was given. |

Interactive installs ask. `--yes` uses `login` unless `--path-target` or
`--path-profile` is given.

A script can ask for a target for its component (`install.path.target`, see SCRIPTING.md); `--path-target`
wins over it, and `auto` is what is used when neither says. A program meant to be run from a terminal that was
opened without logging in again (a terminal emulator starts non-login shells, which read `.bashrc`, not
`.profile`) should ask for `both`.

## Managed blocks

POSIX shells (`bash`, `zsh`, `sh`, `dash`, `ash`, `ksh`):

```sh
# >>> lsinst path >>>
_lsinst_path="$HOME/.local/bin"
case ":$PATH:" in
  *":$_lsinst_path:"*) ;;
  *) PATH="$_lsinst_path:$PATH"; export PATH ;;
esac
unset _lsinst_path
# <<< lsinst path <<<
```

Read more: [SPEC.md](SPEC.md) section 10.4 and
[SECURITY.md](SECURITY.md#path-profile-editing).

Fish:

```fish
# >>> lsinst path >>>
if not contains -- $HOME/.local/bin $PATH
    set -gx PATH $HOME/.local/bin $PATH
end
# <<< lsinst path <<<
```

Read more: [SCRIPTING.md](SCRIPTING.md#embedded-assets-and-external-commands)
for command execution.

csh/tcsh:

```csh
# >>> lsinst path >>>
if ( ":$PATH:" !~ *":$HOME/.local/bin:"* ) then
    setenv PATH "$HOME/.local/bin:$PATH"
endif
# <<< lsinst path <<<
```

Read more: [SPEC.md](SPEC.md) section 10.4,
[SCRIPTING.md](SCRIPTING.md#embedded-assets-and-external-commands), and
[SECURITY.md](SECURITY.md#path-profile-editing).

Rules:

- The block is idempotent: replace an existing block, never duplicate it.
- If the directory is already added by the user, leave it alone.
- Preserve file mode and newline style.
- Write through a temporary file and rename.
- Follow a symlinked profile to its target; keep the symlink.
- Quote spaces and single quotes safely.
- Reject directories containing `:` or a newline.
- Never edit `/etc` or a file not owned by the user.

## Consent and flags

| Flag | Effect |
|---|---|
| `--add-path` | Perform the change when possible; report otherwise. |
| `--no-add-path` | Never edit; print the line. |
| `--path-target login\|rc\|both\|file\|auto` | Choose the profile kind. |
| `--path-profile FILE` | Edit this file. |
| `--shell NAME` | Use this shell instead of detection. |
| `--yes` | Accept the default `login` target without prompting. |
| `--dry-run` | Print the block and target without writing. |

Interactive default is to ask. `--yes` auto-adds. `--no-add-path` always wins.

## Record and uninstall

Each change is recorded:

```json
"integration": {
  "path_entries": [
    {
      "dir": "/home/u/.local/bin",
      "shell": "zsh",
      "profile": "/home/u/.zprofile",
      "marker": "lsinst path",
      "digest": "sha256:...",
      "created_file": false,
      "backup": "/home/u/.local/state/lsinst/backups/...",
      "status": "added"
    }
  ]
}
```

Read more: [SPEC.md](SPEC.md) section 11 and
[UPGRADES.md](UPGRADES.md#path-integration-across-upgrades-and-uninstall).

Uninstall removes only the managed block. If LSI created the file and it contains
nothing else, it may remove the file. If the user edited the block, it is left in
place and reported.

## Skip cases

- Global install: system bin directories are already on `PATH`.
- GUI-only app with no command-line binary: desktop entries use absolute `Exec`.
- Directory already on `PATH`.
- Unknown shell: print the exact line.
- Profile is not writable: warn, record `failed`, continue.

## Verification

- After editing, confirm the block exists and tell the user to open a new
  terminal or log in again.
- Do not execute user profiles during installation by default.
- `lsinst doctor` may verify the login `PATH` with a timeout.
- `--dry-run` prints the exact change.

## Security

- Only user-owned files in the home directory.
- No root, no `/etc`, no system-wide profile edits for user installs.
- Quote the directory; reject unsafe characters.
- Atomic write, preserved permissions, backup recorded.
- A symlinked profile is resolved to its target; the symlink stays.
- The block is the only content removed by uninstall.
