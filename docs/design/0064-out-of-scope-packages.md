# 0064 — Packages GBC will not provide

Status: implemented (M85, 2026-12-05; accepted under the human's delegation the same day). Plan:
M85-out-of-scope-packages. Builds on 0014 (standard library), 0012
(`rc`/`weak`), 0040 (Go-source mode, `//gbc:weak`), M67 (the internal
crypto switches, `crypto/internal/fips140`).

## Motivation

Some of Go's public packages talk to Go's garbage collector, scheduler
or toolchain, or exist to hand out unchecked pointers. A GBC program
that imports one gets today the generic loader message
`cannot find package "weak": it is neither in module m nor a GBC
standard-library package`, which reads as "not written yet". Users (and
the coverage report) cannot tell "missing" from "will never exist", and
the message names no alternative. This design decides each package once:
**rejected** with a diagnostic that says why and what to use instead,
**stubbed** where a stub has exactly Go's meaning for a program without
a tracing GC, or given a **GBC equivalent** that already exists.

## Decisions

1. **One table.** The packages and members that are out of scope by
   design are listed in one table, `internal/stdscope`, read by the
   loader (package imports), the checker (members of packages GBC
   provides) and `scripts/stdcov` (the coverage report). A package in
   the table is never "missing".

2. **Rejected packages.** Importing one (also as `_`, also from a
   `_test.go` file or a dependency) is an `error[unsupported]` at the
   import path:

   `package "P" is not provided by GBC by design: WHY; ALTERNATIVE (docs/design/0064-out-of-scope-packages.md)`

   For Go input it is prefixed `cannot translate:` like every loader
   message. The import is rejected even when no member is used: a
   blank import of `net/http/pprof` or `runtime/cgo` exists for its
   side effects, and silently dropping them would change the program.

   | package | WHY | ALTERNATIVE |
   |---|---|---|
   | `runtime/cgo` | GBC programs do not call C through cgo (they link only libc and pthreads) | there is no cgo: C is reached only through the standard library's externs |
   | `runtime/race` | Go's race detector instruments Go's runtime, and GBC's ownership rules reject data races in safe code | build with gbc build -tsan to run the program under ThreadSanitizer |
   | `runtime/coverage` | its counters are written by Go's toolchain (go build -cover), which GBC does not use | measure coverage of the Go source with go test -cover |
   | `runtime/pprof` | it samples Go's runtime (goroutine stacks, the garbage-collected heap) | profile the native executable with perf or another native profiler |
   | `runtime/trace` | it records the events of Go's runtime and scheduler | trace the native executable with perf or another native tracer |
   | `net/http/pprof` | it serves runtime/pprof's profiles, which GBC does not provide | profile the native executable with perf or another native profiler |
   | `plugin` | it loads Go code built with -buildmode=plugin at run time, and GBC compiles the whole program ahead of time | link the code into the program |
   | `unique` | unique.Make interns values in a table that Go's garbage collector prunes, and GBC has no tracing GC | compare the values themselves, or intern them in a map the program owns |
   | `weak` | weak.Pointer observes Go's garbage collector, and GBC has no tracing GC | mark back pointers //gbc:weak (a weak reference to an rc-shared value, docs/directives.md) |
   | `testing/synctest` | it needs Go's runtime support for goroutine bubbles and a fake clock, and GBC's scheduler has neither | test with real time, channels and sync.WaitGroup |

   Example (accepted by Go, rejected by GBC):

   ```go
   import "unique"

   func main() { h := unique.Make("x"); fmt.Println(h.Value()) }
   ```

   `main.go:3:8: error[translate]: cannot translate: package "unique" is not provided by GBC by design: unique.Make interns values ... (docs/design/0064-out-of-scope-packages.md)`

   `unsafe` and `C` keep their existing diagnostics (`package unsafe is
   not supported: GBC has no unchecked pointer operations in safe code`,
   `cgo is not supported`); they are listed in the table for the
   coverage report only.

3. **Rejected members.** Members of a package GBC provides that will
   never exist get the same shape at the selector, replacing
   `X.F is not provided by GBC's package P`:

   | member | WHY; ALTERNATIVE |
   |---|---|
   | `runtime.SetFinalizer` | GBC frees a value when its owner goes away, with no garbage collector to run finalizers; put the cleanup in a method (Close) and defer it |
   | `runtime.AddCleanup` | same as SetFinalizer |
   | `runtime.KeepAlive` | a value lives until its owner's scope ends, so there is nothing to keep alive; delete the call |

   `runtime.KeepAlive` is not stubbed: its parameter is `any`, and
   passing a value to it would move it into an interface, changing
   ownership where Go's call is a no-op.

4. **Stubs** (exactly Go's meaning in a program without a tracing GC;
   Go's source shape, lowered as usual):

   * `runtime.GC()`: returns at once. Go runs a collection and blocks
     until it finishes; GBC has nothing to collect (memory is freed when
     its owner goes away), and finalizers and weak pointers, the only
     ways to observe a collection, are rejected (decisions 2 and 3).
   * `runtime/debug.FreeOSMemory()`: returns at once (GBC returns memory
     to the C allocator when it is freed; whether the allocator returns
     it to the OS is libc's policy).
   * `runtime/debug.SetGCPercent(p) int`: ignores `p` and returns -1,
     Go's value for "collection disabled": GBC never collects. Go
     returns the previous setting (100 by default). A program that saves
     and restores the setting behaves the same; one that prints it does
     not (docs/limitations.md). The rest of `runtime/debug` (`Stack`,
     `ReadBuildInfo`, `SetMemoryLimit`, ...) is not provided yet; it is
     "missing", not out of scope.
   * `crypto/fips140` (all four functions, matching M67's
     `crypto/internal/fips140`, which is always off): `Enabled()` and
     `Enforced()` are false, `Version()` is `"latest"` (Go's value when
     no frozen module is selected), `WithoutEnforcement(f)` calls `f`.
     `GODEBUG=fips140=on|only|debug` panics at start-up (M67).

5. **Equivalents.** The only one is `weak`'s: `//gbc:weak` back
   pointers (0040) over `rc` (0012) already cover the use the
   `weak` package mostly serves in Go (caches and back pointers that do
   not keep their target alive). `unique` could get an equivalent later
   (a `Handle[T]` holding a copy whose `==` compares values: the same
   observable equality without interning); that is a new generic
   library type with its own design, so `unique` stays rejected until
   a plan asks for it.

6. **Coverage report.** `scripts/stdcov` lists the rejected packages in
   their own section ("Out of scope by design", with the reason) and
   leaves them out of "Not provided". Stubbed packages are measured as
   lowered packages.

## Ownership invariants

No stub hands out a pointer, aliases a value or bypasses a borrow:
every stub takes no argument or a scalar (or, for
`WithoutEnforcement`, an owned `func()` it calls once) and returns a
scalar or an owned string. Nothing here weakens a rejection: packages
that would need unchecked pointers (`unsafe`, `weak`, `unique`'s
internals, `runtime/cgo`) stay rejected.

## Rejected alternatives

* **Accept the import and reject only the uses.** A blank import
  (`_ "net/http/pprof"`) has effects without uses; accepting it would
  silently drop them.
* **No-op `runtime/pprof.StartCPUProfile`, `trace.Start`.** They
  promise a file a tool reads later; a no-op would hand the user an
  empty or missing profile without saying why.
* **`unique.Make` as the identity function on a wrapper.** Possible
  (decision 5) but a new library type, not a stub.
* **`weak.Pointer` over `rc`'s weak count.** `weak.Make(p)` takes a
  plain `*T`, which in GBC is an owning box, not an rc-shared value;
  making it weak would need a sound design for which owners count. Not
  without the human (AGENTS.md: soundness).

## Compatibility impact

Programs that imported these packages were already rejected; only the
message changes (and `runtime.GC`, `debug.FreeOSMemory`,
`debug.SetGCPercent`, `crypto/fips140` now compile). No GBC-syntax
change.

## Unresolved questions

* `runtime/debug`'s other members (`Stack`, `PrintStack`,
  `ReadBuildInfo`, `SetMemoryLimit`, `SetMaxStack`) and
  `runtime.ReadMemStats`: candidates for a later plan, not decided here.
* A real `unique` equivalent (decision 5).

## Amendment (2026-12-06, delegated): runtime/debug (M84)

docs/design/0068-os-runtime-extras.md decision 5 decides the
`runtime/debug` members this document left open (Unresolved
questions): `Stack`, `PrintStack`, `ReadBuildInfo`, `ParseBuildInfo`,
`SetMaxStack`, `SetMaxThreads`, `SetMemoryLimit`, `SetTraceback` and
`ReadGCStats` are provided (with GBC's meaning), `FreeOSMemory` now
calls `malloc_trim`, and four members join decision 3's table, with
the same message shape:

| member | WHY; ALTERNATIVE |
|---|---|
| `runtime/debug.CrashOptions` | it configures SetCrashOutput, which GBC does not provide; redirect the program's standard error |
| `runtime/debug.SetCrashOutput` | it sends Go's crash reports with every goroutine's stack, and a GBC program prints only the panic value; redirect the program's standard error |
| `runtime/debug.SetPanicOnFault` | it turns memory faults into recoverable panics, and GBC's safe code has none to recover; delete the call |
| `runtime/debug.WriteHeapDump` | it writes the heap of Go's garbage collector in a format Go's tools read; inspect the native executable with a debugger or heap profiler |

Fail fixture: `testdata/fail/out_of_scope_debug.go`.

## Amendment (2026-12-11, M99 T13/T15): os, net and net/http members

docs/design/0078-os-net-http-slog-coverage.md ("Out of scope by
design") adds these members to decision 3's table. The checker looks up
`Type.Method` of standard-library types too (M99 T13), so a method is
reported at its use:

| member | WHY; ALTERNATIVE |
|--------|------------------|
| `os.File.SyscallConn` | it hands the raw descriptor to a callback (a syscall.RawConn) that could only use it through system calls GBC does not provide; use the File methods (Chmod, Chown, Truncate, Sync, Seek, Stat) |
| `net.TCPConn.SyscallConn`, `TCPListener`, `UDPConn`, `UnixConn`, `UnixListener`, `IPConn` | the same reason; use the typed methods (SetNoDelay, SetKeepAlive, SetLinger, SetReadBuffer, SetWriteBuffer) |
| `net.UnixConn.ReadMsgUnix`, `WriteMsgUnix` | their out-of-band data is how descriptors are passed (SCM_RIGHTS), and a received descriptor would have no owner in GBC (syscall.UnixRights and ParseUnixRights are not provided); send the data over the connection; pass descriptors to a child process with os/exec's ExtraFiles |
| `net/http.CloseNotifier` | it is deprecated in Go since 1.11, and GBC's server reads the whole request before the handler runs and does not watch the connection while it runs; use Request.Context |
| `os.Process.WithHandle` | it hands the process's pidfd to a callback as a raw number, which GBC's safe code has no system calls to use; use Process.Signal, Kill and Wait |

Fail fixtures: `testdata/fail/out_of_scope_syscall_conn.go`,
`out_of_scope_close_notifier.go`, `out_of_scope_process_handle.go`.
`UDPConn`, `UnixConn`, `UnixListener` and `IPConn` are not provided yet
(M101-net-io; raw IP sockets have no plan), so a use of their members
reports the type as missing until then; their entries are checked by
`TestNetMembers` (internal/stdscope).
