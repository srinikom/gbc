---
id: M22-go-compat-gaps
title: Go compatibility gaps
status: done
approved: 2026-11-16
shipped: 2026-11-16
priority: 22
summary: Multi-value call arguments, %T/%#v and fmt flags, embedded basic types, translator mutable variadics
---

# M22: Go compatibility gaps

## Goal
Close small, well-understood gaps where ordinary Go is rejected for no
ownership reason, so more of the gocompat corpus and more translated programs
compile unchanged.

## Design
[0024-go-compat-gaps](../../docs/design/0024-go-compat-gaps.md). Decisions
taken in the 2026-11-16 planning session: no `...mut T` syntax (the
translator maps element-writing variadics to `mutview[T]`); `%T` prints GBC's
spelling for GBC-only types; `%#v` included, nested boxes print as
`&main.P{…}`.

## Constraints
- No change to the meaning of programs that compile today.
- Every Go-compatible fixture is marked `// gocompat` and prints exactly what `go run` prints.
- Results of a multi-value call are consumed exactly once, also while unwinding (leak check and `make sanitize` clean).

## Out of scope
`%p`; `...mut[T]` reference lists; borrowing generics (M24); translator
lifetime inference (M23).

## Acceptance (milestone)
- `make check` green; new run fixtures clean under `make sanitize`.
- The lifted limitations are removed from 0019, 0020, 0021, 0023 and [docs/limitations.md](../../docs/limitations.md); [gbc_vs_go.md](../../docs/design/gbc_vs_go.md) and its porting checklist updated; 0024 set to `Status: implemented (M22)`.
- The translator passes the new forms through (corpus entries match `go run`).

## Tasks
In `M22-go-compat-gaps.tasks.yaml`. After approval, implementation sessions edit only the `status`, `evidence`, `owner` and `since` fields there.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|

---
## Retrospective
- **Shipped:** multi-value call arguments `f(g())` (functions, methods, function values, `go`, `defer`, every `fmt` printer, with type-argument inference); `fmt` `%T` (GBC spelling), `*` widths/precisions, space and `#` flags in both formatters; `%#v` in Go syntax; embedded basic types and boxes of them; the translator maps element-writing variadics to `mutview[T]` parameters.
- **Surprises:** two compiler bugs found while reading neighbouring code, fixed as maintenance with regression fixtures: `defer fmt.Printf` with a run-time format crashed the compiler (`d68a837`, `e1796f9`); `ref[P]` and `*P` shared a generated formatter, so a nil `*P` segfaulted (`4b9e938`). Porting Go's integer/float/quote formatting code made `%U`, `%#b`, integer precision and rune-counted widths follow Go beyond the planned list. The old "embedded basic type" rejection became unreachable from source.
- **Evidence:** gocompat fixtures `multi_value_args`, `fmt_verbs`, `fmt_gosyntax`, `embed_basic` identical to `go run`; `TestStdDifferentialFmt` (~75k lines identical to Go); translate fixtures `multivalue`, `mutvariadic`; `make sanitize` and `make fuzz FUZZTIME=120s` clean.
- **Decisions confirmed at close-out (2026-11-16):** inference from `g`'s results; `defer fmt.Println(g())` owns the results until the call; the extra Go-compatible verbs/flags; `%#v` spellings for references, empty slices, boxed basics and `errors.New` values.
- Commits: `6b9a908`, `bdc3e3b`, `6b5f7cd`, `bc29b94`, `eb9b139`, `0f867c1`.
