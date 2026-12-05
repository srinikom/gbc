# Progress: M34-networking

## Current State  (rewritten each session)
- T1 (`net`) done 2026-12-05: TCP sockets with the processor handoff, exit accounting (`gbc_nnetwait`), translator mapping for deferred interface calls, Go by Example serve mode (tcp-server ok). T2 (`net/url`) done: Go's url.go adapted, differential test, url-parsing ok. Next: T3 (http server; header.go, sniff.go, request.go, server_gbc.go drafted under stdlib/gosrc/net/http, not yet listed).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): net, net/url and net/http are Go under stdlib/gosrc lowered by stdlib/lower; externs and constructs Go cannot spell in gbc-tagged files (0050 decision 1).
- 2026-12-05 (planning, delegated): no network poller in M34; blocking sockets with the processor handoff (0050 decision 3). Chosen over an epoll poller for correctness first; the poller, deadlines and timeouts are a later plan.
- 2026-12-05 (planning, delegated): Close takes a shared receiver and only shuts the socket down; the descriptor is closed by the destructor, so no concurrent call can use a reused descriptor (0050 decision 4).
- 2026-12-05 (planning, delegated): request bodies are read into owned buffers before the handler runs, so no request borrows the connection (0050 decision 6); a borrowing Request[a] is left unresolved.
- 2026-12-05 (planning, delegated): HandleFunc functions run behind a per-route mutex (a *func call is exclusive, 0004); Handler values run concurrently through arc and the shared ServeHTTP. Depends on M58 for unlocked function handlers (0050 decision 8).
- 2026-12-05 (T1): goroutines waiting in socket calls are counted in gbc_nnetwait and treated as blocked at exit (no wait, leak check skipped), like pipe readers; they are never reported as a deadlock.
- 2026-12-05 (T1): the translator runs `defer x.M()` (M an interface method, constant arguments, x a never-changed local or a field path of one, not in a loop) as a deferred literal, since GBC cannot defer an interface call (tcp-server's `defer conn.Close()`).
- 2026-12-05 (T1): writes use send(MSG_NOSIGNAL) so a write to a closed peer returns EPIPE (Go ignores SIGPIPE on sockets).
- 2026-12-05 (T1): the Go by Example harness got its serve mode and `network` status now (planned in T5) because tcp-server needed it.

## Bugs found, not fixed
- Translator: `m[key] = append(m[key], x)` with key a (borrowed) string parameter is "cannot move out of map entry"; with a local key it appends in place. url.Values.Add copies the key to a local.
- Translator: a parameter used only as a `delete` key is inferred mut (`func (v Values) Del(key string)` became `Del(key mut[string])`, so `v.Del("x")` fails); pinned with //gbc:param key=ref.
- fmt ignores a Go value-receiver String/Error method on a non-Copy type in Go-source mode (the translator lowers it to a shared receiver; fmt only applies ref receivers to references): fmt.Println(net.IP) prints bytes, %s prints nothing. Recorded in docs/limitations.md (Networking); tests call String() explicitly.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Checked the ownership core in GBC syntax before writing 0050: a ResponseWriter interface whose Header method returns a mut[Header] borrow, a response with a mutex-guarded body (Write through a shared receiver, so it stays an io.Writer), a ServeMux with arc[mutex[*func(mut[ResponseWriter], mut[Request])]] routes, and an arc[Handler] cloned into four goroutines: compiles and runs leak-free. A mutating Write is rejected against a shared interface method, as 0050 decision 8 relies on.

### Session: 2026-12-05, T1 (net)
- net in Go (net.go, ip.go) + extern_gbc.go; C in runtime/gbc_std.h (socket/bind/listen/accept4/connect/send/shutdown/getsockname/getpeername). TestStdDifferentialNet, net_echo, net_conn, TestSchedNetExit added; tsan and sanitize clean. Translator: deferIfaceAtExit in patterns.go (defer_iface golden). GBE: serve mode + network status; tcp-server ok. Full make check: coordinator, on merge.

### Session: 2026-12-05, T2 (net/url)
- url.go adapted from Go 1.26 (own IPv4/IPv6 host checks instead of netip); nil-receiver checks removed (GBC receivers are never nil). TestStdDifferentialURL passed first run. Two translator bugs worked around (Bugs). Full make check: coordinator, on merge.
