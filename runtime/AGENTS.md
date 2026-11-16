# runtime — module rules

Applies to the C runtime linked into generated programs. The root AGENTS.md
still applies.

- No garbage collector and no Go runtime: libc, libm and pthreads only. `TestNoGCDependencies` checks the linked symbols; extend its allow-list only for a documented reason.
- Every allocation goes through the counting allocator so `-leakcheck` and fixture counters see it; file descriptors are counted too.
- After any change here: `make sanitize` and `make tsan` for the affected fixtures, and the scheduler tests (`go test ./internal/driver -run TestSched`) for anything that touches goroutines, channels, locks or per-goroutine state.
- The user-space scheduler's context switch is x86-64 Linux only; other targets must keep working with `-sched=threads`.
- Per-goroutine state is read through the volatile thread pointer, never a cached thread-local address (goroutines migrate between workers; see 0017).
