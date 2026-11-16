---
id: M18-named-results
title: Named results
status: done
priority: 18
shipped: 2026-11-15
summary: Named results, bare returns, deferred calls that change results, recover setting results
---

# M18: Named results

## Goal
Named result variables (zero-initialized; types without a zero value must be
assigned before every return); bare `return`; deferred closures that read and
modify results; `recover` setting results.

## Acceptance (milestone)
- Proposal; fixtures for bare returns, defer-modified results, `recover` returning errors, `Drop` result types; cleanup counted on every path.

## Design
[0020-named-results](../../docs/design/0020-named-results.md).

## Decisions
- `return x, y` assigns the results, runs deferred calls, then moves them into the result (also on recovery); results without a zero value start uninitialized.

---
## Retrospective
- **Shipped:** body variables, bare returns with Go's shadowing rule, a diagnostic for a named result without a zero value left unassigned.
- **Later fix (2026-11-15, `7bc9772`):** an early bare return of an unassigned named result reported a move "in a previous iteration of the loop"; it now says the result may be unassigned.
- **Evidence:** fixtures `named_results`, two fail files, translator corpus entry `named`.
- Commit: `bd8ceb2`.
