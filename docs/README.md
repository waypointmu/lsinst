# LSI Documentation

Start with the [specification](SPEC.md). The other documents explain it, compare
it with existing tools, and show how to author installers.

## Reading order

1. [SPEC.md](SPEC.md) — the normative LSI 1.0 specification.
2. [DEVELOPMENT-PLAN.md](DEVELOPMENT-PLAN.md) — milestones, packages, tests, and release criteria.
3. [COMPARISON.md](COMPARISON.md) — why LSI exists and what it does not replace.
4. [METHODS.md](METHODS.md) — scopes, layouts, methods, precedence, and ownership.
5. [PATH.md](PATH.md) — shell detection and reversible user PATH integration.
6. [UPGRADES.md](UPGRADES.md) — update policy and the universal upgrade process.
7. [RELEASES.md](RELEASES.md) — GitHub discovery, channels, assets, and trust.
8. [SCRIPTING.md](SCRIPTING.md) — the Lua authoring model.
9. [CLI.md](CLI.md) — commands, flags, and exit codes.
10. [ARCHITECTURE.md](ARCHITECTURE.md) — compiler, runtime, fronts, and launcher.
11. [ADAPTERS.md](ADAPTERS.md) — polyglot installation adapters.
12. [DEVELOPER-GUIDANCE.md](DEVELOPER-GUIDANCE.md) — recommended application configuration and library search paths.
13. [BUILD-PIPELINE.md](BUILD-PIPELINE.md) — optional CI-only build orchestration.
14. [SECURITY.md](SECURITY.md) — verification, sandboxing, and privilege.
15. [NON-GOALS.md](NON-GOALS.md) — explicit boundaries.
16. [VALIDATION.md](VALIDATION.md) — what has been tested, with distro and window-manager results.
17. [GLOSSARY.md](GLOSSARY.md) — terms used throughout.

## Status

This repository is documentation-first. The specification is the product.
The M0 foundation and the runnable console core are implemented: Lua host,
release providers, user and global installs, PATH integration, desktop
validation, and Docker distro tests. GUI testing is next. See
[DEVELOPMENT-PLAN.md](DEVELOPMENT-PLAN.md) and [VALIDATION.md](VALIDATION.md).
