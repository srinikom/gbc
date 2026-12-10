# Progress: M99-os-net-http-slog-coverage

## Current State  (rewritten each session)
T1 done (2026-12-10, lane b): net address values (`IPNet`, masks, `ParseCIDR`, the predicates, text forms, `ParseMAC`, `Flags`, `UDPAddr`/`UnixAddr`, AddrPort conversions, `Resolve{TCP,UDP,IP,Unix}Addr`), with `encoding.TextUnmarshaler.UnmarshalText` now `//gbc:mut`. Ready next: T2 (deps T1), T3, T4, T7, T10, T13. T12's `AddSource` part needs M94 T6 and T17.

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

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0078 accepted, tasks written.

- 2026-12-10 (lane b): T1 done (783ed709). New: stdlib/gosrc/net/{ipnet,mac,addrs}.go; `TestStdDifferentialNetAddrs`, `FuzzNetParse` (60 s, also sanitized), run fixture `net_ipnet_text`. Corpus: pflag and mapstructure have no `net` errors left; both still blocked:reflect-setter (pflag `text.go:24`, M92; tests M98 and M79's DeepEqual; mapstructure `decode_hooks.go:83`, M92/M106). Found, not fixed (translator, separate from T1): `var z *net.UDPAddr` (a library pointer type used only through methods) translates to a zero `net.UDPAddr` value, so `z.String()` prints `:0` where Go prints `<nil>` (user types keep `*T`); `for _, c := range [][2]string{...}` passing `c[1]` to a `ref[string]` parameter fails to translate ("cannot use clone(...) as ref[string]"). Both are worked around in the differential test; both fixed as maintenance 2026-12-10 (progress/maintenance.md).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
