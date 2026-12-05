# Progress: M40-files-and-processes

## Current State  (rewritten each session)
- **Reactivated 2026-12-05** (delegated by the human). T1-T7 done: the 12 Go by Example file and process examples are `ok` (10) or `shape` (spawning-processes, execing-processes) on the Go-source path.
- Left for the coordinator: full `make check` on the merged result, then close-out (retrospective, move to plans/done).
- 0036 decision 3 amended 2026-11-22 (human): an embedded []byte stays read-only.
- Pre-existing: a full `make tsan` cannot finish within go test's default 10-minute timeout (TestSchedExitPark).

## Decisions  (append-only, one line each)
- 2026-12-05 (T7, delegated): `defer g(p, ...)` of a package-level function whose arguments are constants or never-reassigned locals (one a pointer), outside loops, is translated as `defer func() { g(p, ...) }()` (same values as Go, borrow only at exit); otherwise kept (fail fixture defer_kept.go).
- 2026-12-05 (T7, delegated): a named function passed to a library callback that borrows its arguments goes through an adapter literal copying (clone) the borrowed arguments, rather than inferring borrowed modes for a function value (0029 keeps value functions at Go's modes).
- 2026-12-05 (T7): spawning-processes and execing-processes are `shape` (ls -l of the run directory: the parent's link count differs between the gbc and go runs).
- 2026-12-05 (delegated): reactivated with its 2026-11-21 approval and tasks; T7 checked with `make gobyexample` (Go-source path); no new design doc.
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.

- 2026-11-22 (T1): `TestNoGCDependencies` allowlist extended with POSIX `dirent.h`/`sys/stat.h` and the file, directory, environment and process calls 0036 decision 1 needs (same class as 0015's fcntl/unistd); `run/os_files.go` added to its program list so they are linked and checked.
- 2026-11-22 (T1): stat and directory results cross the extern ABI as encoded `[]byte` (little-endian int64 fields; entries as type byte + NUL-terminated name), decoded in GBC; avoids new extern struct ABI.
- 2026-11-22 (T1): `File.ReadDir(n)` re-reads the directory per call and skips the entries already returned (recorded in limitations); `os.ReadDir` sorts by name as Go does.
- 2026-11-22 (T1): the environment lock is a pthread mutex under GBC_THREADS (no-op in the single-threaded runtime); Getenv/LookupEnv copy the value under it, so concurrent Setenv cannot free a string being read.
- 2026-11-22 (T2): standard-library-only re-exports (0014 updated): a stdlib package may alias an exported non-generic type of an imported package (`type FileMode = fs.FileMode`), and an error global initialized from another package's sentinel is a sentinel with the same identity, so os's types and errors are io/fs's as in Go. User code is unchanged (type aliases still unsupported).
- 2026-11-22 (T2): `fs.WalkDirFunc` is not declared (GBC has no named function types); the callback type is spelled out. WalkDir's second call (reporting a ReadDir error) gets a fresh DirEntry for the directory, since the first call owned the original.
- 2026-11-22 (T3): //go:embed is resolved in the frontend into ordinary initializers; the embed package's unexported newFS is reachable only through a compiler-synthesized (position-less) selector. Directive errors point at the variable's name so fail fixtures can annotate them. `import _ "embed"` is the one blank import accepted.
- 2026-11-22 (T3): the embedded []byte stays read-only (all globals are); deviation from 0036's wording, flagged in Current State.
- 2026-11-22 (T4): regular-file I/O skips the handoff (decision 4's direct path) using a per-File flag from fstat at open; open itself keeps the handoff (a FIFO open blocks). Scheduler blocking tests must make the blocked goroutine signal that it runs before main's loop, or with one processor they pass without the handoff.
- 2026-11-22 (T5): exec copies non-file stdio in Wait with poll in the calling goroutine (no helper goroutines), so the Cmd keeps owning its streams; *os.File stdio is passed to the child directly. io.Closer's Close is a mutating method (Close(mut) error), which *os.File implements.
- 2026-11-22 (T6): os/signal uses a self-pipe and a dispatcher goroutine (runtime-service goroutine, gbc_sysg) instead of decision 7's sigwaitinfo thread; under tsan its fixture runs on the threads runtime only (plan change, human).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Proposals for a planning session
- (queued 2026-11-22 by the human as plans/queued/M45-sentinel-reexport.md) Allow user error globals initialized from another package-level sentinel (`var ErrX = io.EOF`), as T2 allows in the standard library: same identity, Go's semantics. Needs a 0014/0028 amendment.

## Blockers

- (resolved 2026-11-22 by plan change: `// tsan: threads`) 2026-11-22, M40/T6, tsan hang. Uncommitted T6 work in the tree: stdlib/_src/os/signal/signal.go; os.Signal/Interrupt/Kill (os/proc.go); runtime/gbc_std.h (self-pipe handler, sysSetHandler/sysIgnored/sysWaitSignal/sysChanID); runtime/gbc_rt.h (gbc_sysg runtime-service goroutine count, gbc_exiting); internal/codegen/conc.go (a goroutine's argument record is freed before its function runs, so a never-returning goroutine leaks nothing); internal/types/check.go (extern ref[chan T] parameter); internal/types/pkg.go (std globals may hold interface values); gcfree allowlist (pause); testdata/run/signal_notify.go(+.out, equal to the Go program's output); docs 0014/0015/0036/limitations/testing.
  - Works: plain and ASan builds, user and threads schedulers: 256/256 parallel runs pass with golden output and a balanced leak check; tsan with the threads scheduler: 24/24.
  - Fails: tsan + user-space scheduler: 15-50% of runs hang at `self(SIGINT); <-sigs` (the second self-signal). Instrumented: the C handler never runs for that signal (no pipe write; dispatcher blocked in read; workers idle). Cause: tsan defers an async signal that lands outside an intercepted call and runs it only when the same tsan *fiber* next leaves an interceptor; the user scheduler runs goroutines on tsan fibers and parks threads in raw futex calls.
  - Tried (all reverted): (1) under GBC_TSAN, cap futex waits at 10ms and call usleep(0) afterwards: hangs fell from ~50% to ~10%; (2) plus strlen() on every fiber switch: no further gain (7/48); (3) usleep(0) when leaving g0 (theory: main thread's g0 takes the signal, then runs the dispatcher, which blocks the thread in read): still 9/64.
  - Options for the human: (a) a `// tsan: threads` fixture directive (run under tsan with the threads scheduler only), documenting that signals under tsan need it; (b) `// tsan: skip` on signal_notify; (c) a dedicated signal thread (decision 7 as written), which needs the signals blocked in every thread from startup: a runtime design change (mask set in main before any thread, unblocked only in the signal thread), heavier but would also remove the fiber issue; (d) more tsan investigation (GCC libtsan's pending-signal handling with fibers).
## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-11-22, implementation (T1)
- os: TempDir, UserHomeDir, Getwd, Chdir, Mkdir, MkdirAll, Remove (files and empty directories), RemoveAll, Rename (LinkError), Stat, Lstat, ReadDir, CreateTemp, MkdirTemp, Truncate, Setenv, Unsetenv, Environ, Getpid, Hostname, Executable, SyscallError, FileMode bits/String; File.Seek/Sync/Stat/ReadAt/WriteAt/Truncate/ReadDir. io: Seek constants, Copy.
- Fixture run/os_files.go, golden equal to the Go-equivalent program's `go run` output; ASan, tsan and both runtimes green; make check green.

### Session: 2026-11-22, implementation (T2)
- path, path/filepath, io/fs; os aliases io/fs types and errors; differential test and run/filepath_walk.go (golden = Go's output); sanitize and make check green.

### Session: 2026-11-22, implementation (T3)
- //go:embed (frontend pass), embed package, run fixture equal to Go's output, 2 fail fixtures (17 annotations), cache-invalidation test; make check green.

### Session: 2026-11-22, implementation (T4)
- Direct path for regular files; TestSchedBlockingFIFO; fixed the vacuous TestSchedBlockingRead; tsan/sanitize on affected tests and make check green.

### Session: 2026-11-22, implementation (T5)
- os/exec, syscall, os.Process/ProcessState/NewFile, io closers; two run fixtures equal to Go's output; sanitize, tsan, make check green.

### Session: 2026-11-22, implementation (T6, blocked)
- os/signal implemented (self-pipe and dispatcher goroutine); fixture equals Go's output in plain/ASan builds; tsan + user scheduler hangs (Blockers). Three fix attempts reverted; T6 back to todo; stopped.

### Session: 2026-11-22, decisions review with the human, then T6
- Human chose: tsan threads-only directive for signal_notify (plan change), keep embedded []byte read-only (0036 amended), borrowed-interface fix A now with B queued, plus housekeeping (tsan timeout, M39 bugs, queue ErrX = pkg.Sentinel, close out M37-M39). T6 committed (98cf872); full tsan and ASan over run and release fixtures green.


### Session: 2026-12-05, planning (delegated)
- Reactivated: plan and tasks moved to plans/active/, status active; roadmap regenerated.

### Session: 2026-12-05, implementation (T7)
- 4 examples already compiled (embed-directive, file-paths, spawning/execing-processes); defer needed a deferred-literal mapping, directories an adapter for a named WalkDir callback, reading-files io.ReadAtLeast and bufio.Reader.Peek. Manifest flipped; gobyexample, translate, gosrc, sanitize, tsan, 120 s fuzz green.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
