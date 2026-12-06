# Progress: M91-translator-corpus-gaps-3

## Current State  (rewritten each session)
- Plan approved 2026-12-06 under the human's delegation (0066, tasks T1-T11).
- **T1 committed** (re-slicing up to capacity, `M91-translator-corpus-gaps-3/T1`): the coordinator can merge it early for M73. `nat.make`'s `return z[:n]` and `z = z[:n]` translate for plain element types; stdlib re-lowered (20 files).
- Next: T2 (exact-clone appends; drafted), T3 (deferred method at exit; drafted).

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): bug list collected from progress M64/M65/M70/M71/M72/M86/M87/M88/M89/M90, the plans' retrospectives and maintenance.md, re-checked on main 6c5a97a (plan "Bug list"); ordered corpus blockers first (T1 for M73, then T2-T4), workaround bugs next (T5-T8), larger design items last (T9, T10).
- 2026-12-06 (planning, the human's rule): re-slicing up to capacity is an in-place resize of an owned slice (`s = s[:hi]`, `return s[:hi]` of an owned variable) for element types that own nothing; new slots zeroed; views stay bounded by the length (zeroing through a shared view would be a write); owning element types keep their rejection (0066 decision 1).
- 2026-12-06 (planning, delegated): `append(dst, src...)` clones elements only where the clone is exact (strings and structs/arrays of strings and Copy values), as the repair loop already does for reflect arguments (0066 decision 2).
- 2026-12-06 (T1): only a receiver, or a parameter whose capacity is used, is made owned by a returned `v[:hi]` (a parameter only re-sliced, `tail(xs) = xs[1:]`, stays a borrowed view: translate/refs.go regression); a resize needs the same place on both sides and low bound absent or literal 0; the GBC-syntax error for owning elements is unchanged (the translator's clone repair keys on it).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- **Decision needed (soundness): function-typed package-level variables** (`dirhash.DefaultHash = Hash1`, `semver`'s `constraintOps` map of named functions, getopt's `exit = os.Exit`). 0013 rejects them because calling a closure needs exclusive access. Options: (a) keep the rejection (current); (b) accept a global whose every stored value is a named function or a capture-free literal and that is never written after initialization, typed as a capture-free function pointer callable through a shared reference (Rust's `fn`); (c) (b) plus the translator rewriting such a global's uses to the named function. (b)/(c) relax 0013's rejection, so not chosen under the delegation.
- **Decision needed (soundness): reflect build-then-store** (M64 follow-up; toml, yaml, mapstructure): storing a reflect.Value built from a new value into another Value's field needs an ownership rule for the built value (0057); unchanged.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-06, planning (delegated)
- Corpus baseline on main 6c5a97a with diagnostics (25 s, module cache warm): 1255 distinct error lines, 717 in package code. Bug list collected and re-checked with scratch programs. Design 0066 written; plan approved under delegation and moved to plans/active; tasks T1-T11 written.

### Session: 2026-12-06, implementation (T1)
- T1: in-place resize (types, ir, codegen, runtime panic message), translator modes for returned re-slices; run/fail fixtures; stdlib re-lowered (20 min under load); driver std differential + run + gocompat ok (29 min). The M71 flatecore workaround (deflateFast.prev refilled by append) can now be reverted; left as is.
