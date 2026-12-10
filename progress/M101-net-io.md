# Progress: M101-net-io

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0078 decisions 9-13, accepted with M99; 10 tasks written). No task started. Ready task: T1. T3, T4 and T5 also need M99 T1 (address values) done; T9 needs M99 T3 (handler closures). M107's `HandleHTTP`/`DialHTTP` wait for T9.

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0078 decision 9 (a): poll-based deadlines on the blocking design (poll(2) with the remaining time, non-blocking I/O while a deadline is set, a wake eventfd per descriptor); the epoll poller stays 0050's unresolved question.
- 2026-12-09 (planning, delegated): 0078 decision 10 (a): getaddrinfo/getnameinfo for host lookups and dialing by name; Go's pure-Go DNS client (lowered) for MX/NS/SRV/TXT; a context does not interrupt a running getaddrinfo.
- 2026-12-09 (planning, delegated): 0078 decisions 11 and 12 as written (UDP, Unix sockets, net.Pipe as two owned ends sharing an arc, Buffers; descriptor hand-off by dup with close-on-exec).
- 2026-12-09 (planning, delegated): 0078 decision 13: provide Hijacker; Hijack untracks the connection and returns an owned net.Conn holding its arc; ResponseController is a borrowing struct over the ResponseWriter.
- 2026-12-09 (planning, delegated): cross-plan dependencies stated in task text, not deps: T3, T4, T5 need M99 T1; T9 needs M99 T3.

## Blockers
- (none)

## Log
- 2026-12-09: approved (the human: "activate all four", under the delegation); tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
