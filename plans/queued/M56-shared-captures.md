---
id: M56-shared-captures
title: Captured variables shared between closures in Go source
status: queued
priority: 56
summary: A //gbc: directive (likely //gbc:shared on a captured variable) lets Go code share a captured variable that changes between closures, goroutines and the enclosing function, which Go input cannot express since the translator started rejecting it (2026-12-04)
---

# M56: Captured variables shared between closures (idea)

Queued 2026-12-04 (human, reviewing the M53 T8 findings).

## Background
An escaping function literal (returned, stored, appended) becomes an
owning closure, and a goroutine's literal outside the `wg.Go` form
takes what it uses; both get their own copy of a captured Copy
variable, where Go shares the variable. Until 2026-12-04 such programs
compiled and printed other values (`fs := []func(){func() { n++ }};
fs[0](); fmt.Println(n)`: Go 1, GBC 0). Maintenance fixes df3736b and
338581a reject them (`internal/translate/capturecopy.go`,
`testdata/translate/fail/capture_copy.go`). No directive expresses the
sharing: `//gbc:shared` on a variable (M53 P5) takes only maps and
slices, and the struct workaround (a pointer to a `//gbc:shared sync`
struct captured by two closures) fails with "cannot clone value of
type guard[...]".

## Goal
Go code that shares a changing captured variable between closures,
goroutines and the enclosing function compiles with Go's behaviour,
through a directive (or inference) that lowers the variable to a
shared cell: `rc[cell[T]]` when no goroutine captures it,
`arc[mutex[T]]` (or an atomic for integers) when one does. The
rejection stays for code without the directive, with the directive
named in the message.

## Open questions
- Directive or inference: `//gbc:shared` on the variable (extending
  P5 beyond maps and slices), or inferring the sharing from the
  rejected pattern (and reporting it under `-explain` as a divergence).
- Thread safety: which lowering when a goroutine captures the
  variable, and how reads outside the closures lock.
- The "cannot clone value of type guard[...]" bug with `//gbc:shared
  sync` structs captured by two closures: fix first (maintenance) or
  here.
- Interaction with loops (one variable shared by every iteration's
  closure) and with parallel subtests (M52 T6, `RunOwned`).
