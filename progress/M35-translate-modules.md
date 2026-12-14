# Progress: M35-translate-modules

## Current State  (rewritten each session)
- **Closed 2026-11-20** (planning session, close-out): all tasks done, milestone acceptance met; retrospective in the plan; plan moved to `plans/done/`.

## Decisions  (append-only, one line each)
- 2026-11-19 (planning, human): whole-module analysis (a package's translation may depend on its importers); library roots supported through gbc check on non-main packages; proof point = bank and inventory fixtures split into modules.

- 2026-11-19 (T1): gbc check on a main package keeps the full pipeline (including codegen, as before); only a library root skips codegen.
- 2026-11-19 (T2): a root reaching no local package keeps path "main" and base-name output, so single-package translations are byte-identical; generated helpers go into the file that first needs them (one per package).
- 2026-11-19 (T3): fixtures use couplings the single-package translator already supports; drafts that failed as single files too (rc methods on the rc type, a map of function values, T any element copies, a constructor returning a borrowing struct) are existing limits, not M35 work.
- 2026-11-19 (T3): the cross-package inference failure was a GBC checker bug, fixed as maintenance (4ca3fd5) rather than worked around in the translator.
- 2026-11-20 (close-out): closed at the human's request.

## Proposed AGENTS.md changes  (human reviews, then edits)
- Sanitizer runs need the system linker first in PATH on this machine (`env PATH=/usr/bin:/bin:$PATH make sanitize`): with Homebrew's binutils first, every ASan link fails on libstdc++ GLIBC symbols. Could become a Makefile default (CC/LD pinned for sanitize) as a maintenance fix.

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-19, planning
- Probed: gbc translate rejects local imports and non-main packages; gbc check rejects non-main packages. Wrote 0031 (accepted), the plan and tasks; approved by the human.

### Session: 2026-11-19, implementation (T1)
- driver.CheckPaths + Loader.Library; fixtures pkgs/lib/shapes, pkgs/libfail/borrow; TestPkgLibFixtures. make check green. Commit 29789f5.

### Session: 2026-11-19, implementation (T2-T5)
- T2 module loading (cf42fb5); T3 coupling fixtures, qualified borrowing-struct literal fix, checker inference fix 4ca3fd5 (0b07e0c); T4 library roots (a73b5b6); T5 bank/inventory split, sanitize, fuzz, docs (f7d8106).
- Found: sanitized links fail with Homebrew ld first in PATH (environment); ran sanitize with the system toolchain first.

### Session: 2026-11-20, planning (close-out)
- Retrospective written into the plan; status done, shipped 2026-11-20; plan moved to plans/done/; 0016 "Still rejected" imports wording updated.
