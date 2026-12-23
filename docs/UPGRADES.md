# Upgrades, rollback, and migrations

LSI makes upgrades a property of the installation, not of the installer script
that happened to be used. The normative rules are in [SPEC.md](SPEC.md),
sections 12 and 13.

## The update policy

| Policy | Meaning | Who acts |
|---|---|---|
| `self` | The copy may be replaced by the application or `lsinst update`. | Application or `lsinst` |
| `package_manager` | A system package manager owns the files. | `apt`, `dnf`, `pacman`, `apk`, or `brew` |
| `manual` | The user downloads and runs a new installer. | User |
| `none` | Pinned; no checks or updates. | Nobody |

The policy is stored in the `lsi-1` record. It is derived from scope, method, and
detected ownership, and may be overridden only in the stricter direction.

### Derivation

```
explicit policy
  else managed_by != null        -> package_manager
  else scope == user             -> self
  else global + native method    -> package_manager
  else global + files            -> manual
  else                           -> manual
```

Read more: [SPEC.md](SPEC.md) section 13 and [METHODS.md](METHODS.md).

A package-managed copy can never be `self`. A user tarball install is `self`. A
global `/usr/local` file install defaults to `manual` because replacing it
requires elevation and is not an unattended operation.

## Checking

`lsinst check --app <id>` reads the record, resolves the newest release for the
recorded channel, compares versions semantically, and reports:

- current and latest versions;
- whether an update exists;
- the update policy;
- the exact next action.

It never modifies the installation.

```sh
lsinst check --app com.example.app
lsinst check --app com.example.app --json
```

Read more: [CLI.md](CLI.md) and [RELEASES.md](RELEASES.md).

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

Read more: [CLI.md](CLI.md) and [RELEASES.md](RELEASES.md).

## Applying a self-update

1. Read the record and confirm the policy is `self`.
2. Resolve and fetch the new artifact.
3. Verify checksums (and signatures when required).
4. Unpack into a staging directory on the same filesystem as the target.
5. Run `pre_upgrade`.
6. Replace files atomically where possible.
7. Run `migrate` when the previous version differs.
8. Run `post_upgrade` and `verify_install`.
9. Write the new record, keeping `previous` for rollback.
10. Report whether a restart is required.

A running executable on Linux can be replaced by rename. Scripts SHOULD declare
whether the application must restart, and MAY provide a restart action.

### New default components

In a wizard, an update keeps the recorded choices and also adds any component the new installer selects by default
that the installed version did not offer (the record's `selection.offered_components`; for a record without it, only
the installed components count as offered). A component that was offered and left out stays out. Dependencies come
with it, and nothing is added that needs a component the person left out or that is unavailable on this system (for
example widgets when no graphical client is installed). The review page lists them on a `New` line. Repair and
Change are unaffected.

## Applying a package-manager update

`lsinst update` refuses and reports the correct command:

| Manager | Command |
|---|---|
| Debian/Ubuntu | `sudo apt install --only-upgrade <package>` |
| Fedora/RHEL | `sudo dnf upgrade <package>` |
| Arch | `sudo pacman -Syu <package>` |
| Alpine | `sudo apk upgrade <package>` |
| Homebrew | `brew upgrade <formula>` |

`lsinst` never writes files owned by these managers. It may still detect that a
newer version exists and report it.

## Manual updates

For `manual`, the reported action includes the release page and the artifact name.
The user runs the new installer, which performs a normal upgrade in place.

## Rollback

An upgrade keeps enough information to restore the previous version:

- `previous` in the record, or
- a retained previous tree.

`lsinst rollback --app <id>`:

1. Refuses if the copy is package-managed.
2. Restores the previous files and integration.
3. Runs the migration hook in the reverse direction when one is declared.
4. Writes a new record with the restored version.
5. Reports success or the exact failure.

Rollback is best-effort for external state (databases, services). Scripts SHOULD
document what cannot be rolled back.

## PATH integration across upgrades and uninstall

- An upgrade leaves existing managed PATH blocks in place.
- A new version does not add a second block for the same directory.
- Uninstall removes only the blocks recorded in `integration.path_entries`.
- If the user edited a block, it is left in place and reported.
- If LSI created the profile and it contains nothing else, it may remove the
  file.
- User-added PATH entries are never removed.

## Migrations

A migration is a script hook that runs between versions:

```lua
installer.on("migrate", function(ctx)
  if ctx.previous and ctx.previous.version == "1.2.3" and ctx.version == "1.3.0" then
    -- move or rewrite application data
  end
end)
```

Read more: [SCRIPTING.md](SCRIPTING.md#hooks) and [SPEC.md](SPEC.md) section 12.

Rules:

- Migrations MUST be idempotent.
- A migration that fails MUST abort the upgrade and trigger rollback.
- Migrations MUST NOT require the old binary to remain installed unless the script
  explicitly keeps it.
- User data MUST NOT be deleted without explicit consent.

## Crash safety

- Downloads and unpacking happen in a staging area.
- The record is written atomically after success.
- A failed upgrade leaves the old record and old files recoverable.
- A lock prevents two concurrent operations on the same installation.
- Interrupted operations SHOULD be detected on the next run and reported.

## Version comparison and channels

Versions are semantic. Pre-release identifiers sort before their release;
numeric identifiers sort numerically.

Channels:

| Channel | Accepts |
|---|---|
| `stable` | Final releases only |
| `beta` | Beta and final |
| `alpha` | Alpha, beta, and final |
| `newest` | Newest, including prereleases |

An installation records the channel it followed. `lsinst update` uses the
recorded channel unless `--channel` is given.

## Failure behavior

| Situation | Behavior |
|---|---|
| Policy is `package_manager` | Refuse and print the package-manager command |
| Policy is `manual` | Refuse and print the release page and artifact |
| Policy is `none` | Refuse; explain that the copy is pinned |
| Checksum or signature failure | Abort before modifying files |
| Missing dependency after upgrade | Report and offer rollback |
| Migration failure | Abort and roll back |
| No record | Treat as a fresh install, not an upgrade |
