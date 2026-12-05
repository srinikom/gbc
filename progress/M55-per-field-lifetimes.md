# Progress: M55-per-field-lifetimes

## Current State  (rewritten each session)
- T1 done: the borrow checker keeps one loan set per lifetime parameter of a borrowing struct with several (0049 decisions 1-6, 8).
- T2 done: `//gbc:borrows k v` and `//gbc:lifetime k` translate (0049 decision 7).
- T3 done: rescan found nothing to convert (reason below); doc sweep; drafts removed. All tasks done; the plan is ready for close-out by the coordinator.
- Left for the coordinator: full `make check` on merge.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): new design doc 0049 amending 0008 and 0025; loan sets by lifetime-parameter position, union where a position is unknown.
- 2026-12-05 (planning, delegated): no receiver bounds; inference from the receiver type and field types.
- 2026-12-05 (planning, delegated): elided positions of a mut[S] pointee are distinct (a callee cannot move data between them); positions sharing a lifetime are merged in the caller after the call.
- 2026-12-05 (planning, delegated): no gbcsyntax fixture has a struct with two lifetimes; T3 rescans after the directives land.
- 2026-12-05 (T1, delegated, soundness-preserving): new 0049 decision 8. Opaque calls (interface, method value) carry no signature to merge positions by, so a method whose receiver names one lifetime twice (mut[S[a, a]]) cannot satisfy an interface method or be a method value; a closure calling it on a captured variable is rejected in its body. Chosen as the restrictive option (the alternative, merging positions at the conversion, was not needed by any program).
- 2026-12-05 (T1): a store the checker cannot attribute to one position must be allowed in every position it may reach (intersection of the allowed origins).
- 2026-12-05 (T2): an unknown //gbc:lifetime name is reported once; the field then counts as named (no second "holds borrowed data" error).
- 2026-12-05 (T3): no gbcsyntax fixture converts: lifetime_annots_gbc.go's two-lifetime cases are callee-side signature checks (badReturn2[a, b lifetime], stores/returns tied to one of several parameters), which Go input cannot produce because the translator assigns parameter lifetimes from their use.
- 2026-12-05 (T2): translator gaps met and left (rejections, so safe): a field assigned from another field in Go ("both owns and borrows"), a function returning a local entry's key under //gbc:result borrows(keys) ("not data of keys"). Recorded in 0049's T2 notes; candidates for M61-translator-corpus-gaps.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote 0049, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, implementation (T1)
- Per-position loan sets in internal/borrow (slots.go); per-position return/store checks, flows and merges; type rule for mut[S[a, a]] receivers through interfaces and method values (found by an adversarial probe). GBC-syntax run, fail, types and adversarial fixtures; 0008, 0049, limitations, testing docs. Driver fixture tests, borrow, types and translate tests green.

### Session: 2026-12-05, implementation (T2)
- Applied the M53 translator draft; translate, run (gocompat), gosrc (TestBorrowsNamed), translate/fail and Go fail/adversarial fixtures; directives.md, 0025, 0049, testing docs. gosrc, directive, translate and driver fixture tests green.

### Session: 2026-12-05, implementation (T3)
- Rescanned gbcsyntax (nothing converts); doc sweep (limitations, gbc-syntax, gbc_vs_go, gbc_vs_rust, 0001, 0008, 0040); drafts removed.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
