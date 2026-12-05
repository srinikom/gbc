---
id: M68-owning-struct-fields
title: Structs that own the pointers and slices Go code stores in them
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 60
summary: Borrowing structs cross functions with elided lifetimes, unset view fields are empty views, `var s S` is initialized field by field, and fields that both own and borrow become maybe-owned (statically hoisted, or a run-time Cow); boxes and interface values carry the lifetime
---

# M68: Structs that own the pointers and slices Go code stores in them

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
The human reviewed the approach on 2026-12-05 (below). Planned and
approved 2026-12-05 under the human's delegation (design 0052, tasks
below).

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** enabler (needed by most Tier 1-2 plans)


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05; the human chose the Rust-style trio in review).
- **Shipped (0052):** empty views for unset slice fields and definite initialization of `var s S` (T1); borrowing structs as parameters and results with elided lifetimes (T2); owning stores hoisted at local constructions (T3); `maybe`/`mutmaybe` fields across types, IR, borrow checker and codegen (T4) and their translator use (T5); `*S[a]` boxes (T6); `I[a]` interface values (T7); corpus re-run (T8); plan change (delegated): self-referential slice fields as offset pairs (T9-T10); flate's pointer-to-sibling fields decided as no rule, ported by M71 (T11).
- **Results:** survey (first-gate total / borrowing-struct): encoding/binary 6/6 -> past the gate, encoding/csv 7/7 -> 7/0, image 77/76 -> 2, lzw 5/5 -> past the gate, base32 and ascii85 past the gate, flate unchanged (M71). Corpus borrowing-struct errors 650 in 16 packages -> 281 in 15; go-logfmt/logfmt -> needs-hints. Full test suite and sanitize over all run fixtures green at 7593bc5 (plus the 4f4e645 test fix).
- **Surprises:** two regressions reached main between merges and were fixed: a use-after-free in T6 (destroying a box did not use its borrows; fixed in T7 with adversarial fixtures) and a compiler stack overflow on recursive types with reflection data (HasUserDrop following boxes; fix 7593bc5, fixture json_recursive). Lesson: run the full suite and sanitize on each merged task batch before building on it, and add adversarial Drop cases for every new ownership container.
- **Follow-ups:** `ref[I]` parameters from a by-value borrowing struct; values (not boxes) converted to `I[a]`; generic borrowing structs boxed; methods returning data inside box fields need `//gbc:result`; a box keeps one loan set for all lifetimes (sound, imprecise); `I[a]` borrows last to end of scope; the 281 remaining corpus errors not sub-classified; mutating Read/Write vs shared library interfaces.
- Commits: `git log --grep '^M68'`.

## Background
The largest blocker in the survey (~650 diagnostics in 30+ packages:
`go/types` 248, `math/big` 164, `image` 59, `container/list` 25,
`compress/*`, `encoding/binary`, `crypto/rsa`, `debug/*`, `go/ast`,
`go/printer`): a struct whose pointer or slice field the translator
infers as a borrow "cannot be passed to or returned from a function",
"stored in a box", "stored in an interface" or "has a zero value", and
fields that are assigned both owned and borrowed values "both own and
borrow". Typical Go: `&decoder{buf: b}` returned by a constructor,
`math/big.nat` slices reused as scratch space, `image.RGBA{Pix: ...}`.
The same class blocks 16 corpus packages, 8 of them first
(docs/ecosystem.md, blocked:borrowing-struct).

Baseline (main 616b9f6, 2026-12-05), first-gate diagnostics / of them
borrowing-struct: `encoding/binary` 6/6, `compress/flate` 15/14,
`compress/lzw` 6/6, `encoding/csv` 7/7, `encoding/base32` 2/2,
`encoding/ascii85` 2/2, `image` 77/76. Corpus: 8 packages
blocked:borrowing-struct; blocker report borrowing-struct 16 packages /
650 errors, owns-and-borrows 9 / 41. The sites are read and classified in
0052 "Motivation".

## Goal
Go structs that hold borrowed slices and pointers translate where Rust
would accept the equivalent program: they cross function boundaries with
elided lifetimes, live in boxes and interface values that carry the
lifetime, start empty and are filled field by field, and hold owned or
borrowed data in one field. Everything else keeps a precise rejection.

## Design
[0052-owning-struct-fields](../../docs/design/0052-owning-struct-fields.md)
(`Status: accepted`, delegated), amending 0025, 0049 and 0008:
1. unset view fields are empty views (Rust's `&[]`);
2. definite initialization of `var s S` by the field assignments that
   follow it;
3. borrowing-struct parameters and results with elided lifetimes; callers
   of `*S` results and local `&S{...}` boxes hold values;
4. maybe-owned fields: hoisted to a local where the struct stays in its
   function (a), a run-time `maybe[T, a]` / `mutmaybe[T, a]` otherwise (b);
5. `*S[a]` boxes;
6. `I[a]` interface values.

## Decided (2026-12-05, human review)
Approach: the Rust-style trio, all as translator inference that the
borrow checker re-verifies (no rejection is weakened; anything the
checker cannot prove stays rejected with a precise message). A new
design doc (amending 0025/0049) comes first.
1. **Lifetime elision for borrowing structs across functions:** infer
   the lifetime parameters of functions that take or return a borrowing
   struct (Rust's elision rules: one borrowed input gives the output its
   lifetime; otherwise the receiver's; otherwise rejected), and allow
   boxes and interface values of borrowing structs that carry the
   lifetime. Targets the ~185 "cannot be passed to or returned from a
   function" sites and the box/interface ones.
2. **Maybe-owned fields (Rust's `Cow`):** a field built from owned data
   at some sites and borrowed data at others (`encoding/binary`'s
   `&decoder{buf: make(...)}` and `&decoder{buf: buf[:n]}`) gets a
   field kind that is either owned or borrowed at run time, with the
   struct's lifetime bounding the borrowed case; writes through it are
   allowed only when owned (or rejected statically).
3. **Definite initialization:** a borrowing struct declared empty
   (`var f decompressor`) may be filled field by field before any use.

Sampled 2026-12-05: `math/big`'s 155 sites are results that reuse the
receiver's storage (`z = z.make(n)`), a consuming-receiver pattern
(0044) for M73, and `go/types`' are its cyclic graph (M78); neither is
this plan's.

## Decided (2026-12-05, delegated)
- **Which inference rules are sound and cover most sites** (open
  question 1): the sites of `encoding/binary`, `compress/flate`,
  `compress/lzw`, `encoding/csv`, `encoding/base32`, `encoding/ascii85`,
  `image` and the corpus were read (0052 "Motivation"). Rules: 0052
  decisions 1-6. The biggest corpus class, "literal leaves F unset"
  (374), is nil slice fields: decision 1 (empty views), added to the
  trio as the zero-value half of definite initialization (Rust's
  `Default` for `&[T]`). `math/big` is excluded (M73), as the human's
  sample found.
- **Elision rule** (human's decision 1): GBC's elided result already
  borrows from every reference-carrying argument (0008); with one such
  input or a receiver that is Rust's rule, and with several it keeps all
  of them borrowed at the call site, which the checker enforces. The
  "otherwise rejected" case is the checker's own rejection of a result
  that borrows a local. Named lifetimes are introduced only where a
  parameter is stored into another parameter's struct (0025 decision 2
  generalized).
- **Writes through maybe-owned fields** (human's decision 2): a written
  field is `mutmaybe[T, a]`, whose borrowed state is an exclusive
  `mutview`, so writes are sound in both states and Go's aliasing is
  preserved; a read-only `maybe[T, a]` rejects writes statically. No
  run-time panic is needed. There is no move-out of the owned state.
- **Static before run time**: owning stores at constructions of a struct
  value that stays in its function are hoisted into a local the field
  borrows (decision 4a, covers `encoding/binary`); the run-time field
  (4b) only where the struct escapes (`image.NewRGBA`).
- **Interaction with `//gbc:clone`** (open question 2): these rules never
  clone. The translator still suggests `//gbc:clone` only where it did
  before (an aliasing store it cannot express); cloning on its own where
  the source is dead afterwards is not adopted (behaviour changes if the
  analysis is wrong, and a move does the same when it is right).
- **Self-referential fields** (`flate`, `lzw`, `base32`, `ascii85`):
  outside the trio and not expressible with lifetimes; recorded as a
  plan change request (an index rewrite) in progress, not done here.
- **Linked structures** (`container/list`, `go/ast` parents,
  `blackfriday.Node`, `btree`) stay out (M74, M77/M78), as the plan said.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples (0052).
- Every translation is checked GBC; the translator never introduces a
  clone or `rc` for these rules.
- Ownership features come with run and fail fixtures (testdata/AGENTS.md);
  soundness neighbours in `testdata/fail/adversarial.go` (Go) or
  `testdata/gbcsyntax/fail/adversarial_gbc.go` (GBC syntax).
- Changes to codegen or the runtime (T4): `make sanitize` on the affected
  fixtures.
- Deterministic output: edits, hoisted locals and empty-view globals in
  source order.
- Each task measures the first-gate diagnostics of the surveyed packages
  (progress table).

## Out of scope
Doubly linked and cyclic structures (M74); `go/types`' object graph (M78);
`math/big`'s receiver reuse (M73); self-referential fields other than
T9's slice offsets and T11's decision;
aliasing stores that need a clone (`csv.lastRecord`, `yaml` token values).

## Acceptance (milestone)
- 0052 decisions 1-6 implemented, each with translate (or GBC-syntax)
  run fixtures matching `go run`, fail fixtures and adversarial cases.
- The surveyed packages' first-gate borrowing-struct diagnostics measured
  after each task; the corpus re-run recorded in `ecosystem/manifest.txt`
  and docs/ecosystem.md.
- 0052 `Status: implemented`; 0008, 0025, 0049, docs/limitations.md,
  docs/gbc-syntax.md (new types), docs/testing.md updated.
- gofmt, `go vet ./...`, roadmap check and the affected packages' tests
  per task; full `make check` by the coordinator on merge; `make
  sanitize` for T4/T5 fixtures.

## Tasks
[M68-owning-struct-fields.tasks.yaml](M68-owning-struct-fields.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Translator: empty views for unset view fields and `var s S`; definite initialization (0052 decisions 1, 2) | — |
| T2 | Translator: borrowing-struct parameters and results with elided lifetimes; callers of `*S` results and local boxes hold values (decision 3) | T1 |
| T3 | Translator: owning stores at constructions of non-escaping structs hoisted into locals (decision 4a) | T2 |
| T4 | Checker and codegen: `maybe[T, a]` / `mutmaybe[T, a]` in GBC syntax (decision 4b) | — |
| T5 | Translator: fields that own and borrow in escaping structs become maybe fields (decision 4b) | T3, T4 |
| T6 | Checker: `*S[a]` boxes; translator emits them (decision 5) | T2 |
| T7 | Checker: `I[a]` interface values; translator emits them (decision 6) | T6 |
| T8 | Survey and corpus re-run, manifest, docs | T1-T7 |
| T9 | Translator: slice fields into the struct's own array become offsets (0052 decision 7, plan change 2026-12-05) | T7 |
| T10 | Survey (flate, lzw, base32, ascii85) and corpus re-run after T9; docs | T8, T9 |
| T11 | Pointer fields to sibling fields (flate's `f.hl = &f.h1`): decide a sound form or record the decision needed | T9 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | Self-referential fields (flate, lzw, base32, ascii85) brought in scope from the plan change request: slice fields only ever assigned sub-slices of the same struct's array field become offset pairs into it (0052 amendment, decision 7). Approved because the rewrite outputs owned GBC without references that the type and borrow checkers verify as any other code (no new ownership rule, no rejection weakened); anything whose behaviour could differ keeps its rejection. Pointer fields to sibling fields are only to be decided (T11). Tasks T9-T11 added. | human (delegated, 2026-12-05) |
