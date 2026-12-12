# Release discovery and verification

LSI understands GitHub releases by default. The same model applies to other
providers through the same declarations. The normative rules are in
[SPEC.md](SPEC.md), section 7.

## The default provider

```lua
source = {
  provider = "github",
  repo = "example/mytool",
  channels = { stable = "v*-rel", beta = "v*-beta*", alpha = "v*-alpha*" },
  asset = "mytool-{version}-linux-{arch}.tar.gz",
  checksums = "SHA256SUMS",
}
```

Read more: [SCRIPTING.md](SCRIPTING.md#sources-and-payloads),
[METHODS.md](METHODS.md), and [CLI.md](CLI.md).

The provider:

1. Reads the repository's releases.
2. Filters drafts and releases that do not match the channel.
3. Sorts by semantic version.
4. Selects the newest qualifying release.
5. Matches the asset template for the platform.
6. Reads the checksum file and verifies the artifact before use.

## API and feed fallback

The primary source is the GitHub releases API. Shared IP addresses can hit the
unauthenticated rate limit. When the API is unavailable or rate-limited, the
provider MUST fall back to the repository's `releases.atom` feed. The feed does
not list assets; they are addressed by the conventional release download URL.

Both paths produce the same release selection. The fallback is transparent to the
installer script.

## Channels and tags

| Channel | Tag examples |
|---|---|
| `stable` | `v1.2.3-rel`, `v1.2.3` |
| `beta` | `v1.3.0-beta1`, `v1.3.0-beta.2` |
| `alpha` | `v1.4.0-alpha1`, `v1.4.0-alpha.3` |
| `newest` | Any valid version, including prereleases |

Final releases may use a `-rel` suffix, as many projects do. The suffix is stripped
for version comparison and file naming. Pre-release identifiers use semantic
versioning rules.

## Asset templates

Named placeholders are recommended:

| Placeholder | Value |
|---|---|
| `{version}` | Version without a leading `v` or `-rel` |
| `{os}` | `linux` |
| `{arch}` | `amd64`, `arm64`, `armv7`, and so on |
| `{libc}` | `glibc` or `musl` when known |
| `{distro}` | Distribution identifier when known |

Legacy `%s` placeholders are permitted: the first is the version, the second is
the platform label (`linux-amd64`).

A script SHOULD provide a function when asset names are irregular:

```lua
asset = function(release)
  return "app-" .. release.version .. "-linux-" .. release.arch .. ".tar.gz"
end
```

Read more: [SPEC.md](SPEC.md) section 7.3 and
[SCRIPTING.md](SCRIPTING.md#sources-and-payloads).

If no asset matches, the installer MUST fail and list the available assets.

## Checksums

A remote artifact MUST be verified before it is unpacked or installed. The
checksum comes from:

- a checksum file named by the script (`SHA256SUMS`, `checksums.txt`, and so on);
- release metadata, when the provider exposes a digest;
- a script-declared digest for a pinned artifact.

The checksum file format is the conventional `sha256sum` form: a 64-character
hex digest, whitespace, and a file name.

A missing entry is a hard failure. `--allow-unverified` is the only override and
MUST be recorded and warned about.

## Signatures

Signatures are optional in LSI 1.0 and are expected in a later revision.

- A detached signature over the checksum file (GPG or minisign) is the intended
  form.
- A required signature that fails MUST abort.
- A script MAY pin the public key or key fingerprint.
- OS package signing is separate: `.deb` and `.rpm` repositories use their own
  distribution keys.

## Caching

Release metadata and artifacts SHOULD be cached under the user cache directory,
keyed by origin and digest. Cached artifacts are re-verified before use.

`--offline` MUST prevent network access. It succeeds only when a verified cached
artifact and the necessary metadata are available.

## Mirrors and testing overrides

The following environment variables are RECOMMENDED for mirrors and tests:

| Variable | Purpose |
|---|---|
| `LSINST_REPO` | Override the repository identifier |
| `LSINST_API_BASE` | Override the release API base |
| `LSINST_WEB_BASE` | Override the release feed base |
| `LSINST_RELEASE_BASE` | Override the download base |

These variables MUST be ignored in privileged contexts.

## Native package version mapping

Pre-release versions do not sort the same way in every package format. When
generating native packages:

| Format | Mapping |
|---|---|
| Debian | `1.2.3-alpha.1` -> `1.2.3~alpha.1` (sorts before `1.2.3`) |
| RPM | `1.2.3-alpha.1` -> `1.2.3-0.alpha.1` or the distribution's convention |
| Arch | Use the upstream version with the pre-release suffix |

The mapping is recorded in the package metadata and in the `lsi-1` record.

## Other providers

The following provider names are reserved for future specifications:

- `gitlab`
- `gitea`
- `url` (a direct artifact URL)
- `path` (a local artifact)
- `git` (build from a ref)
- `static` (a signed static index)

A provider SHOULD expose the same information: versions, channels, assets,
checksums, and optional signatures. The lifecycle does not change when the
provider changes.
