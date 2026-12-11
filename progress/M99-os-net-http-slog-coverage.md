# Progress: M99-os-net-http-slog-coverage

## Current State  (rewritten each session)
T1, T2, T3 done (2026-12-10, lane b). T3: `*func(sync, ...)` (thread-safe owning closures) in the checker; `http.HandlerFunc` is one, with `LockedHandlerFunc` as the translator's fallback for handlers that are not thread-safe; `StripPrefix`, `MaxBytesHandler`, `AllowQuerySemicolons`, `TimeoutHandler`, `ServeMux.Handler`. Ready next: T4, T7, T10, T13; T8 (after T3) and T5 (after T4). T12's `AddSource` part needs M94 T6 and T17.

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0078 decision 3 (C): `http.HandlerFunc` and `HandleFunc` are thread-safe owning closures `*func(sync, ...)` (the owning form of 0048's borrowing `func(sync, ...)`: captures moved in, only read, all thread-safe; calls are shared uses); a closure that is not thread-safe falls back to a per-closure lock (listed by -explain and docs/limitations.md).
- 2026-12-09 (planning, delegated): 0078 decision 0: split the plan; decisions 9-13 (deadlines, dialers, DNS, UDP, Unix sockets, net.Pipe, descriptor hand-off, HTTP timeouts, Hijacker, ResponseController, ClientConn) go to M101-net-io.
- 2026-12-09 (planning, delegated): 0078 decision 6 (a): `slog.Handler` is Go's interface with shared receivers; Text/JSON handlers in an owning form (implements Handler) and a borrowing form `TextHandler[a]` (today's, renamed).
- 2026-12-09 (planning, delegated): 0078 decision 7 (a): `slog.Value` owns its `any` (KindAny, KindLogValuer); `Any()` returns a borrow; 0039 clones where Go copies.
- 2026-12-09 (planning, delegated): 0078 decision 8: `LevelVar` is a library handle (an `arc` of an atomic) copied where Go copies the pointer; `ReplaceAttr` and `Server.ConnState` follow decision 3 (C) (thread-safe, else lock-guarded as 0069 decision 7); `slog.NewLogLogger` not provided.
- 2026-12-09 (planning, delegated): out of scope by design (0064 member mechanism): `SyscallConn` of files, connections and listeners, `Process.WithHandle`, `UnixConn.ReadMsgUnix`/`WriteMsgUnix`, `http.CloseNotifier`; raw IP sockets not provided (no plan).
- 2026-12-09 (planning, delegated): T12 depends on T3 as well as T11 (ReplaceAttr uses decision 3 (C)'s closure type).

- 2026-12-10 (T1, default taken under the human's delegation of 2026-12-10, pending review): `encoding.TextUnmarshaler.UnmarshalText` is `//gbc:mut` (it was shared since M70), so `*net.IP` (and the pointer-receiver `UnmarshalText` of other packages) implement it, as 0078 decision 1 requires for mapstructure's hook. A call through the interface lends it mutably; no stdlib code called through it (json and xml use their own mutating `textUnmarshaler`). Sound: the mutation goes through an exclusive borrow. `BinaryUnmarshaler` keeps its shared receiver.
- 2026-12-10 (T1): `ResolveTCPAddr` now shares `ResolveUDPAddr`'s resolution (Go's `internetAddrList`/`forResolve` for numeric hosts and localhost): 16-byte IPs as Go, `""` meaning `tcp`; `Listen`/`Dial` keep their own `resolve`.

- 2026-12-10 (T2): `*net.Interface` is a box (`stdBoxed`), as `Addrs`/`MulticastAddrs` take a nil receiver; the MTU is read from `/sys/class/net/<name>/mtu` (getifaddrs has none; Go reads IFLA_MTU); an address belongs to the link its label names (`eth0:1` -> `eth0`). Go's IPv6 zone cache is not built (GBC resolves no zones).
- 2026-12-10 (T3, default taken under the human's delegation of 2026-12-10, pending review): the fallback lock is a GBC-only exported helper `http.LockedHandlerFunc(f *func(...)) HandlerFunc` (a thread-safe literal holding `mutex(f)`) that the translator writes around a handler the checker rejects as not thread-safe; Go never sees it.
- 2026-12-10 (T3, default taken under the human's delegation of 2026-12-10, pending review): `StripPrefix`/`AllowQuerySemicolons` lend the same request with its URL swapped (restored on return, not on panic) and `MaxBytesHandler` replaces its body, instead of Go's shallow copy (a GBC `Request` owns its body and header); `TimeoutHandler` runs the handler synchronously with a context cancelled at the limit and answers 503 when it returns. All in docs/limitations.md.
- 2026-12-10 (T3): a `*func` value whose captures are not known (a parameter, a variable) does not convert to `*func(sync, ...)` ("its captures are not known here"), the conservative choice; only literals `&func(...) {...}` and named functions do. A Go `func` parameter passed to `HandleFunc`/`http.HandlerFunc` therefore does not translate (docs/limitations.md).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0078 accepted, tasks written.

- 2026-12-10 (lane b): T1 done (783ed709). New: stdlib/gosrc/net/{ipnet,mac,addrs}.go; `TestStdDifferentialNetAddrs`, `FuzzNetParse` (60 s, also sanitized), run fixture `net_ipnet_text`. Corpus: pflag and mapstructure have no `net` errors left; both still blocked:reflect-setter (pflag `text.go:24`, M92; tests M98 and M79's DeepEqual; mapstructure `decode_hooks.go:83`, M92/M106). Found, not fixed (translator, separate from T1): `var z *net.UDPAddr` (a library pointer type used only through methods) translates to a zero `net.UDPAddr` value, so `z.String()` prints `:0` where Go prints `<nil>` (user types keep `*T`); `for _, c := range [][2]string{...}` passing `c[1]` to a `ref[string]` parameter fails to translate ("cannot use clone(...) as ref[string]"). Both are worked around in the differential test; both fixed as maintenance 2026-12-10 (progress/maintenance.md).
- 2026-12-10 (lane b): maintenance fixes found by T1 landed: nil library pointers (c6744211; `runtime.Func` boxed after M94 T17, 40028877), array range elements moved and lent in one call (c8d769bd); and the coordinator's M80 T2 regression (type switch over a lent `any` variable, c1fc02ac).
- 2026-12-10 (lane b): T2 done. New: stdlib/gosrc/net/interface.go, extern `sysInterfaces`; `TestStdDifferentialNetInterfaces`, run fixture `net_hardware_interface`. Corpus: google/uuid no net error left, still blocked:translate at `node.go:12` (nodeMu, M98); after it `node_net.go:29` returns a `net.HardwareAddr` as `[]byte` (Go's named-to-unnamed slice assignability is not translated: no plan, translator maintenance candidate; the fixture writes `[]byte(...)`).
- 2026-12-10 (lane b): maintenance: T2's claim above about named-to-unnamed slice assignability was wrong: it translates already (fixture `named_slice_unnamed`, c1173e4e); uuid's `node_net.go:29` blocker is the move out of the package-level cache (needs `//gbc:clone`). The reported `case Counter:` non-match over `mut[any]` was not reproduced (22673d25).
- 2026-12-10 (lane b): T3 done. Checker `*func(sync, ...)`, borrow `syncOwnEnvWhy`, IR shared calls and moved conversions; net/http `HandlerFunc`, `LockedHandlerFunc`, handlers_gbc.go; translator `stdOwnFnTypes`, lockedhandlers.go, divergence notes. Fixtures: gbcsyntax run `sync_owning_funcs`, fail `sync_owning_funcs`/`sync_owning_funcs_types`; run `http_handlerfunc`, `http_handlerfunc_locked`; translate/fail `http_handlerfunc`. Corpus: httprouter and gorilla/mux have no HandlerFunc error left; next blockers in docs/ecosystem.md (context values, request replacement, receiver-writing `ServeHTTP`, middleware chains, `FileServer` T8).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
