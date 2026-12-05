# Progress: M34-networking

## Current State  (rewritten each session)
- Plan approved under the delegation (2026-12-05): 0050-networking.md, tasks T1-T5. Next: T1 (`net`).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): net, net/url and net/http are Go under stdlib/gosrc lowered by stdlib/lower; externs and constructs Go cannot spell in gbc-tagged files (0050 decision 1).
- 2026-12-05 (planning, delegated): no network poller in M34; blocking sockets with the processor handoff (0050 decision 3). Chosen over an epoll poller for correctness first; the poller, deadlines and timeouts are a later plan.
- 2026-12-05 (planning, delegated): Close takes a shared receiver and only shuts the socket down; the descriptor is closed by the destructor, so no concurrent call can use a reused descriptor (0050 decision 4).
- 2026-12-05 (planning, delegated): request bodies are read into owned buffers before the handler runs, so no request borrows the connection (0050 decision 6); a borrowing Request[a] is left unresolved.
- 2026-12-05 (planning, delegated): HandleFunc functions run behind a per-route mutex (a *func call is exclusive, 0004); Handler values run concurrently through arc and the shared ServeHTTP. Depends on M58 for unlocked function handlers (0050 decision 8).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Checked the ownership core in GBC syntax before writing 0050: a ResponseWriter interface whose Header method returns a mut[Header] borrow, a response with a mutex-guarded body (Write through a shared receiver, so it stays an io.Writer), a ServeMux with arc[mutex[*func(mut[ResponseWriter], mut[Request])]] routes, and an arc[Handler] cloned into four goroutines: compiles and runs leak-free. A mutating Write is rejected against a shared interface method, as 0050 decision 8 relies on.
