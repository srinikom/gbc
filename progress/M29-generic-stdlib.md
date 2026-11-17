# Progress: M29-generic-stdlib

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation: T1 done (f51dcfa). T2 **blocked: decision needed** (see Plan change requests); T3–T5 depend on it.
- **Next action:** a planning session decides how library code keeps 0014's Copy-dependent signatures; then T2. Note: 0030 decision 5 measures with `-release` (M26 T5, itself blocked); until it exists, use the one-file build (`gbc emit-c` + `cc -O2`) and say so.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): Go's swap idiom is an in-place exchange for any type; Go's sort algorithms ported (ties match Go, stability change); generic code within 10% of the built-ins or the built-in stays (0030, accepted).
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): the swap idiom is a new IR statement, Swap{A, B}, rather than a pair of moves: the borrow checker sees an in-place update of each place (initialized, writable, no conflicting loans), so element places need no move-out exception. Copy types use it too (same result as Go).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- 2026-11-16, T2 (decision needed): 0014's signatures depend on whether `T` is Copy: `Contains`, `Index` and `BinarySearch` take the value **by value for Copy `T`** and as `ref[T]` otherwise (`slices.Contains(&ns, 3)` but `slices.Contains(&ss, &"kiwi")`), and `Max`/`Min` return `T` for Copy `T`, `ref[T]` otherwise (`*slices.Max(&ss)`). One generic GBC signature cannot express either (a parameter is `T` or `ref[T]` for every instance); 0030 does not address it, and 0014 leaves the related "implicit shared borrows for ref[T] parameters" to a separate decision. Checked: the slice argument forms are fine (`&xs`, `xs[:a]`, `mut(xs)` coerce to `view[T]`/`mutview[T]` in user generic code), so only these five functions are affected. Options: (a) library signatures `v ref[T]` and `ref[T]` results for every `T`: Copy callers write `&3` and `*slices.Max(&xs)` (breaks 0014's signatures and existing Copy-type callers; the translator follows the stdlib sources automatically); (b) keep `Contains`, `Index`, `BinarySearch`, `Max`, `Min` as built-ins, listed as documented exceptions in 0014 and T4, and move the other nine slices functions (Sort, SortFunc, SortStableFunc, IsSorted, IsSortedFunc, ContainsFunc, IndexFunc, Equal, Reverse) and sort to the library; (c) decide 0014's open question first: a `ref[T]` parameter accepts a Copy argument by value (an implicit borrow of a temporary), language-wide, then (a) without breaking callers. Recommendation: (b) for M29, (c) as its own plan.
## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed: `f := Show[int]` rejected ("generic function values are not supported"); a generic insertion sort rejected at `s[j], s[j-1] = s[j-1], s[j]` (moves out of a view for a type parameter); perf blocked (`kernel.perf_event_paranoid` = 4).
- Wrote the plan and tasks (and design 0029/0030 for M28/M29); approved by the human.

### Session: 2026-11-16, implementation (T1)
- ir.Swap through lowering, borrow checker, panic analysis, closure capture modes and codegen; fixtures run/swap_idiom (Go twin), run/swap_idiom_copy (gocompat), fail/swap_idiom, fail/swap_idiom_types; gbc_vs_go move table.

### Session: 2026-11-16, implementation (T2, stopped)
- Investigated T2 before writing library code: the Copy-dependent parameter and result modes of five slices functions need a decision (Plan change requests). T2 left `todo`.

