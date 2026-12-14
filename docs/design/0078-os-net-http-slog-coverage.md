# 0078 — Filling out os, net, net/http and log/slog

Status: implemented (M99, 2026-12-11, except decisions 9-13, which M101 owns; accepted under the human's delegation, 2026-12-09). The human decided the
soundness question on 2026-12-09: 3 (C), thread-safe owning closures
`*func(sync, ...)` (the owning form of 0048's borrowing
`func(sync, ...)`) for `http.HandlerFunc` and `HandleFunc`, falling
back to a per-closure lock when the closure is not thread-safe.
Decided under the delegation: 0, the split (decisions 9-13 go to
M101-net-io); 6 (a), two-form slog handlers; 7 (a), `slog.Value` owns
its `any`; 8, `LevelVar` as an `arc` handle; 9 (a), poll-based
deadlines; 10 (a), `getaddrinfo` for hosts and Go's DNS client for
records; 13, `Hijacker` through an `arc` of the connection; the
out-of-scope-by-design list; every "Decided (delegated)" item as
written. Plans: M99-os-net-http-slog-coverage (decisions 1-8, 14, 15)
and M101-net-io (decisions 9-13). Builds
on 0014/0015 (standard library, readers and writers), 0036 (files and
processes), 0037 (log, log/slog), 0039 (cloneable interfaces,
Send/Sync), 0048 (thread-safe function values), 0050 (networking),
0055 (set-once globals), 0064 (out of scope by design), 0066 decision 6
(methods on named function types), 0068 (os/runtime extras), 0069
(net extras; decision 7's lock-guarded closure fields), 0072 decisions
6 and 11 (`uintptr`, `runtime.Caller`).

Items marked **Decided (the human, 2026-12-09)** would make GBC
accept something it rejects today on ownership, aliasing or
concurrency grounds; their options are kept as the record. "Decided (delegated)" items use only forms GBC already
checks (owned values, `ref`/`mut` borrows, `arc`, `mutex`, atomics,
owned Send+Sync interfaces); what the library or translator emits is
checked again by GBC's checkers. Items marked "Decided (delegated,
2026-12-09)" were open design choices taken by the coordinator under
the human's delegation; their options are kept as the record.

## Motivation

docs/stdlib-coverage.md (2026-12-09) shows the largest gaps in packages
GBC already provides: `net` 46/205, `net/http` 73/150, `os` 66/131,
`log/slog` 48/108 (about 360 missing functions and methods). Real
programs reach these more often than the missing packages of M77-M83.

**Where the corpus reaches them** (a scan of the 28 corpus modules'
sources for these packages' missing names, own code and tests; the M96
triage table "Missing standard-library members the corpus reaches"):

| Member | Corpus packages | Status today |
|---|---|---|
| `net.ParseCIDR`, `IPNet` (`Contains`, `String`), `IPMask.String`, `IPv4Mask` | spf13/pflag (code and tests), mitchellh/mapstructure (code and tests) | first blocker elsewhere (M94/M92), these next |
| `net.IP.UnmarshalText` (through `encoding.TextUnmarshaler`) | mapstructure | same |
| `net.Interfaces`, `Interface.HardwareAddr` | google/uuid (`node_net.go`) | behind M98 |
| `http.HandlerFunc` (type and `ServeHTTP`) | julienschmidt/httprouter, gorilla/mux (code and tests) | behind M94 |
| `http.FileSystem`, `http.Dir`, `http.File`, `http.FileServer` | httprouter (`router.go:282`, `296`, `301`) | behind M94 |
| `os.DirFS` | bmatcuk/doublestar (`utils.go:121`, tests) | behind M94 T14 |
| `os.Symlink`, `os.Chmod`, `File.Chdir` | doublestar tests, x/mod tests | tests |
| `os.Pipe` | pflag tests | tests |

M99 owns no corpus package's *first* error (docs/ecosystem.md "M96
re-run"), but these are the next errors of seven packages. Go by
Example's uses of these packages all compile today (its manifest has no
`rejected:` entry for them); its slog example uses only `New`,
`NewJSONHandler`, `Info` and `With`.

Diagnostics today (`gbc check`, built from main 2bb1eb02, scratch
repros):

```
main.go:11:28: error[translate]: cannot translate: http.HandlerFunc is not provided by GBC's package net/http (docs/design/0014-stdlib.md); reached (main)
main.go:6:60: error[translate]: cannot translate: http.FileServer is not provided by GBC's package net/http (...)
main.go:10:13: error[translate]: cannot translate: os.DirFS is not provided by GBC's package os (...)
main.go:9:19: error[translate]: cannot translate: net.ParseCIDR is not provided by GBC's package net (...)
main.go:10:7: error[translate]: cannot translate: slog.SetDefault is not provided by GBC's package log/slog (...)
main.go:12:36: error[translate]: cannot translate: slog.Record is not provided by GBC's package log/slog (...)
main.go:16:57: error[translate]: cannot translate: cannot use x (type h) as type slog.Handler in return statement
main.go:13:6: error[translate]: cannot translate: srv.Shutdown undefined (type arc[http.Server] has no field or method Shutdown)
main.go:10:21: error[translate]: cannot translate: r.PathValue undefined (type mut[http.Request] has no field or method PathValue); Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)
main.go:10:16: error[translate]: cannot translate: net.DialTimeout is not provided by GBC's package net (...)
main.go:9:16: error[translate]: cannot translate: net.LookupHost is not provided by GBC's package net (...)
main.go:9:16: error[translate]: cannot translate: net.ListenPacket is not provided by GBC's package net (...)
```

(The `PathValue` message carries an unrelated hint about pointers into
storage; the task that adds `PathValue` also fixes that hint, which the
translator attaches to any undefined method on a borrowed library type.)

Two notes on today's state that this design corrects in the docs:
docs/limitations.md says an `Attr` cannot be passed among `Info`'s
`...any` arguments from Go source; that works now (`l.Info("hi",
slog.Int("n", 1), "k", "v")` prints Go's line), so the sentence is
removed with a regression fixture. And `http.Flusher` exists as a no-op
(0050 decision 7, 0069 decision 5); nothing here changes that.

## Scope and order

Order inside the plan: corpus members first, then the members modern
Go programs use most (slog's `Handler`/`SetDefault`, the 1.22 mux
patterns, graceful `Shutdown`, deadlines, DNS), then the rest.

**Size.** About 360 members is too much for one plan. Split
(Decision 0 below): **M99** keeps os, the `net` address values and
interfaces, `net/http` handlers, files, mux, server lifecycle and
helpers, and `log/slog` (decisions 1-8, about 210 members, 15 tasks);
**M101-net-io** takes deadlines, dialers, DNS, UDP, Unix
sockets, `net.Pipe`, descriptor hand-off, HTTP timeouts and
`Hijacker`/`ResponseController` (decisions 9-13, about 150 members,
10 draft tasks). Both are written below so the decisions are made once.

**Out of scope by design** (rejected at the use with a reason and an
alternative, 0064's "members of provided packages"; listed in
stdcov's "Out of scope by design"):

* `os.File.SyscallConn`, and `SyscallConn` of every `net` connection and
  listener (`TCPConn`, `TCPListener`, `UDPConn`, `UnixConn`,
  `UnixListener`, `IPConn`): a `syscall.RawConn` hands the raw
  descriptor to a callback that can only use it through system calls GBC
  does not provide (`setsockopt` by number); "use the typed methods
  (SetNoDelay, SetKeepAlive, SetLinger, SetReadBuffer...)".
* `os.Process.WithHandle`: it hands the process's pidfd to a callback
  as a raw number; "use Process.Signal, Kill and Wait".
* `net.UnixConn.ReadMsgUnix`/`WriteMsgUnix`: their out-of-band data is
  how descriptors are passed (`SCM_RIGHTS`); a received descriptor has
  no owner in GBC and `syscall.UnixRights`/`ParseUnixRights` are not
  provided; "send the data over the connection; pass descriptors to a
  child process with os/exec's ExtraFiles".
* `net/http.CloseNotifier`: deprecated in Go since 1.11, and GBC's
  server reads the whole request before the handler runs and does not
  watch the connection while it runs; "use Request.Context".

**Owned by other plans:** `ListenAndServeTLS`, `ServeTLS`,
`Server.ListenAndServeTLS`/`ServeTLS` and `httptest.Server.Certificate`
need `crypto/tls` (M76). `reflect` stays with M92. `testing/slogtest`
(M79) depends on decision 6's `Handler` interface.

**Not provided, no plan** (listed in docs/limitations.md):
`net.IPConn`, `DialIP`, `ListenIP`, `Dialer.DialIP` (raw IP sockets
need `CAP_NET_RAW`, so they cannot be differential-tested in CI; their
`Addr` types are provided).

## Decisions

### 0. Split the plan — Decided (delegated, 2026-12-09)

Split as above: M99 keeps decisions 1-8, 14 and 15; M101-net-io takes
decisions 9-13. M99 has no dependency on M101 except decision 5's
`File` interface (no deadlines); M101 depends on M99 T1 (address
values). `net/rpc`'s `HandleHTTP`/`DialHTTP` (M107, split from M79)
waits on decision 13 (Hijacker, M101 T9).

### 1. `net` address values — Decided (delegated)

Go's `ip.go`, `mac.go`, `parse.go` pieces lowered: `IPNet`, `IPMask`,
`CIDRMask`, `IPv4Mask`, `ParseCIDR`, `IP.Mask`, `IP.DefaultMask`,
the predicates (`IsPrivate`, `IsMulticast`, `IsGlobalUnicast`,
`IsLinkLocalUnicast`/`Multicast`, `IsInterfaceLocalMulticast`),
`IP.MarshalText`/`UnmarshalText`/`AppendText`, `IPMask.Size`/`String`,
`IPNet.Contains`/`Network`/`String`, `HardwareAddr` (`String`),
`ParseMAC`, `ParseError`, `InvalidAddrError`, `Flags.String`,
`TCPAddr.AddrPort`, `TCPAddrFromAddrPort`, and the value types
`UDPAddr` (`Network`, `String`, `AddrPort`, `UDPAddrFromAddrPort`) and
`UnixAddr` (`Network`, `String`) with `ResolveUDPAddr`,
`ResolveUnixAddr`, `ResolveIPAddr` for numeric hosts and `localhost`
(the connections that use them are decision 11). `IP`, `IPMask` and
`HardwareAddr` stay owned byte slices (`[]byte` named types);
`IPNet` owns its two slices. `IP.UnmarshalText` takes a `mut` receiver
(it replaces the slice), so `*net.IP` satisfies
`encoding.TextUnmarshaler` (mapstructure's hook).

```go
_, n, err := net.ParseCIDR("10.0.0.0/8")           // accepted
fmt.Println(n, n.Contains(net.ParseIP("10.1.2.3"))) // 10.0.0.0/8 true
m := net.IPv4Mask(255, 255, 0, 0)
ones, bits := m.Size()                               // 16 32
```

**Implemented (M99 T1, 2026-12-10).** `encoding.TextUnmarshaler`'s
`UnmarshalText` is marked `//gbc:mut` (it took a shared receiver since
M70), so `*net.IP` and other packages' pointer-receiver
`UnmarshalText` implement it; a call through the interface lends it
mutably (default taken under the human's delegation of 2026-12-10,
pending review: the most conservative sound option that meets the
mapstructure-hook acceptance; `BinaryUnmarshaler` is unchanged). The
predicates and `IPNet` methods index their argument instead of taking
sub-slices (the edits are listed in net's package comment).
`Resolve{TCP,UDP,IP}Addr` follow Go's `internetAddrList`/`forResolve`
for numeric hosts and `localhost`; ports are numbers or `http`/`https`
and an `ip:proto` protocol must be a number.

Rejected (as any owned slice): `a := n.IP; b := n.IP` keeps 0001's
"use of moved value" unless the copy is exact and the translator
inserts `clone` (an `IP` is plain bytes: it does, as for `[]byte`
copies Go makes).

### 2. `net.Interfaces` — Decided (delegated)

`Interfaces`, `InterfaceByIndex`, `InterfaceByName`, `Interface.Addrs`,
`Interface.MulticastAddrs`, `InterfaceAddrs` read `getifaddrs(3)`
(libc) through one extern that returns an owned, encoded `[]byte`
(index, flags, MTU, name, hardware address, addresses), as `os`'s
`sysReadDir` does; `MulticastAddrs` reads `/proc/net/igmp` and
`/proc/net/igmp6` as Go does. Go reads netlink; the interfaces, their
order (by index) and addresses are the same. No pointer crosses the
extern. google/uuid's `getHardwareInterface` is the target.

**Implemented (M99 T2, 2026-12-10).** `stdlib/gosrc/net/interface.go`;
the extern `sysInterfaces` (runtime/gbc_std.h) encodes getifaddrs'
link entries (`AF_PACKET`: index, `IFF_*` flags, hardware type, name,
link address) and IPv4/IPv6 entries (label, family, prefix length,
address) in getifaddrs' order, which is Go's netlink order; an address
belongs to the link its label names (`eth0:1` → `eth0`). The MTU is
read from `/sys/class/net/<name>/mtu` (getifaddrs has none). Go's
`newLink` rules hold: an all-zero link address and the IP-shaped
addresses of IP tunnels are dropped. `*Interface` is a box
(`stdBoxed`) since `Addrs`/`MulticastAddrs` take a nil receiver. Not
done: Go's IPv6 zone cache (`zoneCache.update`; GBC resolves no
zones). `TestNoGCDependencies` allows `getifaddrs`, `freeifaddrs`,
`<ifaddrs.h>`, `<netpacket/packet.h>`.

### 3. `http.HandlerFunc` and thread-safe owning closures — **Decided (the human, 2026-12-09): (C)**

**Decided (the human, 2026-12-09): (C) — thread-safe owning closures
`*func(sync, ...)` (the owning form of 0048's borrowing
`func(sync, ...)`) for `HandlerFunc` and `HandleFunc`; a closure that
is not thread-safe falls back to a per-closure lock.** The options
below are kept as the record.

Go:

```go
type HandlerFunc func(ResponseWriter, *Request)
func (f HandlerFunc) ServeHTTP(w ResponseWriter, r *Request) { f(w, r) }

func logging(next http.Handler) http.Handler {          // the middleware idiom
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Println(r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
```

Today: `http.HandlerFunc is not provided`. The obstacle is not the
type: GBC translates methods on named function types (0066 decision 6),
but the receiver is an owning closure, and calling one is an exclusive
use (0004), so `ServeHTTP` would take `mut[F]` and could not implement
`Handler.ServeHTTP`, a shared method (0050 decision 8: one handler
serves every connection at once). `HandleFunc` works around this with
one `mutex` per route (0050 decision 8), which serializes each route's
calls. A `HandlerFunc` built the same way would serialize every request
that passes through a middleware layer, so a server wrapped in one
logging middleware would serve one request at a time.

0048 decision 3 already defines thread-safe function values,
`func(sync, P) R` (Rust's `&(dyn Fn + Sync)`): calls are shared uses,
every capture is thread-safe and never written. Its point e says
"owning closures are not thread-safe in this milestone". Making
`HandlerFunc` concurrent needs exactly that extension: an **owning**
thread-safe closure `*func(sync, P) R` (Rust's `Arc<dyn Fn + Send +
Sync>`), whose environment is moved in and then only read.

Options:

* **(A) No new rule.** `HandlerFunc` is a library struct holding
  `mutex[*func(w mut[ResponseWriter], r mut[Request])]` (as
  `funcHandler` today); the translator rewrites `http.HandlerFunc(f)`
  to its constructor and `h(w, r)` on a `HandlerFunc` to
  `h.ServeHTTP(w, r)`. Sound and available now; every request through a
  `HandlerFunc` layer is serialized (documented; a handler that calls
  back into its own layer deadlocks, as 0050's routes).
* **(B) Thread-safe owning closures.** Allow `*func(sync, P) R`: made
  only from a function literal (or a named function, or a `ref`-receiver
  method value of a thread-safe type) whose captures pass 0048 3d's
  check (none written, `mut`-borrowed, taken or exclusively called;
  every captured place thread-safe; captured funcs themselves
  thread-safe), the captures moved into the environment as for any
  owning closure. Calling it is a shared use; the value is Send and
  Sync; it may be stored in fields, boxes and interfaces like any
  owning closure (unlike the borrowing `func(sync, ...)`, which 0048 3g
  keeps out of fields). `HandlerFunc` is `*func(sync, w
  mut[ResponseWriter], r mut[Request])` with a `ref` receiver
  `ServeHTTP`, so it implements `Handler` and runs concurrently. A
  `HandlerFunc` literal that is not thread-safe (it writes a captured
  counter: a data race in Go) is rejected at the literal with 0048's
  reason ("it assigns n, which the connections would share; guard it
  with a sync.Mutex").
* **(C) (B), with (A) as the fallback.** A thread-safe literal becomes
  the unlocked closure; any other `HandlerFunc` value (a literal that
  writes a capture, a `func` parameter of unknown captures) becomes the
  locked one, as `HandleFunc` routes are today. `HandleFunc` adopts the
  same rule, which settles 0050's unresolved "unlocked `HandleFunc`
  handlers". Accepts the most Go code; the lock remains visible only
  in `-explain` and docs/limitations.md.

Recommendation (taken by the human): **(C)**. The new rule is (B)'s, which is the owning
counterpart of a rule the human already accepted for borrowing closures
(0048 decision 3); (C) adds no rule beyond (B) (the fallback is 0050's
existing lock), keeps every program `HandleFunc` accepts today, and
makes middleware chains concurrent. Under (B) or (C) the same type also
serves decision 8's `HandlerOptions.ReplaceAttr`, `Server.ConnState`
and 0069's `ReverseProxy` hooks, which today take a lock per call.

Ownership invariants for (B)/(C): a `*func(sync, ...)` environment is
written only when it is built (captures moved in) and destroyed once,
by its last owner; calls only read it; every value reachable from it is
Sync, so concurrent calls cannot race; it is Send, so it may move to
the connection goroutines (inside an `arc`, shared by them, as
`Handler` values are today).

Accepted under (B)/(C):

```go
var hits atomic.Int64
h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	hits.Add(1) // atomic: thread-safe, shared use
	next.ServeHTTP(w, r)
})
```

Rejected under (B) (accepted, locked, under (C)):

```go
n := 0
h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	n++ // writes a capture: not thread-safe
})
```

Rejected under every option: a `HandlerFunc` literal that keeps `w` or
`r` past the call (0050's rejected examples), or captures a borrowed
local (an owning closure cannot capture a borrow).

Also in this task (no decision): `StripPrefix`, `MaxBytesHandler`,
`AllowQuerySemicolons`, `ServeMux.Handler`, `TimeoutHandler`.
`TimeoutHandler` runs the inner handler with a context that is
cancelled at the timeout and answers 503 with Go's body if the handler
has not finished, but the answer is sent when the inner handler
returns (the handler borrows the request and response, so GBC waits
for it rather than leaving it running as Go does): a handler that
ignores its context delays the 503 (docs/limitations.md).

**Implemented (M99 T3, 2026-12-10).** Checker: `*func(sync, ...)` is
accepted (internal/types `ownSyncConv`): made from an owning literal
`&func(...) {...}` (recorded in `SyncConvs`; the borrow checker's
`syncOwnEnvWhy` rejects a capture the body writes, takes, mutably
borrows, moves or calls exclusively, and one that is not thread-safe,
with 0048 3d's messages) or a named function; any other `*func` value
is rejected ("its captures are not known here"); it forgets to
`*func(...)`, lends `func(sync, ...)` (a shared `FnBorrow`) and its
calls are shared (`CallValue.Shared`, also through a `ref` of a defined
type). `net/http`: `type HandlerFunc *func(sync, w mut[ResponseWriter],
r mut[Request])` with a `ref` receiver `ServeHTTP`; `HandleFunc` takes
a `HandlerFunc`; `LockedHandlerFunc(f *func(...)) HandlerFunc` (GBC) is
the fallback, a thread-safe literal holding `mutex(f)`.
`handlers_gbc.go`: `StripPrefix`, `MaxBytesHandler`,
`AllowQuerySemicolons`, `TimeoutHandler`, `ErrHandlerTimeout`,
`ServeMux.Handler`. Translator: `http.HandlerFunc` is a library owning
closure type (`stdOwnFnTypes`: literals in its context are `&func`,
calls lend `mut` writer and request); a checker rejection of a handler
as not thread-safe is repaired by wrapping it in
`http.LockedHandlerFunc` (lockedhandlers.go), listed by `-explain` as
`note[divergence]`. Not done: a Go `func` parameter passed on to
`HandleFunc`/`HandlerFunc` keeps Go's modes and does not translate
(docs/limitations.md). Decision (default taken under the human's
delegation of 2026-12-10, pending review): the wrappers lend the same
request with the URL swapped (or the body replaced) for the inner call
instead of a shallow copy, since a GBC `Request` owns its body and
header; `TimeoutHandler` checks its context on each `Write` of the
buffered writer.

### 4. `os` file, environment and process-free members — Decided (delegated)

`File.Readdir`, `File.Readdirnames`, `File.ReadFrom`, `File.WriteTo`,
`File.Chdir`, `File.Chmod`, `File.Chown`, `Pipe`, `Expand`,
`ExpandEnv`, `Clearenv`, `UserCacheDir`, `UserConfigDir`, `SameFile`,
`IsPathSeparator`, `IsTimeout`, `NewSyscallError`,
`SyscallError.Timeout`; `Chmod`, `Chown`, `Lchown`, `Chtimes`, `Link`,
`Symlink`, `Readlink`; `DirFS`, `CopyFS` (with io/fs's `ReadLinkFS`,
`Lstat`, `ReadLink`, which `DirFS` implements in Go 1.25). Each system
call is one narrow extern taking integers and `ref[string]`s and
returning integers or an owned value (0068 decision 1). `Pipe` returns
two owned `*File`s, each owning one descriptor. `ReadFrom`/`WriteTo`
borrow the other stream for the call (an `io.Copy` loop; Go's
`copy_file_range`/`splice` fast paths are not used: same bytes).
`DirFS(dir)` returns an owned `fs.FS` holding a copy of `dir`; its
`Open` returns an owned `fs.File` (an `*os.File`).

**Implemented (M99 T4, 2026-12-10): the first half.**
`stdlib/gosrc/os/filemore.go` and `env.go`; externs `sysPipe`
(`pipe2(O_CLOEXEC)`), `sysFchdir`, `sysFchmod`, `sysFchown`,
`sysClearenv` (under the environment lock); the stat buffer gains
`st_dev`/`st_ino` for `SameFile`. `Pipe`'s ends are named `|0`/`|1`
(Go's) and are not regular files, so their I/O takes the system-call
handoff. A write to a pipe, FIFO or socket other than descriptors 1
and 2 blocks SIGPIPE on the writing thread for the call and takes back
a SIGPIPE the write raised, so a pipe whose reader is gone returns
`EPIPE` as in Go (where SIGPIPE is ignored outside 1 and 2).
`ReadFrom`/`WriteTo` borrow the other stream for an `io.Copy` loop;
`Readdir`/`Readdirnames` share `ReadDir`'s position (`Readdir`
`Lstat`s each entry, skipping vanished ones; both never return nil).
`os.Errno` gains `Timeout` (`EAGAIN`, `ETIMEDOUT`, as `syscall.Errno`'s)
for `IsTimeout` (since the 2026-12-10 maintenance fix `os.Errno` is an
alias of `syscall.Errno`, and `net`'s socket errors are
`*os.SyscallError`s wrapping one, as Go's). `ExpandEnv` passes a literal calling `Getenv` (a
function value would make `Getenv` take an owned string).
`TestNoGCDependencies` allows `fchdir`, `fchmod`, `fchown`, `clearenv`,
`sigaddset`, `sigismember`, `sigprocmask`, `sigtimedwait`.

**Implemented (M99 T5, 2026-12-11): the second half.**
`stdlib/gosrc/os/links.go`; externs `sysChmod`, `sysChown` (`lchown`
when not following), `sysChtimes` (`utimensat`, `UTIME_OMIT` for Go's
zero time), `sysLink` (`link`/`symlink`) and `sysReadlink` (a growing
buffer, as Go's). `DirFS(dir)` is a box holding a copy of `dir`; its
methods check the name with `fs.ValidPath` (and a NUL, Go's
`Localize`) and report the name they were given in a `*PathError`, as
Go's rewritten errors do (`ReadLink` reports the joined path, as Go's).
Default taken under the human's delegation of 2026-12-10 (pending
review): `Open` returns the opened `*File` wrapped in a file with a
lock (`fs.File`'s `Close` and `ReadDirFile`'s `ReadDir` take shared
receivers and `*File`'s change it), which also has `ReadAt` and `Seek`;
a type assertion of it to `*os.File` fails where Go's succeeds
(docs/limitations.md). io/fs gains `StatFS` (used by `fs.Stat`, as
Go's), `ReadLinkFS`, `ReadLink` and `Lstat`. `CopyFS` is Go's (a walk
with `fs.WalkDir`; files created `O_EXCL`, so an existing destination
fails with `ErrExist`). `TestNoGCDependencies` allows `chmod`, `chown`,
`lchown`, `utimensat`, `link`, `symlink`.

```go
r, w, _ := os.Pipe()          // accepted: two owners
w.Write([]byte("x")); w.Close()
fsys := os.DirFS("testdata")  // accepted
data, _ := fs.ReadFile(fsys, "a.txt")
```

### 5. `http` file serving — Decided (delegated)

Go's `fs.go` lowered: `FileSystem`, `File` (with `Readdir` and `Stat`),
`Dir` (and `Dir.Open`), `FS`, `FileServer`, `FileServerFS`,
`ServeFile`, `ServeFileFS`, `ServeContent` (ranges, multipart byte
ranges, `If-Modified-Since`/`If-None-Match`/`If-Range`, directory
listings, `index.html` redirects), `ParseTime`. `ServeContent`'s
`content io.ReadSeeker` is borrowed for the call. Because responses are
buffered (0050 decision 7), a file is read into memory before it is
sent; 0050's 10 MiB limit is for request bodies, so large files work
but cost their size in memory (docs/limitations.md and
docs/performance.md).

### 6. `slog.Handler` as an interface — Decided (delegated, 2026-12-09): (a)

Go: `Handler` is an interface (`Enabled`, `Handle(ctx, Record)`,
`WithAttrs`, `WithGroup`); `*TextHandler` and `*JSONHandler` implement
it; `Logger` holds any `Handler`; users write their own handlers. GBC
today (0037 T10): `Handler[a]` is a struct borrowing the writer, there
is no interface, and custom handlers are rejected (`cannot use x (type
h) as type slog.Handler`).

Proposed shape:

* `Handler` is Go's interface, **shared receivers** for all four
  methods (one handler serves every goroutine that logs, as
  `http.Handler`, 0050 decision 8); a handler with mutable state guards
  it with a mutex. `Handle` takes the `Record` by value (owned).
  `Record` is Go's (`Time`, `Message`, `Level`, `PC`, `NewRecord`,
  `Add`, `AddAttrs`, `Attrs` with a borrowing callback, `NumAttrs`,
  `Clone`, `Source`); its attributes are owned, so Go's "Clone before
  retaining" rule is not needed for safety (a retained `Record` owns its
  attributes) but `Clone` is provided.
* `TextHandler`/`JSONHandler` exist in two forms, chosen by the writer
  argument as 0037 does for `log.New`: **owning** (`*TextHandler`,
  implements `Handler`) when given an owned writer (an `*os.File`, an
  owned `io.Writer`; `os.Stdout`/`os.Stderr`, whose clones are exact
  because GBC never closes the standard files), and **borrowing**
  (`TextHandler[a]`, today's `Handler[a]` renamed) when given `&buf` of
  a local, which the program may read while the logger lives. A derived
  handler (`WithAttrs`, `WithGroup`) shares its writer with its parent,
  as Go's `commonHandler` shares `w` and `mu`: the owning form keeps the
  writer in an `arc[mutex[io.Writer]]`, the borrowing form copies its
  `ref`.
* `Logger[a]` holds either an owned `arc[Handler]` or a borrowing
  built-in handler; `Logger.Handler()` returns the interface for the
  first and is not provided for the second (a borrowing handler is not a
  `Handler` value).
* `MultiHandler`/`NewMultiHandler` (Go 1.26) own their handlers.

**Decided (delegated, 2026-12-09): (a)**, the two-form shape.
Options: **(a)** the two-form shape above (recommended: it keeps every
program that works today and adds Go's interface); **(b)** owning only
(every handler owns its writer; `slog.New(slog.NewTextHandler(&buf,
nil))` followed by reading `buf` becomes "use of moved value", which
breaks the common test idiom that works today); **(c)** keep the
struct and add no interface (custom handlers and M79's slogtest stay
impossible).

Rejected under every option: a custom handler whose `Handle` writes its
receiver without a lock (its method is mutating; `Handler.Handle` is
shared: in Go it races between goroutines); a handler that keeps a
borrow of the context past `Handle`.

**Implemented (M99 T11, 2026-12-11).** `handler_gbc.go`: `Handler` is
Go's interface with shared receivers (`Enabled(ref[context.Context],
Level)`, `Handle(ref[context.Context], Record) error`,
`WithAttrs([]Attr) Handler`, `WithGroup(ref[string]) Handler`);
`Record` owns its attributes (`NewRecord`, `Add`, `AddAttrs` leaving
out empty groups, `Attrs` lending each `Attr` to a borrowing callback,
`NumAttrs`, `Clone`; `PC` is a `uintptr`, set by T12). `*TextHandler`,
`*JSONHandler` and `*MultiHandler` are `//gbc:shared arc` handles; the
text and JSON handlers keep their writer in an `arc[mutex[io.Writer]]`
shared with the handlers `WithAttrs`/`WithGroup` derive, one `Write`
per record under its lock. The translator pins the parameter modes of a
program's `Handler` implementations to the interface's (as for
database/sql/driver), so `Handle` owns its `Record` as Go's. Defaults
taken under the human's delegation of 2026-12-10 (pending review):
(1, accepted by the human 2026-12-11; widening to any borrowed
`io.Writer` is an M108 follow-up) the borrowing form is
`BorrowingHandler[a]`
(`NewBorrowingTextHandler`, `NewBorrowingJSONHandler`; the name
`TextHandler` is the owning handle Go code names as `*slog.TextHandler`),
and it borrows a **`bytes.Buffer`** (`ref[bytes.Buffer, a]`, as
`exec.Lend`, 0072 decision 7l), not any `io.Writer`: one `Logger[a]`
type holds either form (`h arc[Handler]`, or the borrowing handler),
and a struct holding a borrowed interface (`ref[io.Writer, a]`) cannot
be given to another goroutine (0051), so an owning logger could not
either; a borrowed `bytes.Buffer` (behind its mutex) can, and an owning
logger's unused borrowing part points at an empty package-level
buffer. Two logger types (an owning `Logger` and a `BorrowingLogger[a]`)
were tried and not taken: a borrowing logger could then not be passed
to a function taking `*slog.Logger` (`testdata/run/slog_any_composite.go`
does). (2) gbc translate chooses the form: `slog.NewTextHandler(w,
opts)` is the owning form unless the checker rejects `w` as a borrow
("an owned interface value cannot be made from a reference"), then
`NewBorrowingTextHandler`; `slog.New` of a borrowing handler is
`slog.NewBorrowing` (internal/translate/slogforms.go). A borrowing
handler used as a `slog.Handler` value is still rejected ("does not
implement slog.Handler"). (3) `os.Stdout`/`os.Stderr`/`os.Stdin` given
to an owning parameter become `os.CopyStdFile(&*os.Stdout)` (GBC-only:
another handle; GBC never closes the standard files, and `*os.File` has
a destructor so it has no clone), and `io.Discard` becomes
`io.NewDiscard()` (0074 decision 5 (a)'s stateless singletons, now also
as an argument to a library parameter that owns it). (4)
`HandlerOptions` is borrowed by the constructors (`ref[HandlerOptions,
nil]`), so one options value serves several handlers. (5)
`Logger.Handler()` returns a borrow of the handler; for a logger over a
`BorrowingHandler` it panics (one `Logger` type, so "not provided" is a
run-time error there). (6) `MultiHandler.Handle` joins its handlers'
errors with Go's text (one per line) in an error `errors.Is` does not
look into (`errors.Join` is not provided, 0028). (7) gbc translate
treats copies of `slog.Value` and `slog.Attr` as exact (they share what
they hold, as Go's copies do).

### 7. `slog.Value` owning its `any` — Decided (delegated, 2026-12-09): (a)

Go's `Value.Any()` returns the original value; `KindLogValuer` values
are resolved when the record is handled (`Value.Resolve`). GBC today
formats a `KindAny` value when the attribute is made (`%+v`, JSON text),
so a `Value` is plain data but `Any`, `LogValuer`, `Resolve`, `Equal`
on `KindAny`, and custom handlers that inspect values cannot be Go's.

Options: **(a)** `Value` owns an `any` for `KindAny` and
`KindLogValuer` (an owned Send+Sync interface, 0039); `Any()` returns a
borrow of it (`ref[any]`, a method result borrows its receiver), and
`Value`/`Attr` are cloned with 0039's interface clone where Go copies
them (a non-cloneable dynamic type cannot be put in a `Value` that is
copied: rejected at the copy with 0039's diagnostic); handlers format
when they handle, as Go. **(b)** keep eager formatting; `Any()` returns
the formatted string for `KindAny`; `LogValue` runs when the attribute
is made (Go: when handled, and not at all when the level is disabled).

**Decided (delegated, 2026-12-09): (a)**; it is what custom handlers
and slogtest need.
`Value.Equal` compares `KindAny` values with `==` on the interface, as
Go (a non-comparable dynamic type panics in both).

**Implemented (M99 T10, 2026-12-10).** `value_gbc.go`: a `Value` holds
its value as an `arc[any]` (field `p`) beside the scalar fields: for
`KindAny`/`KindLogValuer` the value given to `AnyValue`, for groups the
`[]Attr`, for the other kinds what Go's `Any` returns (so `Any` can
return a borrow for every kind). Defaults taken under the human's
delegation of 2026-12-10 (pending review): (1, accepted by the human
2026-12-11) copies of a `Value` share
the `any` through the arc instead of cloning it with 0039's interface
clone, so any dynamic type, cloneable or not, can be held and copied
(nothing writes through the arc; pointer identity is Go's); the 0039
diagnostic is met where Go code keeps `v.Any()` past `v` (a clone of an
`any`, `testdata/translate/fail/slog_value_any.go`). (2) `AnyValue`,
`Any` and the logging functions' arguments take their values (`args
[]any` in GBC; the translator passes a Go variadic call to a library
function whose GBC parameter is an owned slice as a slice literal), so
`slog.Any(k, x)` followed by a use of `x` needs `//gbc:clone`, as the
`...any` arguments of `Info` did already. (3) `Value.Equal` on
`KindAny` uses an extern with Go's `==` of interfaces (programs using
slog get `==` for comparable structs, as with `sync.Map`); an
uncomparable type panics with Go's message. (4) Resolve's panic value
has no call stack. Level and LevelVar are Go's `level.go`; `*LevelVar`
is `//gbc:shared arc` (decision 8), and an arc handle now implements an
interface whose methods its value declares with shared receivers
(`types.Implements`; the method table dereferences the handle;
default taken under the human's delegation of 2026-12-10; accepted by
the human 2026-12-11), and
prints through its value's `String`/`Error` method, so a `*LevelVar`
is a `Leveler` and prints as Go's. `Leveler` is cloneable (0039), so a
handler keeps its own copy of `HandlerOptions.Level` and reads it per
record. Handlers resolve values when they handle a record (Go's
`handleState.appendAttr`), and the arguments become attributes only for
enabled levels.

### 8. Default logger, options, levels — Decided (delegated)

* `Default`, `SetDefault`, `With` (package level), and the `...Context`
  variants (`DebugContext`, `InfoContext`, `WarnContext`,
  `ErrorContext`, package and `Logger`). The default logger is a
  package-level `mutex` holding an owned `Logger` (interior mutability,
  0013; not a global written after start-up in M98's sense: the
  variable itself is never reassigned). `SetDefault` takes an owning
  logger; a borrowing one is rejected ("a package-level logger cannot
  hold a borrow: give the handler os.Stdout, os.Stderr or a file"). As
  in Go, after `SetDefault` the `log` package's standard logger writes
  through the handler at `LevelInfo` (and `SetLogLoggerLevel` keeps its
  meaning), and `Default()` returns a `Logger` sharing the handler's
  `arc`.
* `LevelVar` is a handle: `new(slog.LevelVar)` makes an `arc` of an
  atomic level, and the translator copies the handle where Go copies the
  pointer (`HandlerOptions{Level: lvl}` and a later `lvl.Set(...)`),
  as it does for other library handles (channels, `flag` variables);
  the cost (one atomic reference count) is documented. `Level` and
  `LevelVar` marshal and unmarshal as Go's (`MarshalJSON`,
  `MarshalText`, `AppendText`, `UnmarshalJSON`, `UnmarshalText`,
  `String`, `Set`).
* `HandlerOptions.ReplaceAttr` is an owning closure field called for
  every attribute from any goroutine: it joins 0069 decision 7's table
  of lock-guarded closure fields (`mutex[*func(...)]`, calls
  serialized) when its literal is not thread-safe, and is a
  thread-safe owning closure when it is (decision 3 (C)).
* `HandlerOptions.AddSource`, `Record.PC`, `Record.Source`, `NewRecord`'s
  `pc`: `PC` is a `uintptr` (0072 decision 6) taken from 0072 decision
  11's per-program call-site table; the logging functions are call-site
  functions (as `log`'s are, 0037), so `Source` gives Go's function,
  file and line of the logging call. Depends on M94 T6 and T17.
* `NewLogLogger` is **not provided**, as `syslog.NewLogger` (0068
  decision 3): GBC's `log.Logger` borrows its writer, so a function
  cannot return one over a writer it makes. Both wait for an owning
  `log.Logger` (an unresolved question below).

**Implemented (M99 T12, 2026-12-11).** `handler_gbc.go`: the text and
JSON handlers follow Go's `commonHandler`/`handleState` (built-in
attributes, preformatted `WithAttrs` attributes, groups opened per
record, the open groups given to `ReplaceAttr`); the default logger is a
package-level `mutex[arc[Handler]]` that starts as GBC's
`defaultHandler` (a `//gbc:shared arc` handle writing through `log`);
`Default()` returns a `Logger` sharing that arc; `SetLogLoggerLevel`
is an atomic. Defaults taken under the human's delegation of
2026-12-10 (pending review): (1) `HandlerOptions.ReplaceAttr` has type
`arc[*func(sync, groups view[string], a Attr) Attr]`, because the
constructors borrow the options (decision 6's default (4)) and keep a
handle of the closure, shared with the handlers `WithAttrs`/`WithGroup`
derive; gbc translate wraps the value a Go program gives the field in
`slog.ShareReplaceAttr(...)`, and a literal that is not thread-safe in
`slog.LockedReplaceAttr(...)` (a fourth `lockedWrappers` entry, listed
by -explain). (2) Sources: gbc translate rewrites each direct call of a
logging function or `*Logger` method to its GBC-only `...At` form
(`InfoAt`, `InfoContextAt`, `LogAt`, `LogAttrsAt`, ... for the package
and `Logger`) with a `slog.Source{Function, File, Line}` argument (the
enclosing function's Go name, the file's absolute path and the line, as
`runtime.Caller(0)`'s sites, 0072 decision 11); the site is registered
in runtime's call-site table when an enabled record is made, which sets
`Record.PC`; `Record.Source` reads it back (`FuncForPC`). Method
values, interface calls, GBC-syntax code and the standard library give
`PC` 0 (no source, as Go's zero PC). (3, accepted by
the human 2026-12-11) `SetDefault[a](l
ref[Logger[a]])` stores a clone of the logger's `arc[Handler]`, which
holds no borrow; since one `Logger` type has both forms (decision 6's
default (1)), the rejection of a borrowing logger is a checker rule
rather than a type: `//gbc:static l: ...` on `SetDefault` makes the
borrow checker reject an argument holding a loan of a local ("cannot
pass a value that borrows buf to slog.SetDefault: a package-level logger
cannot hold a borrow: give the handler os.Stdout, os.Stderr or a
file"), and `SetDefault` panics on a borrowing logger it receives
through a parameter (whose loans the caller holds). Nothing that could
dangle is ever stored. (4) The bridge from `log`: the GBC-only
`log.Sink` interface (`WriteLog(view[byte]) error`, shared receiver),
`log.SetSink` and `log.OutputSite`; after `SetDefault` (unless the new
handler is a default handler, as Go) the standard logger's entries go to
a `handlerWriter` sink, called without `log`'s lock held, as records at
`SetLogLoggerLevel`'s level, and `log`'s flags become 0. Their `PC` is 0
(`log`'s call sites carry no function name), where Go captures one when
`log`'s flags had `Lshortfile` or `Llongfile`. The default handler gives
`log` its record's site (`file.go:line` from the `PC`).

### 9. Deadlines without a network poller — Decided (delegated, 2026-12-09): (a) (M101)

0050 left deadlines to "an epoll poller, a later plan". Options:
**(a)** poll-based deadlines on the existing blocking design: an
operation on a descriptor with a deadline calls `poll(2)` with the
remaining time (in the system-call handoff, 0036 decision 4) and then a
non-blocking `recv`/`send`/`accept`/`read` (`MSG_DONTWAIT`, or
`O_NONBLOCK` set on that descriptor only while it has a deadline),
looping on `EAGAIN`; a deadline moved earlier, or a `Close`, wakes a
blocked operation through the descriptor's wake `eventfd` (created when
a deadline is first set) polled alongside it; timeouts return
`os.ErrDeadlineExceeded` inside `*OpError` with `Timeout() == true`.
`connect` with a timeout is non-blocking plus `poll` for writability.
**(b)** the epoll poller first (a goroutine waiting on a socket holds no
thread), then deadlines on it. **Decided (delegated, 2026-12-09): (a)** now (sound,
self-contained, a thread per blocked connection as today), with (b)
left as 0050's unresolved question; (a)'s per-descriptor state moves
into the poller later without API change.

Members (M101): `Conn.SetDeadline`/`SetReadDeadline`/
`SetWriteDeadline` (the `net.Conn` interface gains them, as Go's has),
`TCPListener.SetDeadline`, `UnixListener.SetDeadline`, `PacketConn`'s,
`os.File` deadlines (pipes and terminals; a regular file returns
`os.ErrNoDeadline`, as Go), `DialTimeout`, `Dialer` (`Dial`,
`DialContext`, `DialTCP`, `DialUDP`, `DialUnix`; `Timeout`, `Deadline`,
`LocalAddr`, `KeepAlive`, `KeepAliveConfig`), `ListenConfig.Listen`,
`TCPConn` options (`SetKeepAlive`, `SetKeepAlivePeriod`,
`SetKeepAliveConfig`, `SetLinger`, `SetNoDelay`, `CloseRead`,
`CloseWrite`, `ReadFrom`, `WriteTo`), `MultipathTCP` members (Decided
(delegated): plain TCP, `MultipathTCP()` false, which is what Go
reports on a kernel without MPTCP). A context passed to `DialContext`
is honoured through its deadline and `Done` (the wake descriptor).

### 10. DNS — Decided (delegated, 2026-12-09): (a) (M101)

GBC resolves only numeric hosts and `localhost` (0050 decision 2), so
`http.Get("http://example.com/")` fails. Options: **(a)**
`getaddrinfo`/`getnameinfo` (libc; blocking, in the handoff) for
`LookupHost`, `LookupIP`, `LookupPort`, `LookupAddr`, `LookupCNAME`
(`AI_CANONNAME`), the `Resolver` methods and every `Dial`/`Listen`/
`Resolve*` with a host name; Go's pure-Go DNS client (`dnsclient_unix.go`
and the vendored `dnsmessage`, lowered) for `LookupMX`, `LookupNS`,
`LookupSRV`, `LookupTXT`, after UDP and deadlines; **(b)** Go's pure-Go
resolver for everything (Go's default on Linux; exact Go behaviour, but
the largest task, and nothing resolves until UDP and deadlines exist).
**Decided (delegated, 2026-12-09): (a)** (Go itself mixes the two in cgo builds); a
context does not interrupt a `getaddrinfo` call already running (Go's
cgo resolver has the same limit); `Resolver.PreferGo` and `Dial` fields
are accepted and select the pure-Go client for the record lookups only.
`DNSError.Unwrap`, `IsNotFound` and `DNSConfigError` as Go.

### 11. UDP, Unix sockets, `net.Pipe`, `Buffers` — Decided (delegated; M101)

`UDPConn`, `UnixConn`, `UnixListener` follow 0050 decision 4 (an owned
descriptor, shared-receiver methods, `Close` shuts down and the
destructor closes, Send and Sync). `PacketConn` is Go's interface;
`ReadFrom` returns an owned `Addr`. `ListenUDP`, `DialUDP`,
`ListenPacket`, `ListenMulticastUDP`, `ListenConfig.ListenPacket`,
`ReadFromUDP(AddrPort)`, `WriteToUDP(AddrPort)`, `ReadMsgUDP`/
`WriteMsgUDP` (out-of-band bytes copied in and out; no descriptors);
`ListenUnix`, `DialUnix`, `ListenUnixgram`, `AcceptUnix`,
`SetUnlinkOnClose` (the listener removes its socket file on `Close`, as
Go). `log/syslog` gains `udp` (0068 decision 3). `net.Pipe` is Go's
`pipe.go`: two owned ends sharing an `arc` of their state (channels and
a mutex, deadlines as decision 9); `Buffers` is `[][]byte` with
`WriteTo` (`writev` on a socket, a loop otherwise) and `Read` (which
consumes the slices, as Go's).

### 12. Descriptor hand-off — Decided (delegated; M101)

`FileConn`, `FileListener`, `FilePacketConn`, `TCPListener.File`,
`UnixListener.File` (and the connections' `File`) duplicate the
descriptor (`dup`, close-on-exec), exactly as Go does: the new value
owns the copy, the original keeps its own, and closing one does not
close the other. This is how systemd socket activation is written in Go
(`net.FileListener(os.NewFile(3, "..."))`); `os.NewFile` already makes
the `*File` own the inherited descriptor.

### 13. `Hijacker`, `ResponseController`, `ClientConn` — Decided (delegated, 2026-12-09): provide `Hijacker` (M101)

Go's `Hijack()` gives the handler the connection (`net.Conn`) and a
`*bufio.ReadWriter` holding bytes already read; the server forgets the
connection. GBC's connection goroutine owns the connection (shared
with `Close`'s tracking through an `arc[net.Conn]`, 0050 T3) and lends
the response writer `mut` for the call. Proposed: `Hijack` (through a
type assertion of the borrowed `ResponseWriter` to `Hijacker`, a `mut`
method) untracks the connection and returns an owned `net.Conn` that
holds the `arc` (a small library type delegating to it; the connection
goroutine drops its own clone when the handler returns and does not
touch the connection again), and a `bufio.ReadWriter` whose reader owns
any pipelined bytes the server had read and reads on from another clone
of the connection handle; later `ResponseWriter` calls return
`ErrHijacked`. No new rule (owned values, `arc`, shared methods).
Option (b): not provide `Hijacker` (WebSocket libraries and
`net/rpc.HandleHTTP` stay impossible). **Decided (delegated,
2026-12-09): the proposal.**
`ResponseController` (`Flush`, `Hijack`, `SetReadDeadline`,
`SetWriteDeadline`, `EnableFullDuplex`) is a borrowing struct over the
`ResponseWriter` (`NewResponseController(w)`), its deadline methods
after decision 9; `Flush` stays 0050's no-op. `Transport.NewClientConn`
and `ClientConn` (Go 1.26): one persistent HTTP/1.1 connection, requests
sent one at a time (`Reserve`/`Release` count them), owned by the
`ClientConn`.

### 14. Server lifecycle and the 1.22 mux — Decided (delegated)

* `Server.Shutdown(ctx)`: closes the listeners, marks the server
  shutting down, wakes connections idle between requests (`shutdown`
  of the read side, as `Close` does) and waits for active ones to
  finish their request, or until `ctx` is done (then returns
  `ctx.Err()`, as Go; the remaining connections are closed). Calls the
  functions registered with `RegisterOnShutdown`, each on its own
  goroutine (Go's `go f()`): they are owning closures, so Send, moved
  out of the server's list and called once. `SetKeepAlivesEnabled`,
  `ConnState` (with `String`) and the `Server.ConnState` hook (a
  thread-safe owning closure, or a lock-guarded closure field (0069
  decision 7) when its literal is not thread-safe: decision 3 (C)), `Protocols` (a value type; HTTP/2 is accepted and not
  served, as `http2` is not provided), `Pusher` (the interface only:
  GBC's HTTP/1 writer does not implement it, as Go's does not).
* Go 1.22 patterns (`pattern.go`, `routing_tree.go`,
  `routing_index.go` lowered): methods, hosts, `{name}`, `{name...}`,
  `{$}`, Go's precedence and conflict panics, 405 with `Allow`, path
  cleaning redirects; `Request.PathValue`/`SetPathValue` (the request
  owns its matches). `GODEBUG=httpmuxgo121` is not read.

**Implemented (M99 T7, 2026-12-10): the mux.** `pattern.go` is Go's
(parsing, `conflictsWith`, `describeConflict`, `commonPath`,
`differencePath`), with errors as strings. Default taken under the
human's delegation of 2026-12-10 (pending review): `routing_tree.go`
and `routing_index.go` are not lowered; the mux keeps its routes in a
list behind its read-write lock and checks conflicts against every
route (Go's index only narrows the candidates), and `matchPath` ranks
each pattern's match as the tree's depth-first search orders it (per
segment a literal, then `{name}` — with an empty literal segment, which
Go's tree stores in the same child —, then `{name...}`), after Go's
host and method order (the request's host before none, the method
before GET for HEAD before none), so the mux picks the pattern Go's
tree finds (`TestStdDifferentialHTTPMux` over Go's tables,
`FuzzHTTPMuxPattern`). Cost: linear in the routes per request
(docs/performance.md is unaffected: no benchmark covers the mux).
Conflict panics name "registered at unknown location". `Request`
gains `Pattern` and keeps the wildcard names, values and
`SetPathValue`'s other values (copied by `WithContext`/`Clone`). The
translator no longer adds the lifetime hint ("Go pointers into a
value's storage ...") to an undefined field or method of a borrowed
value.

**Implemented (M99 T8, 2026-12-11): the server lifecycle** (details in
0050's M99 T8 amendment). `Shutdown` polls as Go's, closes the idle
connections and waits for the active ones; when its context is done it
returns `ctx.Err()` and closes the rest. `RegisterOnShutdown(f
*func())`: each function moves out of the server and runs once on its
own goroutine. `Server.ConnState *func(sync, c ref[net.Conn], state
ConnState)`; a Go hook literal that changes what it captures becomes
`http.LockedConnState(&func...)` (the translator's locked fallback is
now a table, `lockedWrappers`, shared with `LockedHandlerFunc`).
`SetKeepAlivesEnabled`, `ConnState.String`, `Protocols`, `PushOptions`
and `Pusher` (`lifecycle.go`, Go's). Defaults taken under the human's
delegation of 2026-12-10 (pending review): the hook borrows the
connection (`ref[net.Conn]`) and is called outside the server's lock;
`Shutdown` borrows its context; a function literal given for a library
struct's closure field, in a composite literal or an assignment, takes
the field's parameter modes as one passed to a library parameter does
(callbacks.go). None loosens a rule: the hook's thread safety is
decision 3 (C)'s check, and the lock is its fallback.

**Implemented (M99 T9, 2026-12-11): request, client and proxy
helpers** (details in 0050's M99 T9 amendment). `Request.BasicAuth`,
`SetBasicAuth`, `WriteProxy`; `Header.Write`, `WriteSubset` (invalid
field names dropped, as Go's, also by the server and client writers);
`Response.Location` (resolved against a copy of the sent request's URL,
`net/url` gains `URL.Parse` and `ResolveReference` for it);
`NewRequestWithContext`, `PostForm`, `Client.PostForm`; the pool no-ops
`Client.CloseIdleConnections`, `Transport.CloseIdleConnections`,
`CancelRequest`; `Transport.Proxy` (http:// proxies), `Clone`,
`RegisterProtocol` and `ErrSkipAltProtocol`; `ProxyFromEnvironment`
(golang.org/x/net/http/httpproxy, lowered; the environment read once),
`ProxyURL`; `NewFileTransport`, `NewFileTransportFS`;
`CrossOriginProtection` (Go's csrf.go). Defaults taken under the
human's delegation of 2026-12-10 (pending review): `Transport.Proxy`
is a thread-safe owning closure `*func(sync, req ref[Request])
(*url.URL, error)` with decision 3 (C)'s lock fallback
(`http.LockedProxy`, a third `lockedWrappers` entry); `Transport.Clone`
and `RegisterProtocol` borrow the transport exclusively (Clone puts the
Proxy closure behind an `arc` shared by both transports, since a closure
cannot be copied; registered protocols are `arc[RoundTripper]`s);
`*CrossOriginProtection` is a `//gbc:shared arc` handle (as
`LevelVar`) whose trusted origins and deny handler sit behind locks and
whose bypass patterns are a `ServeMux`; the deny handler is an
`arc[Handler]` cloned out of its lock before it runs; a file
transport runs its handler on the caller's goroutine and returns the
whole body; `ProtocolError.Is` reports false (GBC declares neither
`ErrNotSupported` nor `errors.ErrUnsupported`); the environment's
proxy is cached in a package-level `mutex`. None loosens a rule.

### 15. `os.Process` and `os.Root` — Decided (delegated)

* `FindProcess` (never fails on Unix, as Go), `StartProcess`
  (`ProcAttr.Files` borrowed for the call and duplicated into the
  child; `Sys` must be nil: `syscall.SysProcAttr` is not provided),
  `Process.Wait` (reaps once; a second `Wait` returns Go's error),
  `Release`, `ProcessState.Sys`/`SysUsage` (as `any` holding
  `syscall.WaitStatus` and `*syscall.Rusage`, which `syscall` gains),
  `SystemTime`, `UserTime`. A `Process` keeps its state behind a mutex,
  so `Signal` and `Wait` take a shared receiver (a goroutine may wait
  while another signals, as in Go); after `Wait` reaps the child,
  `Signal` returns `os: process already finished` (no reused pid is
  signalled).
* `OpenRoot`, `OpenInRoot`, `Root` and its 23 methods: Go's
  `root_unix.go`/`root_openat.go` lowered over narrow `*at` externs
  (`openat` with `O_NOFOLLOW`, `fstatat`, `mkdirat`, `unlinkat`,
  `renameat`, `linkat`, `symlinkat`, `readlinkat`, `fchmodat`,
  `fchownat`, `utimensat`), so names that escape the root through `..`
  or symbolic links fail as in Go. A `Root` owns its directory
  descriptor behind an `arc` of its state: `Root.FS()` returns an owned
  `fs.FS` sharing that `arc`, and `Close` (through a shared receiver, as
  0050 decision 4) makes both fail afterwards, as Go's; the descriptor
  is released when the last of them is destroyed.

**Implemented (M99 T13, 2026-12-11): processes.** `stdlib/gosrc/os/
proc.go`: a `Process` is `{Pid int; s *procState}` with `procState` a
`//gbc:shared arc` type holding the status (running, done, released)
behind a mutex, so copies of a `*Process` (the translator clones them
where Go copies the pointer; `*os.Process` and `*os.ProcAttr` are boxes,
`stdBoxed`) share it. `Wait` blocks in `waitid(P_PID, WEXITED|WNOWAIT)`
without the lock, then reaps with `wait4(WNOHANG)` under it and marks the
process done; `Signal` and `Kill` send under the same lock, so no
signal reaches a reaped (possibly reused) pid. Errors are Go's pidfd
path's: a second `Wait` is `wait: no child processes`, `Wait` of a
process that is not a child `waitid: no child processes`, after
`Release` `invalid argument` and `os: process already released`.
`FindProcess` returns a done process when `kill(pid, 0)` reports
`ESRCH` (Go: `pidfd_open`). `StartProcess` is `posix_spawn` (extern
`sysSpawn`: each given descriptor is duplicated above the highest
target first, so no `dup2` clobbers another's source; descriptors 0-2
not given are closed, as Go's `forkExec`); `ProcessState` holds a
`syscall.WaitStatus` and a `syscall.Rusage` (both new in `syscall`, with
`Timeval`); os/exec's `Cmd` now waits through its `Process`. Externs:
`sysKill`, `sysWaitable`, `sysWait4`, `sysSpawn`, `sysDup`.
Defaults taken under the human's delegation of 2026-12-10 (pending
review): `StartProcess` owns its `*ProcAttr` (the files of `Files` are
closed when it returns; refs cannot be slice elements, so "borrowed
for the call" is not expressible), and the translator writes a file of
a `Files` literal that the program uses again as `os.DupFile(&*w)` (a
GBC-only duplicate: the child receives the same open file; the parent's
`w` stays open until the program closes it, as in Go); processes are
pid-based (no pidfd). `Process.WithHandle` is rejected by design at
the use (`internal/stdscope`, member `Process.WithHandle`; the checker
now looks up methods of standard-library types there too).

**Implemented (M99 T14, 2026-12-11): roots.** `stdlib/gosrc/os/root.go`
adapts Go's `root.go`, `root_openat.go`, `root_unix.go` and
`removeall_at.go`: `doInRoot`'s walk is Go's (".." restarts from the
root, a symbolic link is re-split with its prefix and suffix, at most 8
links and 255 steps), but the per-operation closures and the
`errSymlink` error type become a `rootOp` value and a separate "link to
follow" result (the translator does not lower closures stored in a
loop's state nor type switches that write their binding). A `*Root` is
a `//gbc:shared arc` handle holding another arc, `rootState` (name,
the descriptor in a `rootDir` whose destructor closes it, a
mutex-guarded closed flag); `FS()` returns a `rootFS` holding a new
`Root` handle on the same state, so `Close` through either makes both
fail and the descriptor lives until the last handle is gone (no
operation sees a reused descriptor). Externs (each `*at` call relative
to a borrowed descriptor, final links never followed): `sysOpenat`,
`sysFstatat`, `sysMkdirat`, `sysUnlinkat`, `sysRenameat` (also
`linkat`), `sysSymlinkat`, `sysReadlinkat`, `sysFchmodat`,
`sysFchownat`, `sysUtimensat`.

## Ownership invariants

* Every descriptor (file, pipe end, socket, root directory, duplicate)
  has one owner, or one `arc` of state that owns it, and is closed
  exactly once, by its destructor; `Close` only marks it closed (and
  shuts sockets down), so no borrow sees a reused descriptor number.
* Handlers (`http.Handler`, `slog.Handler`) are shared by every
  goroutine that uses them: their methods take shared receivers; their
  mutable state is behind a mutex or atomic; closures called from them
  are thread-safe or behind a lock (decision 3 (C)).
* No value handed out across calls borrows a connection, request or
  writer it does not own, except the explicitly borrowing structs
  (`TextHandler[a]`, `JSONHandler[a]`, `ResponseController[a]`), whose
  lifetimes the checker tracks.
* No extern returns a pointer into C or runtime memory; results are
  integers or owned values copied out.

## Compatibility impact

New members only, except: `slog.Handler` changes from a struct to an
interface (decision 6; GBC-syntax code naming `slog.Handler[a]` uses
`slog.TextHandler[a]`, and Go input is unaffected since Go's
`Handler` was already an interface); the `net.Conn` interface gains the
deadline methods (M101; a user type implementing Go's
`net.Conn` already has them). Divergences from Go, each in
docs/limitations.md and `-explain` where a translation is involved:
serialized `HandlerFunc`/`HandleFunc` calls where the closure is not
thread-safe (decision 3 (C)); `TimeoutHandler` answers when the
handler returns; files are served from memory; `ReadFrom`/`WriteTo`
without `splice`; `NewLogLogger` and `syslog.NewLogger` absent; poll
based deadlines (a thread per blocked connection); `getaddrinfo` not
interrupted by a context; no raw IP sockets; MPTCP falls back to TCP;
the out-of-scope-by-design members above.

## Tests

Differential tests against Go for every task (`internal/driver`,
`stdlib_godiff_*_test.go`), servers on loopback with addresses over
channels; fuzz targets for `ParseCIDR`/`ParseMAC` and the 1.22 pattern
parser against Go; compile-pass and compile-fail fixtures for every
ownership-facing rule (decision 3's literals, a mutating custom
`slog.Handler`, `SetDefault` of a borrowing logger, a `Pipe` end used
after it moved, a hijacked connection used through the writer); gocompat
run fixtures (output equal to `go run`); `make sanitize`, and `make tsan`
for servers, handlers, `Shutdown`, `Pipe`, `LevelVar` and deadlines;
corpus re-runs (pflag, mapstructure, uuid, httprouter, gorilla/mux,
doublestar, x/mod) recording each package's next blocker; `make stdcov`.

## Unresolved questions

* An owning `log.Logger` (for `slog.NewLogLogger`, `syslog.NewLogger`,
  `log.SetOutput` of the standard logger).
* Streaming responses (`Flusher` that writes; chunked output past 2 KiB)
  and streaming request bodies (0050).
* The epoll poller (0050), which decision 9's state would move into.
* Raw IP sockets, if a test environment with `CAP_NET_RAW` exists.
