# Progress: M75-net-extras

## Current State  (rewritten each session)
Planned and approved 2026-12-06 under the human's delegation (design
docs/design/0069-net-extras.md). T1 (net/netip) done; T2 (textproto)
next.

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): netip.Addr keeps a family tag and the zone as an owned string instead of unique.Handle; comparisons by value.
- 2026-12-06 (planning, delegated): httptest.Server and httputil.ReverseProxy over M34's per-request client and buffered server; connection reuse and request cancellation are a documented follow-up (need the epoll poller and deadlines), not queued.
- 2026-12-06 (planning, delegated): textproto.Reader/Writer own the bufio value they are given (a struct cannot hold a reference to a borrowing struct, M71 T7).
- 2026-12-06 (planning, delegated): mail bodies and multipart parts are read into owned memory; multipart part writers buffer until the next part; ReadForm keeps files in memory.
- 2026-12-06 (planning, delegated): self-contained packages first (netip, textproto, mail, multipart, smtp), then net/http additions, then httptest, httputil, cookiejar, httptrace, cgi, fcgi.
- 2026-12-06 (T1): netip zones are interned in a package-level table (an addrKind index past z6noz) instead of stored as a string field: a string field makes Addr non-plain data, so ranging over []netip.Addr and using Addr as a map key needed //gbc:clone in user code; interned zones are never released (docs/limitations.md).
- 2026-12-06 (T1): strconv gains Go's AppendInt and AppendUint (netip's AddrPort.String).
- 2026-12-06 (T1): translator: outermostPlaceAt skips a composite literal's type name (T{f: g}, g moved out of a package-level variable, was repaired to clone(T){f: g}); the diagnostic now names the variable.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log
- 2026-12-06 (planning, delegated): plan, tasks and design 0069 written; plan moved to plans/active.
- 2026-12-06 (T1): net/netip lowered from Go's source; differential test and fuzz equal to Go; translator repair fix with a fail fixture.
