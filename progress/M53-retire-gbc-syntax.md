# Progress: M53-retire-gbc-syntax

## Current State  (rewritten each session)
- T1 done (2026-12-04). P1-P8 approved by the human; T3 decided (pre-lowered stdlib).
- T2 blocked (2026-12-04). Done, with run and fail fixtures: P1 `//gbc:move` (da0b5d8); P2 split inference, P3 `//gbc:drop` and P4 `//gbc:result borrows(x, y)` (5a4ed87); P5 `//gbc:shared` on a local map or slice (76b3304). P6: no directive (0042, no rwmutex). The second half of P4 (named lifetimes) waits on a decision (Blockers).
- T3 done (2026-12-04). The mechanism is in place: `stdlib/gosrc` holds the Go sources, `go run ./stdlib/lower` writes the lowering, and `TestLoweredCurrent` checks it. Converted: cmp (85c7f13), plus unicode/utf8, unicode, strconv, strings, slices and sort (2db6818). Next: T4 (wave 2). `maps` stays GBC: its iterators lend ref[V], and Go cannot spell that. The exported signatures are unchanged; a script compared them with the GBC originals, modulo parameter grouping. Three unexported sort/slices helpers narrowed from mut to ref.
- Work order on this branch (human, 2026-12-02): M47, M51, M48, M49, M50, M52, M53; M40-M42 stay with main.

## Readiness report (T1, 2026-12-04)

Method: a census of GBC-only constructs (regular expressions over code with comments removed; script in the session log) in testdata/run (149 files), testdata/fail (100 files, 756 expected errors), testdata/sched (5), testdata/pkgs (39) and stdlib/_src (29). Spot checks of the gaps with small Go programs under `gbc run` (2026-12-04 build). The 21 fail fixtures that contain no GBC syntax were compiled as Go (`gbc check -lang go`).

### Constructs and what expresses them today

| Construct | run | fail | stdlib | Expressed in Go + directives by |
|---|---|---|---|---|
| `ref`/`mut` parameters and receivers | 336 uses / 71 files | 298 / 68 | 551 / 25 | inference; `//gbc:param`, `//gbc:recv` |
| `view`/`mutview` | 58 / 20 | 36 / 13 | 115 / 15 | inference; `//gbc:param x=view` |
| `mut(x)` arguments | 116 / 35 | 63 / 24 | 64 / 14 | inference at call sites |
| `&"lit"` string borrows | 150 / 22 | 3 / 3 | 48 / 9 | inference at call sites |
| `clone(x)` | 138 / 43 | 13 / 9 | 107 / 14 | `//gbc:clone` (per statement) |
| `take(x)` | 18 / 7 | 9 / 7 | 26 / 9 | `//gbc:take` (per statement) |
| `rc[cell[T]]` | 51 / 7 | 39 / 7 | - | `//gbc:shared` on a struct type; **not** `rc(cell(map...))` or other non-struct values (1 run fixture) |
| `arc[mutex[T]]` | 16 / 6 | 7 / 3 | 31 / 1 | `//gbc:shared sync` (struct types) |
| `weak[T]` | 3 / 1 | 4 / 1 | - | `//gbc:weak` (fields only) |
| `mutex[T]`, guards | 30 / 13 | 16 / 3 | 19 / 3 | `sync.Mutex` + inference, `//gbc:guards` |
| `rwmutex[T]` | 6 / 3 | 4 / 3 | 1 / 1 | **none**: 0042 decided no rwmutex for now |
| `split(xs, i)` | 8 / 4 | 7 / 4 | 14 / 3 | **none**: `lo, hi := xs[:i], xs[i:]` with both halves mutated is rejected ("lo is a shared view") |
| lifetime parameters (`[a lifetime]`, `ref[T, a]`) | ~10 files | ~30 files | bufio | `//gbc:borrows` (one lifetime per struct), `//gbc:result borrows(x)` (one source); **not** results borrowing from two parameters, or two independent lifetimes |
| `Drop()` destructors | 47 / 42 | 24 / 23 | 4 / 3 | **implicitly**: a Go method named Drop is GBC's destructor, so it runs at scope end under gbc and never under go, and `-explain` lists no divergence (checked 2026-12-04). `//gbc:closer` covers only `Close` |
| owning closures `&func`, `*func` | 54 / 16 | 15 / 9 | 19 / 4 | inference (func values); not checked case by case |
| extern functions | - | - | 14 / 14 | stay GBC (T5, runtime-facing) |

46 run, 21 fail, 1 sched and 20 pkgs files use none of these constructs. They are plain Go apart from GBC's semantics.

### Fail fixtures: most expected diagnostics cannot be reproduced as Go

Of the 756 expected errors (by category: type 298, borrow 132, move 91, unsupported 87, lifetime 69, mutability 45, send 23, init 11):
* 121 are on a line that itself uses GBC syntax, such as a `ref[T]` misuse or a wrong `take`. They test GBC-syntax rules and have no Go form;
* 538 are on plain-Go lines in files that use GBC syntax elsewhere;
* 90 are in the 21 files with no GBC syntax. Compiled as Go, **47 of the 90 are reproduced verbatim at the same line**. The other 43 fall into three groups:
  * **Go copies where GBC moves**: `t := s; use(s)` for strings and structs, and `ctx`/`parent` reuse. Under Go these programs are valid, so there is no error (16 `use of moved value` expectations);
  * **the same error in Go's words**: go/types reports it first, e.g. `label missing not declared` instead of `not defined`, `x redeclared` instead of `duplicate argument x`, or the Go form of `cannot use ...`;
  * **the translator's wording**: GBC-only restrictions that the translator now reports differently, or that it lowers around. Examples: `a is used after it was moved (at line 5); Go slices share...` instead of `use of moved value: a`, and `errors.New can only be called directly` disappears.

So T6's acceptance, "each fail fixture still produces the same diagnostics", cannot be met by converting the fixtures: Go code cannot state a move where Go copies, and go/types words Go's own errors.

### Proposals for the human (T2 candidates)

* **P1 `//gbc:move` (statement).** The assignment or argument moves the value: a later use is "use of moved value", where Go would copy (strings, structs). It keeps the 91 move fixtures and their messages. It is stricter than Go, never more permissive, so it cannot make code unsafe.
* **P2 split inference** (no directive). `lo, hi := xs[:i], xs[i:]`, or two sub-slices of one slice with disjoint constant or `i` bounds, lowers to `split` when both halves are borrowed mutably. If inference is rejected, use a `//gbc:split` statement directive. Covers 8 run, 7 fail and 14 stdlib uses.
* **P3 acknowledge destructors: `//gbc:drop` on a `Drop` method.** Today the method is silently GBC's destructor (a class-2 divergence with no directive). Require the directive, or else treat `Drop` as an ordinary method and report it under `-explain`. Generalizing `//gbc:closer` to any method name is the alternative. Covers 47 run, 24 fail and 4 stdlib.
* **P4 `//gbc:result borrows(x, y)`** (several sources), and named lifetimes in `//gbc:borrows` (`//gbc:borrows a b`, and field `//gbc:lifetime a`) for structs with two independent lifetimes. Needed for the lifetime fixtures (69 expected errors), not just one.
* **P5 `//gbc:shared` on a variable or composite** (`rc(cell(map...))`): share a non-struct value at one allocation site.
* **P6 rwmutex.** Revisit 0042's "no rwmutex for now" for the 6 run and 4 fail fixtures, plus `sync`'s source, or keep them as gbc-tagged files.
* **P7 GBC-syntax rule fixtures** (121 errors on GBC-syntax lines, plus the type-rule fixtures whose rule Go already enforces): keep them as gbc-tagged checker tests under a separate tree (e.g. `testdata/gbcsyntax/`). They test the escape-hatch dialect that M53 keeps (`//go:build gbc` files), so they are not an escape hatch for user code.
* **P8 diagnostics re-baselined.** For errors that go/types reports first, the Go-converted fixture expects go/types' wording. T6's "same diagnostics" becomes "the same errors at the same lines; wording may be go/types' for Go's own errors".

### Decisions needed (human)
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
