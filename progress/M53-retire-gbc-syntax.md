# Progress: M53-retire-gbc-syntax

## Current State  (rewritten each session)
- All tasks T1-T8 done (2026-12-04). Implementation complete; next: close-out in a planning session.
- Decisions needed (human), for the close-out or a later plan:
  1. T7 step 2: when untagged GBC syntax becomes an error.
  2. T6 "fixture counts unchanged": met for annotations (756) and run/sched/pkgs counts; fail files went 100 -> 118 by splitting GBC-syntax-rule parts into gbcsyntax (confirm).
  3. Directive candidates found by T6/T8 (docs/limitations.md): sharing a captured variable between closures (now rejected, no directive), consuming value receivers (//gbc:recv own), function types with borrowed parameters/results, //gbc:borrows and //gbc:result on generics, borrows of map entries, reference variables declared before assignment, guards held across statements.
  4. Bugs left for maintenance (progress/maintenance.md, 2026-12-04 entries): //gbc:move silently ignored on a ref parameter, gbc run cannot pass program arguments, Go-input messages suggesting GBC syntax, and others.
- Doc-example verification scripts (T8) are in the session scratchpad only (t8a/check.py, t8b/check.sh): not kept in the repo.

## Decisions needed (human)
1. Approve, change or reject P1-P8. T2 is one sub-task per approved directive, as in M48.
2. T6 acceptance: change it to P8, or keep it and require P1 plus enough directives to reproduce every message.
3. Whether `Drop` without a directive (P3) is a bug to fix now (0040 says a class-2 divergence needs a directive) or waits for T2.
- 2026-12-04 (human, answering T2's P4 decision needed): option (b): named lifetimes leave M53; fixtures needing them stay gbc-tagged; the checker's per-field lifetimes and the directives are queued as M55-per-field-lifetimes (translator draft saved in docs/drafts/).
- 2026-12-04 (human): plan change requests approved and recorded in the plan's table: maps (T3), context and bufio (T4) stay GBC; the earlier T2/T6 (P1-P8) change recorded too. stdlib/AGENTS.md updated as proposed.

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 (review Q2).
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.
- 2026-12-04 (human, answering T1's report): proposals P1-P8 approved: //gbc:move, split inference, //gbc:drop, multi-source //gbc:result borrows and named lifetimes, per-site //gbc:shared, rwmutex revisit, GBC-syntax rule fixtures as gbc-tagged checker tests, go/types wording for Go's own errors (T6 acceptance becomes 'the same errors at the same lines; wording may be go/types' for Go's own errors').
- 2026-12-04 (human, answering T3's decision needed): converted standard-library packages are pre-lowered: Go sources are the source of truth, the generated GBC is checked in, and a test checks it is current.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (applied 2026-12-04 at the human's word) stdlib/AGENTS.md (M53 T3): "Packages are written in GBC" no longer holds for the converted packages. Proposed: "Converted packages are written in Go under `stdlib/gosrc/<path>` (with //gbc: directives; GBC-only parts in gbc-tagged files) and lowered with `go run ./stdlib/lower`; never edit their `stdlib/_src` files, which are generated. `unicode` tables: `go run ./stdlib/unicode/gen`, then `go run ./stdlib/lower`."
- testdata/AGENTS.md (M53 T6 wave 1): directive reference "internal/driver/fixture_test.go (run, fail, pkgs, gbcsyntax; package driver_test)"; new bullet: "Fixtures compile as gbc run/gbc check compile them: a fixture in Go syntax is lowered and its // ERROR lines are at Go lines; an annotation names the checker's category (move, borrow, ...) even though Go input shows error[translate]; translator-only errors are translate, go/types' errors type in go/types' words. Mark a move Go would copy with //gbc:move rather than dropping the expectation. A Go-syntax fixture that fails Go's type check is not compiled as GBC." New bullet: "gbcsyntax/{run,fail,pkgs/fail} holds the checker's tests of GBC syntax (M53 P7): rules only GBC syntax or GBC library signatures have, type rules Go enforces itself, the GBC loader; every file starts with //go:build gbc; no user-style programs there."

## Plan change requests
- (2026-12-04: all below approved by the human and recorded in the plan's "Plan changes" table.)
- 2026-12-04 (approved by the human, to be recorded in the plan's table by a planning session): T2 gets one sub-task per approved proposal (P1-P6; P7 and P8 change how T6 converts fixtures); T6 acceptance becomes "the same errors at the same lines; wording may be go/types' for Go's own errors" (P8).
- 2026-12-04 (T3, needs approval): `maps` leaves wave 1 and stays GBC. Its iterators lend `ref[V]` and have `copyable` variants (Keys, Values, All, valuesCopy, allCopy, collectRef), which Go plus directives cannot express; only Collect and Equal would be Go. Revisit if callback and iterator element modes get a directive.
- 2026-12-04 (T4, needs approval): `context` and `bufio` leave wave 2 and stay GBC. `context`: the `Context` interface is `cloneable` and `Value` returns `ref[any]`, and the implementation is `arc[mutex[cstate]]` handles and owning `*func()` closures; Go plus directives cannot declare the interface, so every caller's view of it would change. `bufio`: `Scanner[a]`, `Reader[a]` and `Writer[a]` are borrowing structs over `ref[io.Reader, a]` (an interface borrow, which `//gbc:borrows` does not cover: it is for slice and pointer fields), and `SplitFunc` is GBC's (advance, token start, token end, error) form, since a Go split function returns a sub-slice of its argument. Revisit with interface-borrow fields in `//gbc:borrows`.

## Blockers
- (none; T2's P4 decided by the human 2026-12-04, see Decisions. The analysis is in git history and in plans/queued/M55-per-field-lifetimes.md.)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: readiness report and proposals P1-P8 (above). Census script: scratchpad census.py (regex census over run/fail/sched/pkgs/stdlib); probe: the 21 GBC-syntax-free fail fixtures under `gbc check -lang go`, 47 of 90 expected errors reproduced verbatim.
- T2: P1 (da0b5d8), P2+P3+P4 multi-source (5a4ed87), P5 (76b3304), each with run and fail fixtures; affected package tests green before each commit. P4 named lifetimes blocked on the checker's together-tracking of struct lifetimes (Blockers); P6 settled by 0042. A Go method named Drop without `//gbc:drop` is now an error (none in testdata or stdlib needed one). The hints check now accepts a directive that also has a statement placement (`//gbc:shared`).
- T3: stdlib packages written in Go, pre-lowered. New: `stdlib/lower` (generator plus TestLoweredCurrent), `translate.Options.StdPath` with `driver.CheckStdOverlay` (the lowering is checked as the stdlib package, so gbc-tagged files may declare externs), and the translator no longer clones a borrowed string or copyable slice spread into `append` (it was an allocation per append in the lowered strings). Converted: cmp, unicode/utf8, unicode (the table generator writes to gosrc), strconv, strings, slices and sort. Functions with `ref[T]` callbacks or iterators stay in gbc-tagged files without Go twins. Differential tests (Strings, Iterators, Cmp, Strconv, Sort, Errors, Fmt) pass.
- T4: wave 2 converted (a973aab, 361ed0b, c26edfd, 9873b1e). os was converted by a worktree agent (499ecfa, cherry-picked). context and bufio stay GBC (plan change, approved). Found and fixed a codegen bug in the C headers (2aaef2b). time: the converter dropped pointers from ref/mut receivers (caught by the signature diff and fixed before commit); nextStdChunk and tzsetParse restructured to avoid copying borrowed strings. make check green at 9873b1e, sanitize ok.
- T6 wave 1 (worktree agent; cherry-picked 61a70f0, 3043ca4, dbcaef5, 4f5a812): harness on gosrc.Compile, gbcsyntax tree, plain-Go fixtures through the Go path, 12 fail fixtures re-baselined (P8). The agent had re-labelled the 48 annotations `translate` (the shown category); d00bf27 keeps the checker's category as an unprinted cause and restores move/borrow/send/type, so the fixtures still assert categories (requirements: "Assert the expected diagnostic category").
- T6 waves 2a (run, worktree agent) and 2b (fail, worktree agent) cherry-picked (b09b2f9..141649b, 3d0ad93-equivalents up to 3687dff); conflicts in 0040/limitations/testing.md and gobuild_test.go resolved; SHAs cited in 0040 remapped to this branch. make check at d00bf27 had timed out (driver at 30m under load 19); at 9249ed2 with the machine quiet: green, driver 616s. T6 done.
- T7 (c06d85d): deprecation warning for GBC syntax outside gbc-tagged files, silenced by -gbc-syntax; make check green. Step 2 left to the human.
- T8 (two worktree agents, cherry-picked): user-facing docs (README, directives.md, gbc_vs_go.md, gbc_vs_rust.md, 0001) and design docs 0002-0042 in Go + directives; 59 + 99 examples verified. The verification found a silent miscompilation (escaping closures and goroutine literals copied captured variables Go shares), fixed by rejecting it (df3736b, 338581a); plus d2025ec, 8a61038, 3b44a29/a6866c2. make check, sanitize and tsan green at ae040d5.
