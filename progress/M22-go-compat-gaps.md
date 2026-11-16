# Progress: M22-go-compat-gaps

## Current State  (rewritten each session)
- **Session:** 2026-11-16, implementation session 7: T6 done; all M22 tasks done.
- **Done:** T1–T6.
- **Next action:** close-out (planning session): retrospective, move the plan to plans/done/. Then the next active plan (M23).
- **Note:** `make sanitize` once reported an intermittent 96-byte LeakSanitizer leak in `conc_abort/user` (`-panic=abort` runs no destructors); unrelated to M22, worth a maintenance look.
- **For review:** the Decisions marked "Human to confirm in review" (T1, T2, T3).

## Decisions  (append-only, one line each)
- 2026-11-16 (planning, human): no `...mut T` syntax; the translator maps element-writing Go variadics to a `mutview[T]` parameter (0024 decision 6).
- 2026-11-16 (planning, human): `%T` prints GBC spelling for GBC-only types (0024 decision 2).
- 2026-11-16 (planning, human): `%#v` is in scope; nested boxes print as `&main.P{…}` (0024 decision 4).
- 2026-11-16 (planning, human): several plans may be active at once, ordered by priority (AGENTS.md session protocol step 1).
- 2026-11-16 (T1): generic callees infer type arguments from g's results (Go does; 0024 decision 1 now says so). Human to confirm in review.
- 2026-11-16 (T1): `defer fmt.Println(g())` owns g's results in the defer record until the call runs (other deferred fmt operands stay borrowed, 0022); they drop after printing, last first. Human to confirm in review.
- 2026-11-16 (T1): the translator keeps the parameters of `f` in `f(g())` owned (the results cannot be borrowed at the call site) and rejects the call when `f`'s variadic parameter becomes an owned `[]T`; documented in 0016, 0024 and limitations.

- 2026-11-16 (T2): beyond 0024's list, `%U`, `%#b`, integer precision, rune-counted widths, zero padding of every operand kind and byte slices as strings for `%s %q %x %X` follow Go (they share the ported code); `%T` accepts non-printable operands (`*func`) in constant formats only. Recorded in 0024 decision 3. Human to confirm in review.
- 2026-11-16 (T2): `GoName` (Go-style type spelling) is now recursive, so run-time panics and `%!d(T=…)` also print `[]main.P` and `main.Pair[int,main.P]`; prelude types drop the `__gbc_` prefix (`*errors.errorString`).

- 2026-11-16 (T3): under `%#v` references print the value they refer to (as `%v` does), an empty slice prints `[]int(nil)` (empty slices are nil in GBC), a box of a basic value prints `&5`, and the `errors.New` identity field is hidden (`&errors.errorString{s:"boom"}`). Recorded in 0024 decision 4 and limitations. Human to confirm in review.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none open)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-11-16, planning
- Probed the four gaps against `gbc run`, `gbc translate` and `go run` (scratch programs): all rejected as 0024's motivation table shows; the translator rejects `fmt.Println(pair())` and turns an element-writing variadic into an owned `[]T`, so `scale(2, s...)` moves `s`.
- Wrote 0024, revised the plan and tasks (the `...mut T` proposal tasks replaced by T5, %#v split into T3); approved.

### Session 2: 2026-11-16, implementation (T1)
- `make check` green at `b40aceb` before starting.
- Found while reading the defer lowering: `defer fmt.Printf(f, …)` with a run-time format crashed the compiler; fixed separately as maintenance (`1f33b1b`, `b40aceb`, progress/maintenance.md).
- T1: the checker records synthetic operands for g's results (`types.Info.MultiArgs`, `Info.CallArgs`); the IR (`builder.operands`) moves them into statement temporaries. Inference, `go`, `defer` and fmt use the same operand list.
- Fixtures: run/multi_value_args (gocompat), run/multi_value_args_drop, fail/multi_value_args, fail/multi_value_args_move, translate/multivalue plus one CANNOT. `make check` and `make sanitize` green; committed `a3d15c4`.

### Session 3: 2026-11-16, implementation (T2)
- `make check` green at `5676b7d` before starting.
- Checker: `Verb` gains Space/Sharp/StarW/StarP; `operandRoles` marks * operands (integer types) and `%T` operands (any type). Codegen: `%T` from `types.GoName` (interfaces: the dynamic `gbc_type.name`), `gbc_fmt_star` for * operands. Runtime: Go's fmtInteger/fmtFloat/fmtSbx/fmtQ/fmtUnicode ported; `gbc_farg` carries the %T name and integer kind, interface operands use their dynamic value; `gbc_type.ik` for spread `[]any` * operands.
- Fixtures run/fmt_verbs (gocompat, identical to go run), run/fmt_types_gbc, fail/fmt_verbs; new TestStdDifferentialFmt (~75k lines, identical to Go). `make check` and `make sanitize` green; committed `1b8fcc8`.

### Session 4: 2026-11-16, implementation (T3)
- `make check` green at `c875a9c` (end of session 3) before starting.
- Found while writing the fixture: `ref[P]` and `*P` shared a generated formatter (same C type), so a nil `*P` printed after a `ref[P]` segfaulted; fixed separately as maintenance (`2505a24`, progress/maintenance.md).
- T3: `gbc_fmt.nested` marks elements; `fmtFn` and `mapFmtBody` gain Go-syntax branches; `fmtElem` prints nested nil interfaces as `error(nil)`; method formatting is bypassed under `GBC_SHARPV`. Fixtures run/fmt_gosyntax (gocompat, identical to go run) and run/fmt_gosyntax_gbc; TestStdDifferentialFmt covers `%#v`. `make check` and `make sanitize` green; committed `085d60c`.

### Session 5: 2026-11-16, implementation (T4)
- `make check` green at `f9def74` before starting.
- T4: `checkEmbedded` accepts predeclared basic types and boxes of them (the field name already came from the identifier). The `BadBasic` case of fail/embed_types was removed; the replacement message is unreachable from source (GBC has no type aliases and Go's parser accepts only type names there). Fixtures run/embed_basic (gocompat, identical to go run, translated by the corpus), fail/embed_basic, fail/embed_basic_move. `make check` green; committed `79e7b59`.

### Session 6: 2026-11-16, implementation (T5)
- `make check` green at `ee61651` before starting.
- T5: mode inference already gave element-writing variadics `mMutView`; generation now emits `mutview[T]` (`genFields`) and `genMutVariadicCall` passes `mut(s[:])`, `mut([N]T{...}[:])` or `mut([0]T{}[:])`. `genCall` no longer adapts variadic arguments as if they were the slice parameter. New translate/mutvariadic (identical to go run, also sanitized); no existing golden changed; FuzzTranslate 60 s clean. `make check` green; committed `476d0d6`.

### Session 7: 2026-11-16, implementation (T6)
- Docs: 0019, 0020, 0021, 0023 no longer list the gaps; 0024 implemented with Tests; gbc_vs_go.md fmt section and checklist; README example (checked against go run). `make fuzz FUZZTIME=120s` clean; `make check` green.
