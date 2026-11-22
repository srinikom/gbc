# Progress: M37-gobyexample-translator

## Current State  (rewritten each session)
- T1 done (dd95cce), T2 done (72464da; maintenance fix 49cc994), T3 done (40b23fa), T4 done (1f75936), T5 done (dea1d59), T6 done (5e5f292), T7 done (eca80c3). All tasks done; milestone acceptance met (see T7 evidence). Next: close-out in a planning session.
- Resolved 2026-11-21 with the human: wg.Go calling a func value of unknown environment is now rejected (maintenance fix, option A, see progress/maintenance.md); a thread-safe func type (option B) is queued as M43.

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 (T1): manifest statuses ok/unordered/shape/wrong/rejected/go-fails/no-main with args=/stdin=/flags= options instead of ok-args/ok-exit (both binaries run directly, so exit codes compare exactly); map-ranging and job-assignment examples compare unordered/by shape.
- 2026-11-21 (T2): epoch is rejected (diagnostic) rather than fixed: Go's Time.String needs M39's zones; any -> copyable strengthening added as a repair (exact: GBC still checks every instantiation), not behind -clone.
- 2026-11-21 (T2): the guard-release borrow bug was a GBC checker bug, fixed as maintenance (49cc994) rather than worked around in the translator.
- 2026-11-21 (T3): printing interface values holding by-value structs is translated via a _show_I helper only where exact (Println family, plain %v, type never also stored as *T, no pointer-receiver String/Error); everything else is rejected rather than printing GBC's &{...}.
- 2026-11-21 (T3): sorting-by-functions re-filed under M38 (its only remaining gap is the local type declaration).
- 2026-11-21 (T4): shared-callable is a property of a local bound once to a borrowing literal with all-shared captures, computed during IR lowering (captures are decided there); CallValue.Shared makes the call a read in the borrow checker. 'Never reassigned' is an AST scan of the declaring function (assignments, ++/--, range =, mut()/take()).
- 2026-11-21 (T4): wg.Go checks the captured variables of closures it captures (moved or borrowed) with the same Send+Sync rule as direct captures; this also rejects a previously accepted race (adversarial.go closureCellToGoroutine).
- 2026-11-21 (T5): a self-call is lowered as a direct ir.Call of the lifted literal with its capture parameters as leading arguments (Call.Self); the borrow checker turns them into accesses of the captured variables, which gives decision 3's loan rule without a new IR rvalue. Self-calls returning references, go/defer of self-calls, and f used as a value inside its own body are rejected (not needed by the corpus).
- 2026-11-21 (T6): fmt values are GBC prelude functions over the existing run-time-format path rather than new codegen; ...ref[I] is the only new reference variadic. An implicitly borrowed argument gets a value-printing descriptor with the same type id, and concrete type assertions compare ids so both descriptors match.
- 2026-11-21 (T6, finding): borrow checking is super-quadratic in the number of loops containing borrows in one function (400 loops of g(&v, &v): 2.7 s; the full TestStdDifferentialFmt program through values: 16 s, 11 GB). Pre-existing, not addressed in M37; the differential values subtest omits the 260-loop constant-format sample. Candidate for a performance plan.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-11-21, implementation (T1)
- Verified the snapshot against upstream (git clone, diff -r: identical at 294e508). TestGoByExample + manifest + make gobyexample; 6 full runs green. make check green.

### Session: 2026-11-21, implementation (T2)
- -rc splice, generic step helper, any -> copyable (constraints.go), time.Time printing rejected; checker fix 49cc994 (dropMayRead and landing-block init exclusion in loans.go). make check green.

### Session: 2026-11-21, implementation (T3)
- goroutine owned params, interface-parameter borrow, _show printing, library callback literal modes (callbacks.go), heap locals (heaplocals.go), addrMut generation. 4 run fixtures + 1 fail fixture. make check green.

### Session: 2026-11-21, implementation (T4)
- Shared-callable closures (internal/ir/shared.go, CallValue.Shared, borrow access/loan changes, spawnByVal, checkSpawnEnvs). Run + fail fixtures, adversarial case, docs 0004/0010/0032. mutexes example now ok. make check, tsan, sanitize green.

### Session: 2026-11-21, implementation (T5)
- Recursive closures (types: NoValue, Func.Self, CallSelf, assigned-once check; IR: Call.Self; borrow: self-call accesses and message; placeName for captures). Run + 2 fail fixtures; recursion example ok. make check green.

### Session: 2026-11-21, implementation (T6)
- fmt function values (prelude wrappers; ...ref[I] variadics with implicit borrows; value-printing descriptor; id-based assertions). Run + 2 fail fixtures; TestStdDifferentialFmt/values. make check green.

### Session: 2026-11-21, implementation (T7)
- Translator function aliases (package-level and local, named functions only); string-functions ok; docs. FuzzCompile found a pre-existing crash (promoted method on a named interface type), fixed separately as bf3c97d. make check, sanitize, tsan, both fuzzers green.
