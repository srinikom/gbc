# Progress: M29-generic-stdlib

## Current State  (rewritten each session)
- **Closed 2026-11-17** (planning session, close-out): all tasks done, milestone acceptance met (with the recorded plan changes); retrospective in the plan; plan moved to `plans/done/`.

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): Go's swap idiom is an in-place exchange for any type; Go's sort algorithms ported (ties match Go, stability change); generic code within 10% of the built-ins or the built-in stays (0030, accepted).
- 2026-11-16 (planning, human): implementation order by priority: M26, M28, M29, M30, M31.
- 2026-11-16 (T1): the swap idiom is a new IR statement, Swap{A, B}, rather than a pair of moves: the borrow checker sees an in-place update of each place (initialized, writable, no conflicting loans), so element places need no move-out exception. Copy types use it too (same result as Go).
- 2026-11-17 (planning, human): option (b) of the T2 request: Contains, Index, BinarySearch, Max, Min stay built-ins (0030 decision 6); implicit borrows of Copy arguments queued as M32.

- 2026-11-17 (T2): slices is a real stdlib package; the checker routes the built-in exceptions by name before generic resolution (types.builtinSlices), so `slices.X` for those names never reaches the package scope.
- 2026-11-17 (T2): the swap idiom recognizes computed indices (sameValue on unary/binary expressions of side-effect-free operands), within 0030 decision 1 ("index expressions"); the T1 recognizer only compared constants and places.
- 2026-11-17 (T2): a missing exported member of a stdlib package reports `X.Y is not provided by GBC's package X` (unsupported), and passing `mut(arr)`/`&arr` for a mutview/view adds the `[:]` hint, for every function, not only the built-ins.

- 2026-11-17 (T3): sort.Ints/Float64s/Strings and *AreSorted call slices.Sort/IsSorted (Go 1.22+ does the same); sort.Slice ports zsortfunc.go's pdqsort over a less function rather than wrapping SortFunc (no extra closure per comparison). The built-in exception table is keyed "pkg.Name" (types.builtinStd).
- 2026-11-17 (T3): passing a slice or a shared borrow of one where a mutview is expected is a mutability error suggesting mut(x), for every callee.

- 2026-11-17 (T4): the translator reads slices/sort signatures from the library source like the other std packages, so the two cannot disagree.
- 2026-11-17 (close-out): closed per the human's 2026-11-17 instruction to proceed through the close-outs.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (decided 2026-11-17: option b) 2026-11-16, T2: 0014's signatures depend on whether `T` is Copy: `Contains`, `Index` and `BinarySearch` take the value **by value for Copy `T`** and as `ref[T]` otherwise (`slices.Contains(&ns, 3)` but `slices.Contains(&ss, &"kiwi")`), and `Max`/`Min` return `T` for Copy `T`, `ref[T]` otherwise (`*slices.Max(&ss)`). One generic GBC signature cannot express either (a parameter is `T` or `ref[T]` for every instance); 0030 does not address it, and 0014 leaves the related "implicit shared borrows for ref[T] parameters" to a separate decision. Checked: the slice argument forms are fine (`&xs`, `xs[:a]`, `mut(xs)` coerce to `view[T]`/`mutview[T]` in user generic code), so only these five functions are affected. Options: (a) library signatures `v ref[T]` and `ref[T]` results for every `T`: Copy callers write `&3` and `*slices.Max(&xs)` (breaks 0014's signatures and existing Copy-type callers; the translator follows the stdlib sources automatically); (b) keep `Contains`, `Index`, `BinarySearch`, `Max`, `Min` as built-ins, listed as documented exceptions in 0014 and T4, and move the other nine slices functions (Sort, SortFunc, SortStableFunc, IsSorted, IsSortedFunc, ContainsFunc, IndexFunc, Equal, Reverse) and sort to the library; (c) decide 0014's open question first: a `ref[T]` parameter accepts a Copy argument by value (an implicit borrow of a temporary), language-wide, then (a) without breaking callers. Recommendation: (b) for M29, (c) as its own plan.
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

### Session: 2026-11-17, planning
- Decided the T2 request (plan Plan changes row, T2 acceptance text, 0030 decision 6); queued M32 (implicit borrows of Copy arguments).

### Session: 2026-11-17, implementation (T2)
- slices in GBC: pdqsort port for Sort/SortFunc, IsSorted(Func), Equal, Reverse. Ties checked against Go with a length comparator (fixed a breakPatterns index slip). Measured with new bench/sorting.go: SortStableFunc (+73%, Go's symMerge vs buffered merge), IndexFunc+ContainsFunc (+16% together) keep built-ins; the rest are faster or within 3%.

### Session: 2026-11-17, implementation (T3)
- sort in GBC (pdqsort over less and over Interface, symMerge Stable, Search*). Differential ties tests and sort_interface.go (Drop elements, mut Swap) match Go. SliceStable keeps its built-in (+74%); the rest within 4% or faster.

### Session: 2026-11-17, implementation (T4)
- Removed the replaced checker table entries, sort.Search special case and C helpers; genericFns is the one exception list. Translator reads sort/slices from the library. Tests, corpus, sanitize green.

### Session: 2026-11-17, implementation (T5)
- Docs updated (0014, 0030 implemented, gbc_vs_go, testing). make fuzz FUZZTIME=120s clean (1.88M execs).

### Session: 2026-11-17, planning (close-out)
- Retrospective written into the plan; status done, shipped 2026-11-17; plan and tasks moved to plans/done/.
