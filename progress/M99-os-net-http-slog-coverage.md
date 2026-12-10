# Progress: M99-os-net-http-slog-coverage

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0078 accepted, 15 tasks written); network I/O (0078 decisions 9-13) split to the queued plan M101-net-io. No task started. Ready tasks: T1, T3, T4, T7, T10, T13. T12's `AddSource` part needs M94 T6 and T17.

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0078 decision 3 (C): `http.HandlerFunc` and `HandleFunc` are thread-safe owning closures `*func(sync, ...)` (the owning form of 0048's borrowing `func(sync, ...)`: captures moved in, only read, all thread-safe; calls are shared uses); a closure that is not thread-safe falls back to a per-closure lock (listed by -explain and docs/limitations.md).
- 2026-12-09 (planning, delegated): 0078 decision 0: split the plan; decisions 9-13 (deadlines, dialers, DNS, UDP, Unix sockets, net.Pipe, descriptor hand-off, HTTP timeouts, Hijacker, ResponseController, ClientConn) go to M101-net-io.
- 2026-12-09 (planning, delegated): 0078 decision 6 (a): `slog.Handler` is Go's interface with shared receivers; Text/JSON handlers in an owning form (implements Handler) and a borrowing form `TextHandler[a]` (today's, renamed).
- 2026-12-09 (planning, delegated): 0078 decision 7 (a): `slog.Value` owns its `any` (KindAny, KindLogValuer); `Any()` returns a borrow; 0039 clones where Go copies.
- 2026-12-09 (planning, delegated): 0078 decision 8: `LevelVar` is a library handle (an `arc` of an atomic) copied where Go copies the pointer; `ReplaceAttr` and `Server.ConnState` follow decision 3 (C) (thread-safe, else lock-guarded as 0069 decision 7); `slog.NewLogLogger` not provided.
- 2026-12-09 (planning, delegated): out of scope by design (0064 member mechanism): `SyscallConn` of files, connections and listeners, `Process.WithHandle`, `UnixConn.ReadMsgUnix`/`WriteMsgUnix`, `http.CloseNotifier`; raw IP sockets not provided (no plan).
- 2026-12-09 (planning, delegated): T12 depends on T3 as well as T11 (ReplaceAttr uses decision 3 (C)'s closure type).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0078 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
