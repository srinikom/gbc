---
id: M45-sentinel-reexport
title: Error globals from other sentinels
status: dropped
priority: 45
summary: User packages may initialize an error global from another package-level sentinel (var ErrX = io.EOF), keeping its identity, as the standard library does since M40
---

# M45: Error globals from other sentinels (draft)

Dropped 2026-12-05 (planning session, human): folded into [M61](../queued/M61-translator-corpus-gaps.md) with the other Go-compat translator gaps; the questions below move there.


Queued on 2026-11-22 from the decisions review (proposal from M40 T2).

## Background
Package-level `error` variables must be initialized with `errors.New`
(or a `%w` wrapping of a sentinel, 0028). M40 T2 let the standard
library initialize one from another package's sentinel (`os.ErrNotExist
= fs.ErrNotExist`, `checkGlobalIface` in internal/types/pkg.go): the new
global has the same identity, so `errors.Is` and `==` see one error, as
in Go. User code still gets "package-level error variables must be
initialized with errors.New".

## Goal
`var ErrX = pkg.Sentinel` (and `= ErrY` within the package) is accepted
in user packages with Go's semantics; the translator emits it unchanged.

## Open questions (resolve before activating)
- Allowed initializers: only a sentinel expression (`errors.New` result
  or a re-export), or any package-level `error` known at compile time
  (`fmt.Errorf` without `%w` is not a sentinel today).
- Initialization order across packages (0013) and cycles within one.
- Amendments: 0014 (re-export rule now stdlib-only), 0028 (sentinels).

Tasks are written when this plan is activated, not before.
