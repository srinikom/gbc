---
id: M3-cleanup
title: Cleanup
status: done
priority: 3
shipped: 2026-11-13
summary: Drop elaboration on every exit path, user Drop, defer, abort-on-panic
---

# M3: Cleanup

## Goal
Drop elaboration on every exit path, user `Drop` methods, `defer`, and
abort-on-panic (superseded by unwinding in M11).

## Acceptance (milestone)
- Leak check and ASan/UBSan clean on all run fixtures; destructor-order fixtures.

---
## Retrospective
- **Shipped:** drop elaboration, `Drop`, `defer`, leak-checking allocator counters; cleanup-path stress fixture verified under ASan/UBSan (`257262e`).
- **Surprises:** UBSan found `memcpy(NULL)` for empty strings; a review found the slice allocation size could overflow (`b49499d`).
