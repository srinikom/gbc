# 0068 — Users, syslog, embedded time zones, runtime/debug and runtime/metrics

Status: accepted (delegated by the human, 2026-12-06). Plan:
M84-os-runtime-extras. Builds on 0014 (standard library, externs),
0036 (files and processes, `syscall` decision 6), 0039 (time zones),
0050 (networking), 0064 (packages GBC will not provide; this document
decides the `runtime/debug` members 0064 left open).

## Motivation

Five small Linux-facing packages are missing: `os/user`, `log/syslog`,
`time/tzdata`, `runtime/debug` (beyond M85's two GC stubs) and
`runtime/metrics`; `syscall` has 6 of Go's 259 functions. None needs a
new language rule. What needs deciding is what each runtime-facing call
means in a program without Go's runtime (no tracing GC, no recorded call
frames, fixed-size goroutine stacks), and how two pieces of data that
Go puts in the binary through its linker (the build information and the
time-zone database) get into a GBC program.

## Decisions

1. **`syscall` grows by what the other packages and common programs
   need**, not towards Go's 259 functions (the corpus calls none on
   Linux; Go by Example calls `Exec` and the signal constants, present
   since M40): `Getuid`, `Geteuid`, `Getgid`, `Getegid`, `Getppid`,
   `Getpagesize`, `Getgroups`, `Exit`, and Go's `Errno` constants for
   the common errors (`EPERM` … `ERANGE`, `EAGAIN`, `EWOULDBLOCK`,
   `ENOSYS`, `ENOTSUP`, `EOPNOTSUPP`, `ECONNREFUSED`, `ECONNRESET`,
   `EADDRINUSE`, `ETIMEDOUT`, `EINTR`, `EPIPE`, …) whose `Error()` is
   Go's text for every Linux errno (Go's table, 1-133), with
   `Temporary` and `Timeout` as Go's. `os` gets the same `Get*`
   functions (Go's `os.Getuid` etc.). Each is one libc call through an
   extern in `runtime/gbc_std.h` that takes and returns integers (no
   pointer crosses; `Getgroups` returns an owned `[]int`).

2. **`os/user` is Go's pure-Go implementation** (`osusergo`: Go's
   `lookup_unix.go`, `listgroups_unix.go`, `lookup_stubs.go`,
   `lookup.go`, `user.go`), parsing `/etc/passwd` and `/etc/group`;
   Go's cgo path (`getpwuid_r`, NSS: LDAP, systemd-homed users) is not
   provided, so a user known only through NSS is "unknown" as in a Go
   binary built with `CGO_ENABLED=0`. `Current` caches its result
   under a `sync.Once` as Go does (a set-once global, 0055).

3. **`log/syslog` is Go's source with its own connection type.** GBC's
   `net` has TCP only (0050), and Go's syslog talks to the local daemon
   over a Unix datagram or stream socket. The package keeps Go's API
   and wire format; its connection is a small GBC-owned type: a Unix
   socket (`unixgram`, then `unix`, for `New` and network `""`, and
   for networks `"unix"`/`"unixgram"`) opened through narrow externs
   (`connect` a `AF_UNIX` socket to a path, write all bytes, close),
   or a `net.Conn` from `net.Dial` for `"tcp"`, `"tcp4"`, `"tcp6"`.
   `"udp"` returns Go's error for an unknown network until `net` has
   UDP (M75). `Writer`'s state sits behind its mutex (Go's `mu`), so
   `Write` takes a shared receiver and `*Writer` is an `io.Writer`.
   `NewLogger` is not provided: GBC's `log.Logger` borrows its writer
   (0037), so a function cannot return a logger over a writer it
   creates; write `w, _ := syslog.New(...)` and `log.New(w, "", 0)`.

4. **`time/tzdata` is data the driver links in.** Go's `time/tzdata`
   is a 400 KB string constant registered with `time` through
   `//go:linkname`. In GBC:
   * the zip is Go 1.26.2's `lib/time/zoneinfo.zip`, kept in the
     repository (`stdlib/tzdata/zoneinfo.zip`) and embedded in the
     compiler;
   * when a program imports `time/tzdata` (blank, as in Go), the code
     generator emits the bytes as a constant array in their own C unit
     (cached like a library unit) and defines `gbc_tzdata`; otherwise
     nothing is emitted (the runtime's reference is weak);
   * `time` reads it through two externs (`tzdataLen() int`, and
     `tzdataRead(off int, p mutview[byte]) int` copying from the
     array): no pointer to the data crosses;
   * `time` gets Go's zip reader for zone data (`loadTzinfoFromZip`),
     so a `ZONEINFO` naming a `.zip` file works as in Go, and
     `LoadLocation` (and `TZ` for `Local`) tries, as Go does, `ZONEINFO`,
     then the system directories, then the embedded zip.
   The `time/tzdata` package itself has no exported API, as in Go.

5. **`runtime/debug`** (0064 left these open):
   * `Stack()` returns `goroutine [running]:` and one line saying GBC
     records no call frames; `PrintStack()` writes it to standard error.
     GBC programs keep no symbolized frame table (the C stack is
     unwound only by a debugger: `gbc build -g`); inventing frames
     would mislead, and returning nothing would break callers that
     print or attach it (`x/sync/singleflight`). The first line keeps
     Go's prefix and `[running]:`, without a goroutine number (GBC
     goroutines have none).
   * `ReadBuildInfo()` returns `ok == true` and Go's fields, from a
     `modinfo` text in Go's format that the driver embeds when the
     program imports `runtime/debug`: `Path` (the main package's
     import path; `command-line-arguments` without a module, as Go's
     `go build file.go`), `Main` (the main module, version
     `(devel)`), `Deps` (the required modules the program's packages
     come from, with versions, `go.sum` hashes and replacements),
     `Settings` (`-buildmode=exe`, `-compiler=gbc`,
     `CGO_ENABLED=0`, `GOARCH`, `GOOS`). `GoVersion` is the Go
     release whose library GBC's tracks (`go1.26.2`). `ParseBuildInfo`
     and `BuildInfo.String` are Go's code. No VCS settings (GBC does
     not run git).
   * `SetMaxStack`, `SetMaxThreads`, `SetMemoryLimit`, `SetTraceback`:
     accepted and recorded, without effect, and return Go's values
     (the previous setting; initially Go's defaults: 1 GB, 10000,
     `math.MaxInt64`): GBC's goroutine stacks have a fixed size (with
     a guard area, 0033), its threads are its worker pool, it has no
     collector to pace, and it prints no tracebacks. A program that
     saves and restores a setting behaves as in Go.
   * `SetGCPercent` keeps M85's -1 (0064 decision 4); `FreeOSMemory`
     calls `malloc_trim(0)` (glibc; returns freed heap pages to the
     OS, the nearest meaning of Go's "return memory to the OS").
   * `ReadGCStats` fills a `GCStats` that says no collection ran (zero
     counts, empty slices, zero `LastGC`): exactly true in GBC.
   * **Rejected** (0064 decision 3, by-design message at the use):
     `WriteHeapDump` (it writes Go's heap-dump format for Go's tools;
     an empty or fake file would mislead, as `pprof`'s would),
     `SetPanicOnFault` (it promises a recoverable panic on a memory
     fault; GBC's safe code has none and the runtime cannot recover
     one), `SetCrashOutput` (Go's crash reports with goroutine
     stacks). Not stubbed: a silent no-op would hand the program a
     promise it cannot keep.

6. **`runtime/metrics`**: Go's API (`All`, `Read`, `Sample`, `Value`,
   `ValueKind`, `Description`, `Float64Histogram`) with the metrics
   that mean something in GBC: `/sched/goroutines:goroutines`,
   `/sched/gomaxprocs:threads`, `/gc/cycles/total:gc-cycles` (0),
   `/gc/gomemlimit:bytes` (`SetMemoryLimit`'s value);
   `/gc/gogc:percent` is not listed (a uint64 percentage cannot say
   "never collects"). `All()` lists only these, with Go's
   descriptions; `Read` of any other name sets `KindBad`, which is
   what Go does for a name it does not know, so portable code that
   checks the kind keeps working.

## Accepted and rejected examples

```go
import _ "time/tzdata"            // accepted: the zip is linked in
loc, err := time.LoadLocation("Asia/Kolkata") // found even without /usr/share/zoneinfo

info, ok := debug.ReadBuildInfo() // accepted: ok, info.Main.Path is the module
fmt.Println(string(debug.Stack())) // accepted: "goroutine [running]:\n\t(...)"
prev := debug.SetMemoryLimit(1 << 30) // accepted: math.MaxInt64, no effect

w, err := syslog.New(syslog.LOG_INFO|syslog.LOG_USER, "app") // accepted
log.New(w, "", 0).Print("hi")                                 // accepted (borrows w)

debug.WriteHeapDump(f.Fd())   // rejected: not provided by GBC by design (0064)
debug.SetPanicOnFault(true)   // rejected: not provided by GBC by design (0064)
l, _ := syslog.NewLogger(syslog.LOG_INFO, 0) // rejected: not provided (log.Logger borrows its writer)
```

## Ownership invariants

No new rule. Every new extern takes integers, a borrowed string or a
`mutview[byte]` it fills, and returns an integer or an owned value;
none returns a pointer into runtime or static data (the tzdata array
and the modinfo text are copied out). `os/user` and `log/syslog`
values own their strings and connection; `syslog.Writer`'s connection
is behind its mutex. `runtime/metrics.Read` writes the caller's
samples through a mutable view (`//gbc:param m=mutview`).

## Compatibility impact

Programs importing these packages were rejected ("cannot find
package"); they now compile. Divergences from Go, each in
docs/limitations.md: `Stack`'s text; build information without VCS
settings and with `-compiler=gbc`; the recorded-only `Set*` knobs;
metrics beyond the four; no NSS users; syslog over UDP and
`NewLogger`; tzdata adds ~400 KB to programs that import it (as in Go).

## Unresolved questions

* Goroutine numbers (for `Stack`'s first line and Go's `goroutine N`
  parsers): not without a reason to number goroutines.
* `runtime.ReadMemStats` and more metrics (allocation counters exist
  in the leak check): later, if programs need them.

## Amendment (2026-12-11, M99 close-out)

docs/design/0078-os-net-http-slog-coverage.md decision 8 keeps
`syslog.NewLogger` absent, with `slog.NewLogLogger`: both wait for an
owning `log.Logger` (0078's unresolved questions). Decision 3's `udp`
network needs `net`'s UDP sockets, which moved to M101-net-io (0078
decision 0); until then `syslog.Dial("udp", ...)` keeps Go's error for an
unknown network.
