# Contributing to LSI

LSI is documentation-first. The specification is the product; implementation
follows it.

## Before changing behavior

- Read `docs/SPEC.md`.
- For a normative change, open an issue and describe the change.
- Update the spec and every affected companion document in the same change.
- Keep the specification implementable by someone who is not using the reference
  implementation.

## Specification style

- `docs/SPEC.md` is normative and uses RFC 2119 / RFC 8174 keywords.
- Companion documents explain, compare, and give examples but do not redefine
  normative behavior.
- Keep the record format and update policy backward compatible. A breaking change
  requires a new format version (`lsi-2`), not a silent alteration of `lsi-1`.

## Documentation style

- One sentence per line is preferred for review diffs.
- Use tables for matrices and precedence rules.
- Every example must be valid Lua 5.1 syntax.
- Every file path shown in documentation is relative to the repository unless it
  is an install path.

## Implementation

The M0 foundation is in place. Current rules:

- Build and test with `GOWORK=off` (the module is nested in the squat workspace).
- The console runtime must build with `CGO_ENABLED=0`.
- The GUI runtime may use cgo and go-fltk.
- The runtime installer must never require an application toolchain.
- All network and filesystem access goes through the host; Lua scripts do not
  receive raw `io` or `os` access.
- Tests must cover offline operation, archive safety, checksum failure, and
  package-manager ownership.
- New behavior updates the specification and its tests in the same change.

## Licensing

By contributing, you agree that your contribution is licensed under the MIT
license, as described in `LICENSE`.
