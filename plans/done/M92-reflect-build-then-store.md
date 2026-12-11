---
id: M92-reflect-build-then-store
title: reflect build-then-store
status: done
priority: 64
approved: 2026-12-09
shipped: 2026-12-11
approval: delegated by the human (2026-12-09); soundness decisions of design 0075 by the human (2026-12-09): 1 (B), 2 (B), 3 (B)
summary: An ownership rule for storing a reflect-built value into another Value's field (toml, mapstructure, go-querystring), helpers returning settable Values, and in-place-or-new variables
---

# M92: reflect build-then-store

Queued 2026-12-06: the human chose to defer this soundness question
from M91 to its own plan, designed for the human's review before
implementation (not delegated). Approved 2026-12-09 under the human's
delegation (design 0075), on main 3ac64a40; the human decided the three
soundness questions the same day.

## Retrospective
Closed 2026-12-11 (close-out under the human's delegation, by the
coordinator).
- **Shipped:** `reflect.MutValue.Take` moving a place's value into an
  owned `any` (T1, af15e3de; 0075 decision 1 (B)); translator anchors
  for reflect constructor results, stores through `Take`,
  use-after-store reports, `reflect.Value.Equal`, mixed declarations
  split (T2, f21bbe3e; decisions 1, 4-8); helpers returning a settable
  Value as `MutValue[a]` tied to their one source parameter (T3,
  bcc44011; decision 2 (B)); in-place-or-new variables with an anchor
  and a flag (T4, bc73c00d; decision 3 (B)); the corpus re-run and docs
  (T5, 8240b9e3). Design 0075 (implemented).
- **Results:** as expected, no target package changed status (toml,
  mapstructure, go-querystring stay `blocked:reflect-setter` on the
  shapes 0075 leaves rejected); x/sync/syncmap's tests moved to
  needs-hints. The remaining reflect-setter errors and next blockers
  per package are in docs/ecosystem.md "M92 re-run".
- **Decisions:** defaults under the delegation of 2026-12-10, pending
  review (progress/M92 Decisions): `Take` of a non-`any` pointer view
  panics; anchors are hoisted temporaries in the constructor's
  statement block (a constructor assigned to an outer-block variable,
  go-querystring's `sv`, stays reported); helper results traced to
  exactly one parameter, methods keep the elided lifetime; in-place
  candidates limited to `v := target` with one `target.Set(v)` after.
- **Surprises:** none beyond the defaults above; toml's `indirect`
  stays reported because of its `v.Addr()` return, a shape 0075 had
  put out of scope.
- **Follow-ups:** the reflect API gaps the decoders reach next
  (`Value.Addr` with `Unmarshaler`, `MapKeys`, `MapOf`/`SliceOf`/
  `ArrayOf`, `Implements`, `NumMethod`, `AssignableTo`, `Convert`,
  `FieldByIndex`, `Comparable`) are owned by queued M106; in-place-or-new
  across functions (mapstructure's `decodeMap`) and a function-scope
  anchor for outer-block constructor assignments remain out of scope
  (listed in docs/ecosystem.md "M92 re-run").
- Full check green at e5bda862 (coordinator batch run 2026-12-11).
- Commits: `git log --grep '^M92'`.

## Goal
Decoders such as BurntSushi/toml (6 corpus packages),
mitchellh/mapstructure and google/go-querystring build a new value with
`reflect.New`, `MakeMap`, `MakeSlice` or `Zero`, fill it through
reflection, then store it into another Value's field or element
(`field.Set(v)`, `slice.Index(i).Set(v)`, `m.SetMapIndex(k, v)`).
Design 0057 (reflect MutValue) has no ownership rule for moving such a
built value in, so the pattern is rejected. Design 0075 gives the rule
(who owns the built value, how the store consumes it, what happens to
Values derived from it) and covers the two shapes that sit next to it
in the same decoders: helpers that return a settable Value (toml's
`indirect`, `rvalue`; mapstructure's `dereferencePtrToStructIfNeeded`)
and "in place or new" variables (mapstructure's
`decodeSlice`/`decodePtr`/`decodeArray`). yaml.v3 is not a target: it
is blocked first by borrowing structs (M97) and does not reach its
reflect code.

Expected outcome: M92 unblocks none of the 8 packages by itself. It
removes the `reflect-setter` blocker class. The packages then stop at
borrowing structs (toml: M97), a mutated package-level cache (toml:
M98) and missing reflect API (M106: `Implements`, `NumMethod`,
`MapKeys`, `MapOf`/`SliceOf`/`ArrayOf`, `AssignableTo`, `Convert`,
`FieldByIndex`, `Comparable`; toml's `Addr` with `Unmarshaler` calls,
which needs its own design). See 0075 "Corpus impact".

## Decided
- **1 (the human, 2026-12-09): (B).** Each constructor result gets an
  owned anchor local; a store consumes a built Value with
  `MutValue.Take()`, which moves the place's value into a new owned
  `any` and leaves a zero value (creatable places only). Using a built
  Value after its store is rejected.
- **2 (the human, 2026-12-09): (B).** A translated helper whose result
  is a settable Value returns `reflect.MutValue[a]` tied to its one
  settable parameter; two possible source parameters, or a local, stay
  rejected.
- **3 (the human, 2026-12-09): (B).** "In place or new" variables get
  an anchor plus a flag within one function; the final store happens
  only on the new path, the Go self-assignment is dropped. Across
  functions (`decodeMap`) stays rejected.
- **Read-only constructor uses** (0075 decision 4, delegated): the
  result gets an anchor local and the Values are borrows of it;
  `reflect.New(t).Interface()` as the only use becomes the owned `any`;
  `Kind`/`IsNil`/`Elem` of `New`'s own result go through the `MutValue`
  pointer view; setters other than `SetMapIndex` on
  `MakeMap`/`MakeSlice`/`Zero` results are reported (Go panics).
- **Mixed declarations** (decision 5, delegated): split when emitted.
- **`x = reflect.Append(x, e)`** on an anchored or in-place-or-new
  variable (decision 6, delegated) becomes the in-place `x.Append(e)`.
- **Sources not built here** (decision 7, delegated): unchanged
  (`SetFrom` under `//gbc:clone`; `SetMapIndex` from a `MapIndex` Value
  stays reported).
- **Anchor placement and store emission** (decision 8, delegated): one
  anchor per constructor call in the Go variable's scope, one root
  `MutValue` per anchor; `Take`/the move hoisted before the target's
  borrow; ownership never crosses a call.
- **Follow-up** (delegated): the reflect API gaps go to queued plan
  M106 "reflect API gaps for decoders".

## Out of scope
- `Value.Addr` and pointer-method calls through `Interface()` on a
  reflected place (toml's `Unmarshaler`); the reflect type constructors
  and read-only API gaps (M106).
- In-place-or-new across function boundaries (mapstructure's
  `decodeMap`); a cloning `SetMapIndexFrom`.

## Depends on
- M64-reflect-setters (done). Its corpus payoff needs M97 and M106.

## Constraints
- Never weaken a borrow-checker rejection; run and fail fixtures.

## Tasks
[M92-reflect-build-then-store.tasks.yaml](M92-reflect-build-then-store.tasks.yaml).
Design: [0075](../../docs/design/0075-reflect-build-then-store.md).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `MutValue.Take` (0075 decision 1 (B)); GBC-syntax run, fail and panic fixtures with drop counters; sanitize | — |
| T2 | Translator: anchors for constructor results, stores via `Take`, use-after-store reports, read-only constructor uses, mixed declarations split, `x = reflect.Append(x, ...)` in place (decisions 1, 4-8) | T1 |
| T3 | Translator: helpers returning a settable Value as `MutValue[a]` tied to their one settable parameter (decision 2 (B); toml `indirect`/`rvalue`) | T2 |
| T4 | Translator: in-place-or-new variables with an anchor and a flag (decision 3 (B); mapstructure `decodeSlice`/`decodePtr`/`decodeArray`) | T2 |
| T5 | Corpus re-run (toml ×6, mapstructure, go-querystring), manifest, next blockers, docs, 0075 implemented, `make check` | T1-T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | Goal widened to helpers returning settable Values and in-place-or-new variables; yaml dropped from the targets; the reflect API gaps split out to queued M106 | planning, delegated |
