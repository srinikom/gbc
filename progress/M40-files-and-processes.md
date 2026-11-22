# Progress: M40-files-and-processes

## Current State  (rewritten each session)
- T1-T5 done. Next: T6 (os/signal). Plan: a handler writing to a self-pipe and a dispatcher goroutine (Go's technique) instead of decision 7's sigwaitinfo thread, which needs every thread's mask set before any thread starts; same observable behaviour.
- For the human: 0036 decision 3 says a //go:embed []byte is "owned, mutable as in Go"; GBC globals are read-only after initialization, so T3 kept it read-only (safe direction). Confirm, or plan a change.
- Pre-existing: a full `make tsan` cannot finish within go test's default 10-minute timeout (TestSchedExitPark: 300 runs at ~6 s each under tsan). Candidate maintenance fix: `-timeout 60m` in the tsan target, or skip the repetition under tsan.

## Decisions  (append-only, one line each)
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

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Proposals for a planning session
- Allow user error globals initialized from another package-level sentinel (`var ErrX = io.EOF`), as T2 allows in the standard library: same identity, Go's semantics. Needs a 0014/0028 amendment.

## Blockers
- (none)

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

