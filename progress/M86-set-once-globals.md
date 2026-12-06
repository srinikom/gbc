# Progress: M86-set-once-globals

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): all tasks done; full check green after the Wave 1 merge fixes (8408acb); plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation; design 0055 accepted (delegated). T1-T5 done (0055 implemented). Remaining for the coordinator: full make check, make sanitize/tsan across fixtures, make ecosystem on merge. Not closed out (planning session).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): one-time initialization is a translator rewrite into initializers (0055 decision 1); GBC's read-only globals (0013) are unchanged and no set-once cell type is added in M86.
- 2026-12-05 (planning, delegated): a once function runs at package initialization (eager), so it must pass a purity rule (no goroutines, channels, function values, interface calls, effects outside a fixed package list, reads of globals written later).
- 2026-12-05 (planning, delegated): dominance is syntactic plus a greatest fixed point over unexported functions used only by direct calls; calls through function values and interfaces are never followed.
- 2026-12-05 (planning, delegated): flag.XxxVar(&global) becomes a global flag handle (0037's flag.Ptr), only when the program has no other write of the variable.
- 2026-12-05 (planning, delegated): writes in main's prefix, sync.Once fields and once functions with effects stay rejected (they need a set-once cell; listed for the human, not a soundness risk).
- 2026-12-05 (human): goroutines started during initialization → hold until main; registries filled by other packages' init → init-only //gbc:registry. Both queued as M90-package-init-order (Wave 2).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- **Decision needed (soundness), pre-existing: goroutines started during package initialization.** A goroutine started by an initializer (or `init`) runs while later initializers write their variables; 0013's dependency order does not follow calls through interfaces or function values. Reproduced 2026-12-05 on main 81c8336: `var a = start(R{})` (`start` runs `go func() { r.Run() }()`), `R.Run` reads `len(b)` of `var b = build()` declared after `a`; ThreadSanitizer reports the data race on `b` (a torn slice header could pair a pointer with another length). Options: (a) the runtime defers goroutines started during initialization until `main` starts (sound; an `init` waiting for its own goroutine deadlocks, Go-divergent); (b) a `go` statement executed during initialization panics (sound, simple, rejects valid Go programs at run time); (c) reject statically every `go` reachable from initialization (cannot be complete: calls through interfaces and function values). Recommended: (a). Runtime/codegen work, not in M86's scope (M65 runs in the runtime). M86 only stops its own rewrites from adding such initializers (0055 decision 4).
- **Decision needed (soundness): cross-package registries** (`crypto.RegisterHash` called from `crypto/sha256`'s `init`, `image.RegisterFormat`). The registry's package is initialized before its importers, so no initializer can compute its value. Options: (a) keep rejecting (current); (b) an initialization-phase mutable global: writes allowed only while the program is single-threaded and still initializing (run-time check), reads after — needs the checker to prove no 'static borrow taken during initialization outlives a later write (a map insert can move entries), which GBC's per-function checker cannot do; (c) a GBC registry type with append-only interior mutability during initialization and frozen afterwards. (b) and (c) are language decisions for the human.
- **Decision needed (language, not soundness): a set-once cell** (`once[T]`, Rust's `OnceLock`): for `sync.Once` fields of structs (x/mod lazyregexp, backoff's ticker), writes in `main` before its first `go`, and once functions with effects. Sound by construction (run-time state word, `Get() ref[T]`), but a new type in the checker, IR, codegen and runtime.

## Bugs found
- Translator (pre-existing, not M86): a call of a function value read from a package-level map, `ops[k](x)`, counts as a write of the map, so `var ops = map[string]F{"=": eq}` read that way is rejected as "modified after initialization" (blocks `Masterminds/semver/v3`'s `constraintOps`). A false rejection (not unsound); maintenance fix candidate with a regression fixture.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Corpus re-run with diagnostics on main 81c8336 (global-mutation sites read: uuid, toml fieldCache, xtime clock, tests write after initialization; norm recompMap under a Once; yaml tags via a helper in init; tomlv flags); the goroutine-during-initialization race reproduced under TSAN. Design 0055 written; plan approved and moved to plans/active; tasks T1-T5 written.

### Session: 2026-12-05, implementation
- T1: sync.Once rewrite (oncevars.go) with rules W/P/D; once_globals run (TSAN, sanitize) and fail fixtures.
- T2: sync.OnceFunc/OnceValue/OnceValues; once_values run (TSAN, sanitize) and fail fixtures.
- T3: init: initReason (no goroutines; same conditions for one variable), helper twins; init_helpers run (TSAN, sanitize), init_helpers and pkgs/fail/registry fail fixtures; M61 initmulti fail case adjusted (now translated).
- T4: flag-bound package-level variables become flag handles when their only writes are &v in XxxVar calls; other writes rejected naming the binding; flag_globals run (TSAN, sanitize) and fail fixtures.
- T5: corpus re-run (global-mutation errors 49 to 43: tomlv flags, yaml longTags/shortTags, x/text norm recompMap; tomlv to blocked:reflect), manifest rewritten; stdlib survey (crc32, crc64, mime, html, crypto) in docs/ecosystem.md; 0055 implemented; limitations updated.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
