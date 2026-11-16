---
id: M28-generic-function-values
title: Generic function values
status: queued
priority: 28
summary: Instances of generic functions as function values (f := Map[int, string])
---

# M28: Generic function values (draft)

Split out of M24 in the 2026-11-16 planning session.

## Goal
`f := Map[int, string]`, passing `strconv.Itoa`-style generic instances as
`func` values, and method values of generic types' instances, as in Go.

## Open questions (resolve before activating)
- Monomorphize at the conversion point (one instance per distinct type argument list), as for calls?
- Inferred instantiation from the target type (`var f func(int) string = Show`)?

Tasks are written when this plan is activated, not before.
