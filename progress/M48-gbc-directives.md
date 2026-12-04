# Progress: M48-gbc-directives

## Current State  (rewritten each session)
- Done 2026-12-03: T1, T2, T5, T6 (8e66eb5), T7 (9fcacc3), T8 (82e5877), T12 (67f9108), T16 (0f286d5). T10 (cf9800a), T9 (a31e8a9), T11 (6920b75), T13 (47c6368) done. T9's compile-time re-lock check (970bdcf) done. T14 (edc37c4) done. T15 (f619c90) done. T17 (fd887cd) done. T18 (abb2feb) done. Stdout idle flush done (a4c0b7a, maintenance; check, sanitize, tsan green). T3 (52d48dc) done. T4 (8aa3dca) done. T19 (523ae9b) done. T20 (8f8a02a) done. T21 (fc0574c) done. T22 (5e5d8e0) done. T23 (c2ec6c7) done. T24 (f84bb1a) done. T25 (847879a), T26 (aa1b6f6) done. All 26 tasks done; full make check green at 847879a. Next: close-out (planning session: retrospective, status done, move to plans/done). T3 and T4 wait for the directives they concern (Decisions).
- T12 and T16 were implemented by parallel agents in worktrees at the human's request ("if others can be run in parallel go for it") and cherry-picked; marking several tasks in_progress then failed roadmap-check (at most one per plan), so further tasks run one at a time (human, review 2026-12-03).

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 decisions 3, 4 and 7.
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

- 2026-12-03 (implementation): T3 (stale directives; its description says "Needs first: any directive") and T4 (suggest the directive in each diagnostic it resolves) are done after the directives they concern exist (T5-T16), not in ID order: a stale check needs a directive that has an effect, and suggesting a directive that does nothing yet would mislead.
- 2026-12-03 (T8): pointer-receiver methods of rc types get inferred ref/mut receivers and are called through Borrow()/BorrowMut(); this also fixes them under -rc (previously rejected as "invalid receiver type rc[cell[T]]").
- 2026-12-03 (T12): same-package inference of interface method mutability kept (equivalent to an implicit mark in the interface's package); cross-package needs //gbc:mut. translate/mod/ifacemut gained the directive.
- 2026-12-03 (T16): reachability roots are main, init and package initializers (library builds: the root package's exported API); converting a value with an unsupported method to any interface counts as reaching it.
- 2026-12-03 (review, human): tasks of one plan run one at a time (parallel proposal declined); T12's rule accepted as implemented (same-package inference kept, cross-package needs //gbc:mut); T3/T4 stay after the directive tasks; translator warnings missing from Go-input builds to be fixed as maintenance.
- 2026-12-03 (T10): //gbc:weak on a field of type *T makes T shared (rc[cell[T]]) when it is not marked //gbc:shared already (a weak pointer needs rc owners); 0040's Node example has only the weak mark. Either reading is memory-safe; the implied one compiles the doc's example as written.
- 2026-12-03 (review, human): T9 takes option B: values of //gbc:shared sync types use a checked mutex that records its owning goroutine and panics on re-lock (with the Go line, like cell borrows); the plain mutex[T] is unchanged. T9 unblocked. T10's rules kept: methods that keep their receiver as a handle become functions; //gbc:weak implies //gbc:shared on the element type.
- 2026-12-03 review: //gbc:shared sync reads take the exclusive lock (no rwmutex); listed in limitations.md.
- 2026-12-03 review: T11 access to a //gbc:guards field without its mutex held is a translator error ("x.f is guarded by mu; lock mu first").
- 2026-12-03 review: T11 guarded mutexes use plain Lock (re-lock deadlocks, as in Go), not LockChecked.
- 2026-12-03 review (human): this branch is expected to replace main, so decisions are made for this branch (e.g. M40-owned items that are wrong here get fixed here).
- 2026-12-03 review (human): M54 is planned after this branch's milestones.
- 2026-12-03 review (human): re-locking a //gbc:shared sync value is a compile error (by type; unknown call targets followed conservatively), with LockChecked's run-time panic kept as the backstop; the LockChecked proposal request stays open.
- 2026-12-03 review (human): stdout is flushed when the program goes idle (no runnable goroutine); full buffering otherwise. Needs a 0015 amendment and a benchmark check; done as a fix on this branch.
- 2026-12-03 review (human): the LockChecked proposal is drafted now: docs/design/0042-checked-mutex-lock.md, Status: proposed, awaiting approval.
- 2026-12-03 review (human): keep the twin rule (the GBC twin declares the signature its Go twin lowers to; directives on the Go twin set it).
- 2026-12-03 review (human): 0042 accepted as written; Lock records no owner; no checked rwmutex for now.
- 2026-12-03 (human): make check may be batched for changes outside codegen/runtime/stdlib/driver (AGENTS.md definition of done amended at the human's request): affected packages' tests per task, a full make check at least every 4 tasks and before close-out, cited in each covered task's evidence.
- 2026-12-03 (human): the batched full make check is per milestone (before close-out), not every 4 tasks (AGENTS.md amended).
- 2026-12-03 (T3): //gbc:param, //gbc:recv and //gbc:result on exported functions/methods are never stale: they pin the signature against later body changes (T5's stated purpose; T21 writes them), so matching today's inference is their point. Unexported pins are checked.
- 2026-12-03 (T3): "changed nothing" = re-translation with the directive blanked gives the same files (ignoring //gbc: comments and blank lines), errors and warnings.
- 2026-12-03 (T4): //gbc:clone also covers a borrowed slice stored into a struct (the -clone flag did; 0040 defines //gbc:clone as -clone per site), so the stored-slice diagnostic's suggestion resolves it. Diagnostics with no directive fix (borrow still used later, pointer identity, nil-able index results) get no suggestion.
- 2026-12-04 (T19): gbc translate -o DIR implies -emit-gbc (writing files only makes sense for the GBC output); -emit-gbc's acceptance test is T22's.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none; the 2026-12-03 proposal to allow parallel tasks within a plan was declined by the human the same day)

## Plan change requests
- 2026-12-03 (decided by the human the same day: flush when idle; implemented as a maintenance fix, progress/maintenance.md) GBC writes fmt output through C stdio's buffer, so with stdout on a pipe or file nothing appears until the buffer fills or the program exits (0015 flushes only before raw descriptor writes and stdin reads). Go writes each Print immediately: Go by Example signals prints "awaiting signal" and blocks, and a GBC build shows nothing until it exits. Options: (a) flush stdout when a goroutine blocks (channel, select, sleep, signal wait), (b) flush when the whole program goes idle (no runnable goroutine), (c) line-buffer stdout always, (d) keep as is and document. Each costs throughput on output-heavy programs; needs measurement and a 0015 amendment.
- 2026-12-03 (human, review): mutex[T].LockChecked (added in T9, a31e8a9; documented in 0012) is new GBC language surface without its own design proposal. Request (resolved 2026-12-03: 0042 accepted as written by the human): a planning session writes the proposal (semantics, owner tracking cost, interaction with Lock/guards, compile-fail cases) and decides whether it stays public. The code stays as is until then; T9 depends on it.
- (none)

## Blockers
- 2026-12-03 T9 (resolved 2026-12-03, human: option B): //gbc:shared sync lowers *T to arc[mutex[T]] and locks per statement where Go has no lock. A re-entrant access on one goroutine (a statement holding the lock calls code that reaches the same object through another handle) deadlocks: GBC's mutex has no owner check, so it hangs, and is reported only when every goroutine is blocked. With //gbc:shared (cell) the same pattern panics with "cell already mutably borrowed" at the Go line (T8). 0040 does not say which behaviour is wanted. Options: (A) accept the hang, documented as a class 2 difference; (B) a checked mutex for shared-sync values, recording the owning goroutine and panicking on re-lock with the Go line, like cells (small runtime change, the plain mutex[T] unchanged); (C) reject at compile time any code that can lock a T while a T guard is held (call graph; conservative for interface and function-value calls). Recommendation: B. Also open: reads take the mutex too (rwmutex[T] for read-only statements would allow concurrent readers but read-then-write upgrades deadlock the same way).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.
- 2026-12-03 T1: internal/directive.Collect (161b9fc); not yet called by the build.
- 2026-12-03 T2: validation (c3d1735); first make check failed in TestCorpus (it saw directives_bad.go's intended errors), fixed by exempting directives_bad*.go.
- 2026-12-03 T5: mode pins (8547086); a contradicted pin is reported by GBC's checker at the Go line (no new message); pins on Copy types, wrong slice/non-slice modes and function values are directive errors.
- 2026-12-03 T6 (8e66eb5), T7 (9fcacc3), T8 (82e5877), T12 (67f9108, agent), T16 (0f286d5, agent): make check green on 0f286d5. First attempt failed roadmap-check (three tasks in_progress).
- 2026-12-03 T10: weak back pointers (cf9800a); methods keeping their receiver became functions; make check green. T9 unblocked (human: option B).
- 2026-12-03 T9: shared sync with LockChecked (a31e8a9); check, sanitize, tsan green.
- 2026-12-03 T11: //gbc:guards (6920b75); make check green.
- 2026-12-03 T13: //gbc:result borrows (47c6368); make check green.
- 2026-12-03 T9 follow-up: compile-time re-lock check (970bdcf); maintenance: NotifyContext cause (5d1c069), Go by Example manifest (f88906c); make check green.
- 2026-12-03 T14: //gbc:borrows with constructors (edc37c4); make check green.
- 2026-12-03 T15: //gbc:closer (f619c90); make check green.
- 2026-12-03 T17: twin pairs in library packages, documented (fd887cd); make check green.
- 2026-12-03 T18: gbc vet (abb2feb); make check green.
- 2026-12-03 maintenance: stdout idle flush (a4c0b7a); make check, sanitize, tsan green.
- 2026-12-03 T3: stale directives (52d48dc); affected packages' tests green; full make check batched to close-out.
- 2026-12-03 T4: directive suggestions (8aa3dca); affected packages' tests green; full make check batched to close-out.
- 2026-12-04 T19: translate reports (523ae9b); affected packages' tests green.
- 2026-12-04 T20: translate -w (8f8a02a); affected packages' tests green.
- 2026-12-04 T21: translate -pin (fc0574c); affected packages' tests green.
- 2026-12-04 T22: -emit-gbc goldens (5e5d8e0).
- 2026-12-04 T23: go-builds check for directive fixtures (c2ec6c7).
- 2026-12-04 T24: Go by Example re-run (f84bb1a): no rejected entry is directive-fixable; no copy edited.
- 2026-12-04 T25 -explain divergences (847879a), T26 docs (aa1b6f6); batched full make check green; all tasks done, close-out pending (planning session).
