# Progress: M35-translate-modules

## Current State  (rewritten each session)
- T1 done (b3ab243): gbc check accepts library packages. Next: T2 (module loading in the translator); work in progress kept in the session scratchpad (module.go draft).

## Decisions  (append-only, one line each)
- 2026-11-19 (planning, human): whole-module analysis (a package's translation may depend on its importers); library roots supported through gbc check on non-main packages; proof point = bank and inventory fixtures split into modules.

- 2026-11-19 (T1): gbc check on a main package keeps the full pipeline (including codegen, as before); only a library root skips codegen.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-19, planning
- Probed: gbc translate rejects local imports and non-main packages; gbc check rejects non-main packages. Wrote 0031 (accepted), the plan and tasks; approved by the human.

### Session: 2026-11-19, implementation (T1)
- driver.CheckPaths + Loader.Library; fixtures pkgs/lib/shapes, pkgs/libfail/borrow; TestPkgLibFixtures. make check green. Commit b3ab243.
