---
id: M23-translator-lifetimes
title: Translator lifetime inference
status: queued
priority: 23
summary: Translate Go pointers and sub-slices that outlive a borrow into lifetime-annotated references
---

# M23: Translator lifetime inference (draft)

## Goal
`gbc translate` stops rejecting Go code that returns or stores pointers and
sub-slices into storage it does not own (the `tokenize` benchmark twin is the
reference case), by inferring `[a lifetime]` parameters and borrowing structs
(0008) instead.

## Open questions (resolve before activating)
- Inference scope: per function (signature-local) or whole-package fixed point like mode inference?
- When to give up and fall back to `-rc` versus rejecting.
- How much of 0008's "one loan set per local" imprecision shows up in translated code.

Tasks are written when this plan is activated, not before.
