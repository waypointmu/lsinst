# Security

LSI runs downloaded code and writes files outside the current directory. Its
security model is conservative: verify first, least privilege, and fail closed.

The normative requirements are in [SPEC.md](SPEC.md), section 17.

## Threat model

LSI considers:

- a compromised or malicious release artifact;
- a compromised release metadata source;
- a malicious installer script;
- a malicious archive (traversal, symlink, device node, size bomb);
- an attacker-controlled environment variable;
- a local user trying to overwrite another user's installation;
- accidental overwrite of package-managed files;
- secrets leaking into logs.

LSI does not defend against a compromised kernel, a malicious root user, or a
vulnerable application after installation.

## Verification

- Remote artifacts use HTTPS.
- A checksum from release metadata or a named checksum file is verified before
  unpacking or installing.
- A missing checksum is a hard failure unless `--allow-unverified` is used. That
  flag warns and is recorded.
- Detached signatures over checksum files are supported in a later revision;
  required signatures fail closed.
- OS packages use the distribution's own signing and repository trust.

## Archive safety

Extraction must reject:

- absolute paths;
- `..` traversal;
- symlinks or hardlinks that escape the destination;
- device nodes, sockets, and FIFOs;
- entries that exceed declared size or count limits.

Extraction happens in a staging directory. Nothing is moved into place until
verification and extraction succeed.

## Lua sandbox

- Lua 5.1 only.
- No raw `io`, `os`, `package`, `debug`, or dynamic library loading.
- Capabilities are declared and enforced by the host:
  `network`, `filesystem`, `process`, `privilege`, `package-manager`.
- Instruction, memory, and wall-clock limits bound every hook.
- Scripts cannot inspect or modify the host process's environment beyond declared
  variables.
- Secrets are redacted from logs and error messages.

A malicious installer script is untrusted input. Users should install software
from sources they trust, and GUI fronts should show the publisher and source.

## Privilege

- User-scope installs never elevate.
- Global installs prefer the system package manager, which applies its own policy
  and authentication.
- For file-based global installs, elevation is requested for the smallest possible
  action with `sudo` or `pkexec`.
- Commands are argv arrays, never shell strings.
- The Lua interpreter never runs as root.
- Elevated helpers re-validate paths and refuse symlinked destinations outside
  the approved prefix.

## Ownership

- A copy owned by `dpkg`, `rpm`, `pacman`, `apk`, or Homebrew is never modified by
  LSI.
- Ownership is detected from both the record and the package database.
- Ambiguous ownership results in refusal with an explanation.
- A package-managed copy is recorded as such and uses the
  `package_manager` update policy.

## PATH profile editing

- Only user-owned files in the home directory are edited.
- User installs never elevate to edit a profile and never modify `/etc`.
- The directory is quoted safely; paths containing `:`, newlines, or control
  characters are rejected.
- Edits use a marked block, an atomic temporary file, preserved permissions, and
  a recorded backup.
- A symlinked profile is resolved to its target; the symlink is preserved.
- If the profile is not writable or the shell is unknown, LSI prints the exact
  line and records the failure; installation continues.
- Uninstall removes only the managed block and leaves user edits alone.

## External commands and embedded scripts

- External commands use argv arrays. Shell strings, interpolation, and `eval`
  are forbidden.
- A shell script is invoked through an explicit interpreter or a shebang. The
  interpreter must be present or the step fails with advice.
- Embedded assets are hashed in a baked installer and extracted to a private
  temporary directory.
- A script fetched at runtime must be verified like any other artifact.
- Commands run as the invoking user. Privileged steps use the explicit elevation
  helper and never run the Lua interpreter as root.
- Timeouts and output caps are enforced. A nonzero exit status aborts the step
  unless the script explicitly allows failure.
- Shell scripts are trusted installer content. Review them before baking or
  publishing an installer.
- Do not pass secrets through argv or environment variables; logs redact
  sensitive values.

## Records and integrity

- Records are written atomically with a temporary file and rename.
- The registry is protected by an exclusive lock.
- File digests in the record allow repair and tamper detection.
- Uninstall removes only recorded paths.
- User data and configuration are preserved unless explicitly requested.

## Logging

- Logs redact tokens, passwords, private keys, and authorization headers.
- A log file path can be chosen explicitly.
- Logs include the source of every artifact and the verification result.
- Sensitive environment variables are not dumped.

## Supply chain

- Release artifacts should be built reproducibly.
- Checksums should be published with the release.
- Signatures over checksums are recommended as the next step.
- Maintainers should protect release credentials and tag signing keys.
- CI should use minimal permissions and avoid building from untrusted pull
  requests with secrets available.

## Reporting

Report a security issue privately to the maintainers rather than opening a public
issue. Include the affected version, the method, and a minimal reproduction.
