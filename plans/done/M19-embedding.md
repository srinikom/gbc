---
id: M19-embedding
title: Struct embedding
status: done
priority: 19
shipped: 2026-11-15
summary: Embedded T, *T and interface fields; promoted fields and methods borrow only the embedded field
---

# M19: Struct embedding

## Goal
Embedded `T` and `*T` (owning box) fields; promoted fields and methods
borrowing only the embedded field; promotion through `ref`/`mut` receivers and
nil boxes (panic); interface satisfaction via promoted methods; Go's ambiguity
and shadowing rules; embedded `Drop` is not the outer type's destructor;
embedded interfaces; translator support.

## Acceptance (milestone)
- Proposal; fixtures for disjoint borrows, promotion depth, interface satisfaction, destruction order; translator corpus entries.

## Design
[0021-embedding](../../docs/design/0021-embedding.md).

## Decisions
- Promoted selectors become explicit field paths, so borrows and moves touch only the embedded field; promoted methods work as method values; embedded boxes move out like any field.

---
## Retrospective
- **Shipped:** method-table trampolines follow the path; nil boxes panic as in Go; `fmt` `Error`/`String` through promoted methods; `Drop` never promoted. The translator keeps embedding as written (the old flattening pass was removed, `72e48c1`).
- **Evidence:** fixtures `embed` (gocompat), `embed_own`, two fail files, translator corpus entry `embed`.
- Commits: `def3ca8`, `72e48c1`, `69bdf87`.
