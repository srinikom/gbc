# Progress: M75-net-extras

## Current State  (rewritten each session)
Planned and approved 2026-12-06 under the human's delegation (design
docs/design/0069-net-extras.md). No task started.

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): netip.Addr keeps a family tag and the zone as an owned string instead of unique.Handle; comparisons by value.
- 2026-12-06 (planning, delegated): httptest.Server and httputil.ReverseProxy over M34's per-request client and buffered server; connection reuse and request cancellation are a documented follow-up (need the epoll poller and deadlines), not queued.
- 2026-12-06 (planning, delegated): textproto.Reader/Writer own the bufio value they are given (a struct cannot hold a reference to a borrowing struct, M71 T7).
- 2026-12-06 (planning, delegated): mail bodies and multipart parts are read into owned memory; multipart part writers buffer until the next part; ReadForm keeps files in memory.
- 2026-12-06 (planning, delegated): self-contained packages first (netip, textproto, mail, multipart, smtp), then net/http additions, then httptest, httputil, cookiejar, httptrace, cgi, fcgi.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log
- 2026-12-06 (planning, delegated): plan, tasks and design 0069 written; plan moved to plans/active.
