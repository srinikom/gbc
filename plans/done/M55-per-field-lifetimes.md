---
id: M55-per-field-lifetimes
title: Per-field lifetimes in borrowing structs
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 10
summary: The borrow checker tracks each lifetime parameter of a borrowing struct separately, so a struct holding borrows of two sources (Pair[k, v lifetime]) can lend each field for its own source's lifetime; then the Go-source directives for named lifetimes (//gbc:borrows k v, //gbc:lifetime k) land
---

# M55: Per-field lifetimes in borrowing structs

Queued 2026-12-04 from M53 T2 (human, accepting the recommendation on
P4 named lifetimes). Planned 2026-12-05 under the human's delegation.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** one loan set per lifetime parameter of a borrowing struct (0049; `internal/borrow/slots.go`); `//gbc:borrows k v` and `//gbc:lifetime k` in Go input; drafts retired.
- **Results:** run fixture matching `go run`, fail fixtures in Go and GBC syntax, 9 adversarial cases; full test suite green on the merge at 9f556bc.
- **Surprises:** an adversarial case showed a `mut[Pair[a, a]]` method called through an interface leaves a dangling borrow; such methods can no longer satisfy interfaces or be method values (0049 decision 8, restrictive). No GBC-syntax fixture converts to Go: the two-lifetime cases are signature checks Go input cannot produce.
- **Follow-ups:** safe translator rejections (`e.key = e.val` across lifetimes; returning a local entry's key under `//gbc:result borrows(keys)`) recorded in limitations.
- Commits: 34164eb, ec701c0, 64c947c, 44f5b65.

## Background
M53 proposal P4 asked for named lifetimes in Go source:
`//gbc:borrows k v` on a struct and `//gbc:lifetime k` on each borrowing
field, lowering to `type Pair[k, v lifetime] struct { key view[byte, k];
val view[byte, v] }`. The translator side works (draft:
`docs/drafts/M55-named-lifetimes.translator.patch`, fixture
`docs/drafts/M55-named-lifetimes.fixture.go.txt`, against 5a4ed87). But the GBC
borrow checker tracks a struct's lifetimes together (0008 unresolved
question "per-field precision"; limitations "one loan set per local"),
so even in GBC syntax `func (p ref[Pair[a, b]]) K() view[byte, a] {
return p.k }` is rejected ("cannot return a value borrowing from
lifetime b"). Named lifetimes therefore give nothing over one lifetime
until the checker changes.

## Goal
A borrowing struct's lifetime parameters are tracked separately: a
field typed with lifetime `a` lends for `a` only, and a value of
`Pair[a, b]` keeps both loan sets. Then the translator's named-lifetime
directives land with run and fail fixtures.

## Design
[0049-per-field-lifetimes](../../docs/design/0049-per-field-lifetimes.md)
(`Status: accepted`, delegated), amending 0008 and 0025.

## Decided (2026-12-05, delegated)
- **Per-lifetime loan sets under moves and reborrows of the whole
  struct** (open question 1): sets are by parameter position; moves and
  copies carry each set to the same position; a reborrow's inner sets
  are the struct's sets; anything the checker cannot attribute to a
  position uses the union (the pre-0049 rule), so precision never drops
  a loan (0049 decisions 1-3). Stores through `mut[Pair[a, b]]` are
  checked per position in the callee and applied per position in the
  caller; positions sharing a lifetime are merged after a call; elided
  positions are distinct (decision 5).
- **Receiver bounds** (open question 2): no explicit bounds; inference
  from the receiver's type and the field types is enough (decision 6).
- **Fixtures to convert** (open question 3): the GBC-syntax fixtures
  whose only reason to stay GBC was two lifetimes in one struct. A scan
  of testdata/gbcsyntax (2026-12-05) finds no struct with two lifetimes;
  the two-lifetime cases are functions (`badReturn2[a, b lifetime]` in
  `gbcsyntax/fail/lifetime_annots_gbc.go`) whose Go form is
  `//gbc:result borrows(x)` already. T3 rescans after T2 and converts
  what the directives now express; the rest stays with its reason.

## Constraints
- No borrow-checker rejection is weakened for single-lifetime structs,
  references or tuples; every precision gain has a fail fixture for the
  unsafe neighbour in `testdata/gbcsyntax/fail/adversarial_gbc.go` (GBC
  syntax) and, once the directives land, `testdata/fail/adversarial.go`.
- A rule that would accept a dangling borrow the checker cannot rule
  out is not adopted: "decision needed (soundness)" in Progress.
- The checker reads only IR and signatures; lifetime names never reach
  the IR (internal/borrow/AGENTS.md).
- Deterministic diagnostics.

## Out of scope
Per-result precision for tuples and several results of one call;
outlives constraints; `//gbc:borrows` on generic types.

## Acceptance (milestone)
- `func (p ref[Pair[a, b]]) K() view[byte, a] { return p.k }` is
  accepted, and a caller can destroy the `b` buffer while the key is
  used; every unsafe neighbour is rejected (adversarial fixtures).
- `//gbc:borrows k v` and `//gbc:lifetime k` translate and run (run
  fixture matching `go run`), with translate and fail fixtures for every
  rejection.
- 0049 implemented; 0008, 0025, docs/directives.md, docs/gbc-syntax.md,
  docs/limitations.md, docs/gbc_vs_go.md, docs/gbc_vs_rust.md,
  docs/testing.md updated; the drafts in docs/drafts removed.
- gofmt, `go vet ./...`, roadmap check, and the borrow, translate and
  driver fixture tests green per task; full `make check` by the
  coordinator on merge.

## Tasks
[M55-per-field-lifetimes.tasks.yaml](M55-per-field-lifetimes.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Checker: per-position loan sets (0049 decisions 1-6); GBC-syntax run and fail fixtures, adversarial fixtures; 0008 amended | — |
| T2 | Translator: `//gbc:borrows k v`, `//gbc:lifetime k` (decision 7; adapt the M53 draft); translate, run and fail fixtures in Go; Go adversarial fixtures; directives docs | T1 |
| T3 | Convert the GBC-syntax fixtures the directives now express; docs (limitations, gbc-syntax, gbc_vs_go, gbc_vs_rust, 0001, 0040 lists, testing.md); remove the drafts | T2 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
