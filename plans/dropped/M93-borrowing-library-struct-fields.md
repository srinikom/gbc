---
id: M93-borrowing-library-struct-fields
title: Borrowing library structs as fields
status: dropped
priority: 70
summary: Let a struct that borrows hold a library value that itself borrows (bufio.Reader[a] inside Tokenizer[a]), moved out of M91 (its T7)
---

# M93: Borrowing library structs as fields

Dropped 2026-12-09 (planning, delegated): folded into [M97](../queued/M97-borrowing-struct-shapes.md) with the other borrowing-struct shapes the corpus needs; the goal and open questions below move there.

Queued 2026-12-06 from M91's close-out (its T7, moved out under the
human's delegation). Not planned or approved yet.

## Goal
A Go field of a library borrowing struct (`input bufio.Reader` in
shlex's `Tokenizer`) must become `bufio.Reader[a]` inside
`Tokenizer[a lifetime]`; the constructor becomes generic over that
lifetime, and Go's `*bufio.NewReader(r)` loses its `*` (GBC returns a
value). Design 0052 (owning struct fields) has no such field kind.
Analysis and repro: progress/M91-translator-corpus-gaps-3.md (T7) and
the shlex repro recorded there. Payoff today: shlex (with three other
blockers); csv/quotedprintable-style library code written by hand in
M70 could be lowered instead.

## Open questions (planning)
- The field kind's rules in 0052 (amendment) with accepted and
  rejected examples; ulid's shape (a bufio reader stored in an
  `io.Reader` field) stays rejected.
- Whether the soundness of the new field kind needs the human (it adds
  a borrow-carrying field form: treat as a soundness question unless it
  reduces to existing rules).

## Depends on
- M68-owning-struct-fields (done), M91 (done)
