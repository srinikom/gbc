# Progress: M53-retire-gbc-syntax

## Current State  (rewritten each session)
- T1 done (2026-12-04): readiness report below ("Readiness report (T1)"), with eight directive proposals and three decisions for the human. T2 (new directives) waits for the human's approval of the proposals; T3 (stdlib wave 1) is blocked: how converted stdlib packages are compiled is undecided (Blockers), and it also depends on P2/P3.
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

## Decisions  (append-only, one line each)
- 2026-12-02 (planning, human): approved; design 0040 (review Q2).
- 2026-12-02 (planning, human): Autonomy (human, 2026-12-02): a task that needs a design decision the plans do not cover is set to blocked with "decision needed" in Progress, and work continues with the next ready task; stop only when nothing is ready.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- 2026-12-04, T2: waits for the human's approval of proposals P1-P8 (Readiness report). Decision needed.
- 2026-12-04, T3, decision needed: how a converted standard-library package is compiled. Today stdlib/_src is GBC source embedded in the compiler and parsed by the frontend (stdlib.Files); no design says how a Go-syntax stdlib package reaches the compiler. Options:
  (a) translate at build time, like user Go code: simple, but costs every build a translation of the imported stdlib packages (the lowering cache helps), and stdlib diagnostics then come from the translator;
  (b) pre-lower: keep the Go sources as the source of truth and check in generated GBC (a `go generate` step, with a test that the generated files are current). Builds are unchanged and the generated GBC is reviewable;
  (c) embed both and lower lazily, cached per compiler build.
  Also open: the stdlib's GBC-specific signatures (`ref[string]` parameters, `view` results), which the translator must infer exactly or pin with //gbc:param. With (b), a signature diff test is cheap. Recommendation: (b). T3 also uses split (3 stdlib files) and Drop, which depend on P2 and P3.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-02, planning
- Planned in the Go source mode review; approved by the human.

### Session: 2026-12-04, implementation
- T1: readiness report and proposals P1-P8 (above). Census script: scratchpad census.py (regex census over run/fail/sched/pkgs/stdlib); probe: the 21 GBC-syntax-free fail fixtures under `gbc check -lang go`, 47 of 90 expected errors reproduced verbatim.
