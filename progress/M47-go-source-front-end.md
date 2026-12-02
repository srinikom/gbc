# Progress: M47-go-source-front-end

## Current State  (rewritten each session)
- T1 done (aa0b6ae): DetectLang. T2 done (a9ffced): build constraints with the gbc tag. T3 done (09894c3): Result.Lowered with a byte-exact Go position map. T4 done (d632d4b): gbc compiles Go input through internal/gosrc and an overlay. Next: T5 (mixed packages fixture). Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved with 0040 decisions 1, 2 and 5; Go is the input language, GBC syntax retired for users (M53); gocompat fixtures stay on the GBC path until M53; errors show the GBC form only with -explain (T14 added).
- 2026-12-02 T4: CLI -clone/-rc accepted for Go input until M48 directives (needed for translate fixtures with // flags:); error[translate] is a new diagnostic category.
- 2026-12-02 T1: detection is syntactic (no go/types); Go-detected packages whose Go type check fails fall back to GBC until M53; -lang=go|gbc|auto overrides, the harness uses gbc for existing fixtures.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned the Go source mode track (0040, 0041; M47-M53); two reviews with the human; M47 approved and activated.

### Session: 2026-12-02, implementation (agent)
- Baseline make check green. T1: syntactic language detection with fixtures (aa0b6ae). Scan of existing fixtures: 47/148 run and 21/98 fail fixtures are Go syntax, so the harness must force -lang=gbc (T4).
- T2: gofiles.List with the gbc tag for gbc, without for the translator (a9ffced). Found: translating a package with gbc/!gbc twins fails (the lowered !gbc twin keeps its constraint and GBC excludes it); it failed before T2 too (duplicate declarations). T5 handles it.
- T3: Result.Lowered + GoOffset/GoPosition (09894c3).
- T4: gosrc + overlay; translator check moved onto the overlay (no temp dir); in-memory sources checked under a nonexistent root so the repo's go.mod does not apply; bench scripts pinned to -lang=gbc (d632d4b). The constraints module now translates and runs through the Go path (most of T5).
