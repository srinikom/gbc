# 0036 — Files, paths, environment, embed, processes and signals

Status: implemented (M40, 2026-12-05; accepted 2026-11-21). Builds on 0014/0015 (stdlib, I/O), 0017
(scheduler), 0027 (build cache).

## Motivation

Go by Example's file and process programs (defer, panic, reading-files,
writing-files, file-paths, directories, temporary-files-and-directories,
environment-variables, embed-directive, spawning-processes,
execing-processes, signals) need `os` functions GBC lacks (`TempDir`,
`Mkdir`, `RemoveAll`, `CreateTemp`, `MkdirTemp`, `ReadDir`, `Setenv`,
`Environ`, `File.Seek`, `File.Sync`, …), `path/filepath`, `io/fs`,
`//go:embed`, `os/exec`, `syscall.Exec` and `os/signal`.

## Decisions

Taken in the 2026-11-21 planning session (one milestone, ordered tasks;
embed in all three forms).

1. **`os` and `io` additions** with Go's signatures under 0015's
   borrowing conventions (paths `ref[string]`, buffers views):
   `TempDir`, `UserHomeDir`, `Getwd`, `Chdir`, `Mkdir`, `MkdirAll`,
   `Remove`, `RemoveAll`, `Rename`, `Stat`, `Lstat` (`FileInfo`),
   `ReadDir` (`[]DirEntry`), `CreateTemp`, `MkdirTemp`, `Setenv`,
   `Unsetenv`, `Environ`, `Getpid`, `Hostname`, `Executable`;
   `File.Seek`, `Sync`, `Stat`, `ReadAt`, `WriteAt`, `Truncate`,
   `ReadDir`; `io.SeekStart/Current/End`, `io.ReadAll`, `io.Copy`.
   `Setenv` is not thread-safe in libc: it takes the runtime's env lock,
   and `Getenv` too.
2. **`path/filepath` and `path`**: ported from Go (pure string code;
   `Join`, `Split`, `Dir`, `Base`, `Ext`, `Clean`, `Abs`, `Rel`, `IsAbs`,
   `Match`, `Glob`, `WalkDir`). **`io/fs`**: `FileMode`, `FileInfo`,
   `DirEntry`, `WalkDirFunc`, `SkipDir`/`SkipAll`, `FS`/`ReadFileFS`/
   `ReadDirFS` interfaces (for `embed.FS`). The `WalkDir` callback is a
   borrowing `func` called during the walk (0004).
3. **`//go:embed`** on package-level `string`, `[]byte` and `embed.FS`
   variables, with Go's pattern rules (relative to the source file, no
   `..`, hidden files only with `all:`). The compiler reads the files at
   build time; their contents and names are part of the build cache key
   (0027). `string`/`[]byte` variables are initialized at program start
   (the `[]byte` is read-only like every package-level variable, unlike
   Go: `clone` it to modify; amended 2026-11-22); `embed.FS` is read-only
   static data implementing `fs.FS`, `ReadFile` (returns an owned copy)
   and `ReadDir`.
4. **Blocking system calls in the runtime.** Before a call that can block
   indefinitely (`waitpid`, reads of pipes and terminals, `open` of
   FIFOs, `flock`), a worker hands its P to another worker (Go's
   entersyscall/exitsyscall), so blocking calls no longer stall
   goroutines on that P. Regular-file I/O keeps the direct path.
5. **`os/exec`**: `Command` (`*Cmd` with `Path`, `Args`, `Env`, `Dir`,
   `Stdin`/`Stdout`/`Stderr` as owned `io.Reader`/`io.Writer` boxes),
   `Run`, `Start`, `Wait`, `Output`, `CombinedOutput`, `StdinPipe`/
   `StdoutPipe`/`StderrPipe` (owned pipe ends, closed on `Drop`),
   `LookPath`, `ExitError` (via 0028 `errors.As`). Spawning uses
   `posix_spawn` (no fork in a threaded process). A `*Cmd` dropped after
   `Start` without `Wait` waits for the child (no zombies), with a
   leak-checker warning.
6. **`syscall.Exec`, `syscall.Getpid`, signal numbers** (`SIGINT`,
   `SIGTERM`, `SIGHUP`, …): a minimal `syscall` package, not Go's.
7. **`os/signal`**: `Notify(c chan<- os.Signal, sigs ...os.Signal)`
   takes a cloned channel handle; signals are received by a dedicated
   runtime thread (`sigwaitinfo` with the signals blocked in every
   other thread) and sent non-blockingly, as in Go; `Stop`, `Reset`,
   `Ignore`, `NotifyContext` (with M39's context).

## Accepted examples

Go (since M53):

```go
//go:embed folder/single_file.txt
var fileString string

//go:embed folder/*.hash
var folder embed.FS

func main() {
	f, err := os.CreateTemp("", "sample")
	check(err)
	defer os.Remove(f.Name())
	dir, _ := os.MkdirTemp("", "d")
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "a", "b.txt")
	check(os.MkdirAll(filepath.Dir(p), 0o755))
	check(os.WriteFile(p, []byte("x"), 0o644))
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(dir, path)
		fmt.Println(rel, d.IsDir())
		return nil
	})
	fmt.Print(fileString)
	h, _ := folder.ReadFile("folder/file1.hash")
	fmt.Print(string(h))

	out, err := exec.Command("echo", "hi").Output()
	check(err)
	fmt.Print(string(out))

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGUSR1)
	check(syscall.Kill(os.Getpid(), syscall.SIGUSR1))
	sig := <-sigs
	fmt.Println(sig) // user defined signal 1
}
```

`gbc run` prints what `go run` prints. In the inferred form (`gbc
translate -emit-gbc`) the walk function takes `path ref[string]`
(`filepath.WalkDir(&dir, func(path ref[string], d fs.DirEntry, err
error) error {...})`), and `signal.Notify(clone(sigs),
syscall.SIGUSR1)` passes a cloned handle (decision 7).

## Rejected examples

```go
func f() {
	//go:embed x.txt            // error: go:embed only applies to package-level variables (Go's rule)
	var s string
}
var b []byte = load()
//go:embed ../secret          // error: invalid pattern (Go's rule)

cmd := exec.Command("ls")
w := cmd.Stdout               // error[move]: cannot move out of cmd.Stdout (borrow it)
                              // (escape-hatch dialect only: Go input borrows it)
```

## Ownership invariants

* Every fd (files, pipes, temp files) has one owner and is closed on
  `Drop`; `exec` pipe ends are owned by the caller after `StdoutPipe`.
* A child process is always reaped (Wait, or Drop of the `*Cmd`).
* Signal delivery only sends into cloned channel handles registered with
  `Notify`; `Stop` releases them.
* Embedded data is immutable static memory except `[]byte` variables,
  which own a copy.

## Compatibility impact

Adds API only. The blocking-call handoff changes scheduling (more
workers may run concurrently with a blocked one); `TestSchedStress` and
`make tsan` must stay green.

## Tests

Differential tests for `filepath` functions; run fixtures for every `os`
addition (temp dirs, `RemoveAll` of trees, `Seek`, `ReadDir` order),
embed (string, bytes, FS, patterns, build-cache invalidation when an
embedded file changes), exec (Output, pipes, exit codes, environment,
a dropped running `Cmd`), signals (self-`kill`, `NotifyContext`),
blocking handoff (a goroutine blocked on a pipe while others run on a
single worker). `make sanitize`, `make tsan`. Go by Example: the 12
examples above.

## Unresolved questions

* Windows/macOS: Linux only, as the rest of the runtime.
* `os.File` as `io.Reader` across goroutines (Sync?) — unchanged from
  0015.

## Implementation notes (M40)

* **Decision 1 (T1).** stat and directory results cross the extern ABI
  as encoded `[]byte`s decoded in GBC; `os.ReadDir` sorts by name;
  `File.ReadDir(n)` re-reads the directory per call. The environment
  lock is a pthread mutex in the threaded runtime; `Getenv` copies under
  it.
* **Decision 2 (T2).** `os.FileMode`/`FileInfo`/`DirEntry`/`PathError`
  are `io/fs`'s types and `os.ErrNotExist` etc. its values, through
  standard-library-only re-exports (0014 "Re-exports"). `fs.WalkDirFunc`
  is not declared (GBC has no named function types); the callback type is
  written out. When `WalkDir` reports a `ReadDir` error by a second call,
  the callback receives a fresh entry for the directory (the first call
  owned the original).
* **Decision 3 (T3).** `internal/frontend/embed.go` resolves directives
  before type checking and gives each variable an initializer: a string
  literal, `[]byte("...")`, or a call of the unexported `embed.newFS`
  (a compiler-synthesized selector has no position, which is what lets it
  name an unexported function). Placement and pattern errors use Go's
  messages but point at the variable's name, not the directive. **Not as
  decided:** the `[]byte` variable is read-only like every GBC
  package-level variable (mutating it is "cannot assign to ... package-
  level variables are read-only"); mutate a `clone`. Opening an
  `embed.FS` file copies its contents. `import _ "embed"` is accepted
  (the only blank import GBC allows).
* **Decisions 5 and 6 (T5).** `posix_spawn` with file actions (stdio,
  `Dir` via `addchdir_np`), default signal dispositions and an empty
  signal mask in the child; `waitpid` and `poll` hand the processor over.
  A `Stdin`/`Stdout`/`Stderr` whose dynamic value is an `*os.File` is
  given to the child as is; any other reader or writer (and `Output`'s
  buffers) is copied by `Wait` through a pipe with `poll`, in the calling
  goroutine, so the `Cmd` keeps owning its streams and no helper
  goroutine is needed. Pipe ends from `StdinPipe`/`StdoutPipe` are owned
  `*os.File`s (`io.WriteCloser`/`io.ReadCloser`); `Wait` does not close
  them (the caller owns them; Go closes them). `Drop` of a started,
  unwaited `Cmd` waits for the process and, under the leak check, prints
  `gbc: warning: exec.Cmd ... destroyed after Start without Wait`.
* **Decision 7 (T6): a self-pipe instead of a `sigwaitinfo` thread.**
  Blocking the signals in every thread needs the mask set before the
  first thread starts, which a library call (`Notify`) cannot guarantee.
  As Go does, a notified signal's handler (`SA_RESTART`) writes the
  signal number to a non-blocking self-pipe (async-signal-safe; a full
  pipe drops the signal), and a dispatcher goroutine started by the first
  `Notify` reads it and sends to every registered channel without
  blocking. The behaviour decision 7 asks for is unchanged: synchronous
  signals (SIGSEGV, SIGBUS, SIGFPE, SIGILL) and SIGKILL/SIGSTOP are never
  relayed, and a full channel misses the signal. The dispatcher is a
  runtime-service goroutine (`gbc_sysg`): alive and not blocked, so
  `<-sigs` in main is not a deadlock, but the exit path neither waits for
  it nor skips the leak check; it accounts its allocations each time it
  waits, and if it wakes once package-level variables are being destroyed
  (`gbc_exiting`) it never runs again. A goroutine's argument record is
  now freed before its function is called, so a goroutine that never
  returns leaks nothing. Channel identity for `Stop` is the address of
  the channel's shared state (extern parameter `ref[chan T]`, stdlib
  only in practice). The registry is a package-level `mutex` holding
  `chan<- os.Signal` values: standard-library globals may hold interface
  values (every owned interface value is Send and Sync since 0039).
  `Ignored` reports the signal's current disposition; Go's quirk where
  `Reset` after `Ignore` leaves the signal ignored is not reproduced
  (GBC restores the default action).
* **Go by Example (T7, 2026-12-05).** The 12 examples compile on the
  Go-source path (`make gobyexample`): 10 `ok`, `spawning-processes`
  and `execing-processes` `shape` (they print `ls -l` of the run
  directory, whose parent's link count differs between the two runs).
  What they needed beyond T1-T6: `io.ReadAtLeast`/`ReadFull` (written in
  Go, `stdlib/gosrc/io`) and `bufio.Reader.Peek` (reading-files); two
  translator mappings (0016): a deferred call of a package-level
  function whose pointer arguments are never reassigned runs as a
  deferred literal, so it borrows them only at exit (defer:
  `defer closeFile(f)` then `writeFile(f)`), and a named function passed
  to a library callback that borrows its arguments goes through an
  adapter literal (directories: `filepath.WalkDir("subdir", visit)`).
