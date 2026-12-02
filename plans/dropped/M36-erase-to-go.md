---
id: M36-erase-to-go
title: Erase GBC to Go
status: dropped
priority: 36
summary: A gbc command that strips ownership annotations from a checked GBC program and emits an equivalent Go program, so GBC code can be the source of truth and still build, test and race-check with Go tooling
---

# M36: Erase GBC to Go (dropped)

Dropped 2026-12-02 (human, 0040 review): superseded by
[0040](../../docs/design/0040-go-source-mode.md), where Go source is the
source of truth and GBC syntax is retired (M53). The mapping table below
may still help M53 convert the standard library.

Queued in the 2026-11-18 planning session.

## Goal
`gbc translate` goes Go → GBC only; its output is valid Go *syntax*
(gofmt parses it) but not a valid Go *program* (`undefined: mut`,
`cannot take address of "apple"`, methods on `mut[T]` receivers). A
shim package cannot close the gap — checked with Go 1.26:
- methods cannot be declared on generic aliases (`type Mut[T any] = *T`;
  `func (i Mut[Inv]) Add(...)` → "cannot define new methods on generic
  alias type");
- `ref`/`mut`/`clone` are lowercase, so no package (even dot-imported)
  can export them;
- `&"lit"`, `&func`, `mutex(v)` guards, `rc(cell(...))` are not Go;
- automatic cleanup (`Drop`, files closing, guards unlocking) would not
  run.

The reverse direction is mostly mechanical: a program GBC accepts obeys
stricter rules than Go, so erasing annotations yields a Go program with
the same behavior (modulo the open questions below). A command (name to
decide: `gbc erase`, `gbc emit-go`) built on the existing front end
(parse + type check + borrow check) would emit it. That lets GBC code be
the source of truth while keeping `go test`, the race detector, gopls,
profilers and GBC-vs-Go differential runs.

## Sketch of the mapping
| GBC | Go |
|---|---|
| `ref[T]`, `mut[T]` params/receivers | `*T` (or `T` for strings / small Copy values) |
| `view[T]`, `mutview[T]` | `[]T` |
| `&"lit"`, `&<non-addressable>` | temporary, then `&tmp` |
| `clone(x)` | slices/maps: `slices.Clone`/`maps.Clone` (depth: open question); strings: no-op |
| `take(x)` | read then zero |
| `mutex[T]` / `rwmutex[T]` and guards | `sync.Mutex`/`RWMutex` beside the value, `Lock()` … `Unlock()` at the guard's end of life |
| `rc[cell[T]]`, `arc[T]`, `weak[T]` | `*T` (weak: `*T` or `weak.Pointer[T]`) |
| `cell[T]` guards | plain access (run-time borrow checks dropped) |
| `&func` owning closures, `*func` types | plain closures, `func` types |
| `Drop` at end of scope / move | explicit calls at the points GBC destroys values (the compiler already computes them) or `defer` |
| `wg.Go`, scoped goroutines | `wg.Go` (Go ≥ 1.25) or `Add`/`Done` |
| GBC stdlib signatures (`strings.ToUpper(&s)`, `sort.Slice(mut(xs), func(a, b ref[T]) bool)`) | Go stdlib calls (`strings.ToUpper(s)`, index-based `less`) |

## Open questions (resolve before activating)
- **Cleanup.** Emit explicit `Drop` calls at the destruction points the
  compiler computes (exact, verbose), or `defer` (simpler, runs later)?
  Unwinding on panic: wrap in `defer` where a panic can occur?
- **`clone` depth.** GBC `clone` is deep for owned elements (a
  `[]string` clone owns new strings). Go strings are immutable, so a
  shallow copy is equivalent for strings; for slices of slices/maps/boxes
  the erasure must deep-copy. Generate per-type clone helpers?
- **Map iteration order.** GBC iterates maps in insertion order, Go
  randomly. Preserve by emitting an ordered map, or accept the
  difference (and say so in the output)?
- **Lost checks.** `cell` borrow panics and `-leakcheck` have no Go
  equivalent; drop silently or emit a comment?
- **Stdlib differences.** GBC library deviations (0014, 0015, e.g.
  `sort.Slice` comparator shape, `bufio` flush) need per-call rewrites;
  which are in scope?
- **Output layout.** One package per GBC package with a `go.mod`; how do
  GBC modules (M35) map? Generated-file header?
- **Round trip.** Is `translate` → `erase` expected to give back
  something close to the original Go (useful as a translator test)?
- **Verification.** Every run fixture and bench program erased, built
  with `go build`, and its output diffed against the GBC build; `go vet`
  clean; `go test -race` on concurrent fixtures.
- **Design doc.** Needs a proposal (`docs/design/00NN-erase-to-go.md`)
  accepted before tasks are written.

Tasks are written when this plan is activated, not before.
