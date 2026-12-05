# Progress: M34-networking

## Current State  (rewritten each session)
- All tasks T1-T5 done 2026-12-05 (0050 Status: implemented). The plan is ready for close-out in a planning session (not done here). Full make check: coordinator, on merge.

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
- 2026-12-05 (T3): Server.Serve takes the listener as Go does; a goroutine scoped to the call closes it on Server.Close, and accepted connections reach scoped goroutines through a channel, so connection goroutines borrow the server (no arc of its Handler). When Accept fails, Serve closes the server's connections and waits for them (Go leaves them running).
- 2026-12-05 (T3): the trailing-slash redirect is 307, as Go 1.22+'s mux (0050 said 301, Go's pre-1.22 code); 0050 updated.
- 2026-12-05 (T3): translator: a named function passed where a library callback borrows an interface or pointer parameter (HandleFunc) gets the borrowed modes itself instead of a copying adapter; ServeHTTP(w http.ResponseWriter, r *http.Request) methods get mut parameters; *net/http.Request, *url.URL and the other library types handed out as pointers stay boxes (stdBoxed).
- 2026-12-05 (T3): http handler rejections in Go input are translator errors (testdata/translate/fail/http_handler.go); the GBC-syntax fixtures show the borrow checker rejects the same shapes.
- 2026-12-05 (T5): Request.Context (not in 0050's list) returns context.Background(), never cancelled; Go by Example context runs as a server example (ok).
- 2026-12-05 (T5): Go by Example http-server is `unordered`, not `ok` as T5's description says: its /headers handler ranges over the request's header map (Go's order is random).
- 2026-12-05 (T5): the fuzz target is a black-box robustness check (status line or no answer; server still serves), not a comparison with Go's parser, whose accepted inputs differ in many details (header value bytes, absolute-form URIs).
- 2026-12-05 (after merge with M58): a named function passed to a library callback that borrows an interface or pointer takes the library's modes only when every value use of it is an argument of a library call (callbacks.go pinLibraryCallback, M58's planSpecFuncs rule for library callbacks); a function also used as a value elsewhere keeps Go's modes and is rejected by M58's diagnostic (fixture in translate/fail/http_handler.go).

## Bugs found, not fixed
- Translator: a range over a call result nested in another call, or a reassigned range variable fed through nested calls, sometimes yields "undefined: _tN" (strings.ReplaceAll(strings.ReplaceAll(v, ...)) assigned to the range variable; `for _, l := range strings.Split(...)` in a test program); worked around with locals.
- Translator: `req.Host = req.URL.Host` (a string field of a box field) is a partial move; worked around with `+ ""`.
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

### Session: 2026-12-05, T3 (http server)
- net/http Go files + server_gbc.go; differential test over raw TCP against Go 1.26 (with //go:debug httpmuxgo121=0, since Go builds the program without a module); tsan and sanitize clean; translator mappings for handlers (callbacks.go, modes.go, generate.go stdBoxed). GBE http-server unordered (Go's header map order). Fixed a T1 regression: testdata/gbcsyntax/fail/unsupported.go expected `import "net"` to be unknown (now net/smtp). Full make check: coordinator, on merge.

### Session: 2026-12-05, T4 (http client)
- client.go (Go): one connection per request, whole response read; url.Error wrapping. Differential test against the T3 server passed first run; tsan and sanitize clean. GBE http-client: `network` (compiles). Full make check: coordinator, on merge.

### Session: 2026-12-05, T5 (milestone acceptance)
- FuzzHTTPRequest (seeds in go test, make sanitize, 60 s fuzzing clean), GBE context ok, httphello benchmark (docs/performance.md), docs (0050 implemented, 0014, limitations, testing). Translator: a function passed to HandleFunc several times was pinned once and then adapted (fixed in callbacks.go). Extra fail fixture: a Handler holding a cell. Full make check: coordinator, on merge.

### Session: 2026-12-05, M58 reconciliation (after merge)
- On main, M58 counted HandleFunc's handler as a function value, so it kept owned modes and the HTTP differential tests and FuzzHTTPRequest failed. HandleFunc is a GBC-file signature, not a Go declaration a //gbc:param func spec could annotate, so the translator path was reconciled instead: pinCallbackParams replaced by pinLibraryCallback (only-library-argument check, removes the function from valueFuncs, records it in specFuncs). Fail fixture added for a handler also stored in a variable. Full make check: coordinator, on merge.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
