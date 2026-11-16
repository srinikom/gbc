---
id: M14-translator
title: Go → GBC translator
status: done
priority: 14
shipped: 2026-11-14
summary: gbc translate rewrites ordinary Go into GBC, with -clone and -rc opt-ins
---

# M14: Go → GBC translator

## Goal
A source-to-source tool that rewrites ordinary Go into GBC: infer
`view`/`mutview` for `[]T` parameters, insert `[:]`, `&`/`mut(...)` borrows and
`clone` where needed, and report constructs with no GBC equivalent; patterns
for sort comparators, `wg.Add`/`Done` → `wg.Go`, `sync.Mutex` → `mutex[T]`,
mutable globals → atomics/initializer functions, interface boxing; opt-in
`-clone` and `-rc` (`rc[cell[T]]`).

## Acceptance (milestone)
- Proposal; the translated corpus compiles and matches `go run` output.

## Design
[0016-translator](../../docs/design/0016-translator.md).

---
## Retrospective
- **Shipped:** `gbc translate [-o dir] [-clone] [-rc] [-partial]`: type-checks with `go/types`, infers parameter/receiver/range modes by a fixed point over the package, rewrites by offset-preserving source edits (diagnostics map back to Go positions), runs GBC's own checker in a repair loop (exact clones of strings, string/Copy aggregates, channels and rc handles; `-clone` for the rest, each reported; `-rc` turns aliased `*T` into `rc[cell[T]]`). Patterns for sort comparators, `wg.Go`, struct/local/package mutexes with guards (early unlocks; accesses outside regions lock per statement), atomics, initializer functions, boxing, owning closures, variadics, embedded fields, `defer f.Close()`/`w.Flush()`.
- **Surprises:** `fmt.Sprint` treated a `ref[string]` operand as a non-string when inserting spaces (codegen fix, `fmt_refspace` fixture); nondeterministic temporaries from map iteration (all generation now in source order, checked by repeated translation).
- **Evidence:** 14 translated programs match `go run` (also under ASan/UBSan), 6 reject fixtures, corpus of 17 gocompat fixtures and 10 benchmark twins, 150 s `FuzzTranslate` clean (≈ 400k inputs); translated benchmarks at parity with hand-written GBC.
- Commits: `314aa43`, `f7db541`, `0178f69`, `7fdc841`.
