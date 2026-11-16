---
id: M27-error-wrapping
title: Error wrapping
status: queued
priority: 27
summary: "%w, Unwrap chains, errors.As"
---

# M27: Error wrapping (draft)

## Goal
Go's error wrapping: `fmt.Errorf("...: %w", err)` moves the wrapped error in,
`errors.Unwrap`, `Is` through chains, and `errors.As` with a borrowing or
consuming target.

## Open questions (resolve before activating)
- `errors.As` target: `mut[T]` filled with a clone, or a borrow of the error inside the chain?
- Interaction with sentinel identity (0014): does wrapping keep the identity of the wrapped sentinel?

Tasks are written when this plan is activated, not before.
