# Progress: M40-files-and-processes

## Current State  (rewritten each session)
- T1 done (os/io additions, env lock). Next: T2 (path/filepath, path, io/fs, WalkDir).
- T2 plan: Go makes `os.FileMode`/`FileInfo`/`DirEntry`/`PathError` aliases of the `io/fs` types, but GBC has no type aliases (rejected as unsupported). T1 defines them in `os`; T2 must either move them to `io/fs` and allow aliases in the standard library only, or keep two sets of types. Decide this at the start of T2 (it is an implementation detail of the stdlib with no user-visible semantics if done as stdlib-only aliases; otherwise record "decision needed").

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.

- 2026-11-22 (T1): `TestNoGCDependencies` allowlist extended with POSIX `dirent.h`/`sys/stat.h` and the file, directory, environment and process calls 0036 decision 1 needs (same class as 0015's fcntl/unistd); `run/os_files.go` added to its program list so they are linked and checked.
- 2026-11-22 (T1): stat and directory results cross the extern ABI as encoded `[]byte` (little-endian int64 fields; entries as type byte + NUL-terminated name), decoded in GBC; avoids new extern struct ABI.
- 2026-11-22 (T1): `File.ReadDir(n)` re-reads the directory per call and skips the entries already returned (recorded in limitations); `os.ReadDir` sorts by name as Go does.
- 2026-11-22 (T1): the environment lock is a pthread mutex under GBC_THREADS (no-op in the single-threaded runtime); Getenv/LookupEnv copy the value under it, so concurrent Setenv cannot free a string being read.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-11-22, implementation (T1)
- os: TempDir, UserHomeDir, Getwd, Chdir, Mkdir, MkdirAll, Remove (files and empty directories), RemoveAll, Rename (LinkError), Stat, Lstat, ReadDir, CreateTemp, MkdirTemp, Truncate, Setenv, Unsetenv, Environ, Getpid, Hostname, Executable, SyscallError, FileMode bits/String; File.Seek/Sync/Stat/ReadAt/WriteAt/Truncate/ReadDir. io: Seek constants, Copy.
- Fixture run/os_files.go, golden equal to the Go-equivalent program's `go run` output; ASan, tsan and both runtimes green; make check green.

