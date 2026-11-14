# 0015 — Standard library II: os, io, bufio, time

Status: proposed (M13.3). Builds on 0014 (standard library I), 0013
(packages), 0008 (lifetimes, borrowing structs), 0005 (interfaces,
errors), 0010 (concurrency).

## Motivation

Programs need input and output beyond `fmt.Println`: command-line
arguments, files, buffered line reading, writing to stderr, environment
variables, timing. Go's `os` and `bufio` rely on finalizers (files closed
by the GC) and on freely aliased readers and buffers. GBC closes files
deterministically when their owner is destroyed, and buffered readers and
writers *borrow* the stream they wrap.

## Packages provided

| Package | Contents |
|---|---|
| `os` | `Args`, `Exit`, `Getenv`, `LookupEnv`, `ReadFile`, `WriteFile`, `Remove`, `Open`, `Create`, `OpenFile` (`O_RDONLY`, `O_WRONLY`, `O_RDWR`, `O_APPEND`, `O_CREATE`, `O_EXCL`, `O_TRUNC`), `File` (`Read`, `Write`, `WriteString`, `Close`, `Name`, `Fd`), `Stdin`, `Stdout`, `Stderr`, `FileMode`, `PathError`, `ErrNotExist`, `ErrExist`, `ErrPermission`, `ErrClosed`, `IsNotExist`, `IsExist` |
| `io` | `Reader`, `Writer`, `EOF`, `ErrUnexpectedEOF`, `ReadAll` |
| `bufio` | `Scanner` (`NewScanner`, `Scan`, `Text`, `Bytes`, `Err`, `Split`, `Buffer`, `ScanLines`, `ScanWords`, `ScanRunes`, `ScanBytes`, `MaxScanTokenSize`, `ErrTooLong`), `Reader` (`NewReader`, `ReadString`, `ReadByte`, `ReadRune`, `UnreadByte`), `Writer` (`NewWriter`, `Write`, `WriteString`, `WriteByte`, `WriteRune`, `Flush`, `Buffered`, `Available`) |
| `time` | `Duration` and its constants (`Nanosecond` … `Hour`), `Duration.String`/`Seconds`/`Milliseconds`/`Microseconds`/`Nanoseconds`/`Minutes`/`Hours`, `Time` (`Now`, `Since`, `Until`, `Sub`, `Add`, `Before`, `After`, `Equal`, `Unix`, `UnixMilli`, `UnixNano`), `Sleep` |
| `fmt` | adds `Fprint`, `Fprintf`, `Fprintln` to any borrowed `io.Writer` |

Not provided (rejected as "not provided"): directories, `os.Stat`,
`exec`, signals, `time.Format`/`Parse`/time zones/timers/tickers,
`io.Copy` and the other `io` helpers, `bufio.ReadWriter`, custom
`bufio.SplitFunc`s with Go's signature (below).

## Files: deterministic close

```go
type File struct { /* fd, name */ }

func (f ref[File]) Read(p mutview[byte]) (int, error)
func (f ref[File]) Write(p view[byte]) (int, error)
func (f ref[File]) WriteString(s ref[string]) (int, error)
func (f mut[File]) Close() error
func (f mut[File]) Drop()          // closes the descriptor if still open
```

* `os.Open`/`Create`/`OpenFile` return an owned `*File`. The descriptor
  is closed **when the file is destroyed** (end of scope, early return,
  error path, panic unwinding), unless `Close` closed it first; a second
  `Close` returns `os.ErrClosed` (Go). Close errors on drop are ignored
  (call `Close` to see them).
* `Read`/`Write` take a **shared** receiver: the file's own state (the
  descriptor) does not change; the OS offset is shared, as in Go. This
  lets several borrows read one file and makes `os.Stdin`/`Stdout`/
  `Stderr` usable as read-only package-level variables (they are never
  closed by GBC).
* `-leakcheck` also counts descriptors: a file still open at exit (a
  leaked box, an `rc` cycle) is reported like leaked memory
  ("1 file not closed").
* `os.Exit(code)` exits immediately: deferred calls and destructors do
  not run (Go), stdout is flushed, and the leak check is skipped.

## Errors

`*os.PathError{Op, Path string; Err error}` prints like Go
(`open /x: no such file or directory`); `Err` is an `Errno` with Go's
Linux message texts. `PathError` has an `Is` method so that
`errors.Is(&err, &os.ErrNotExist)` (and `ErrExist`, `ErrPermission`)
works through the errno, like Go's `Unwrap` chain does. `io.EOF` is a
sentinel error (0014): `if err == io.EOF` works.

## Readers and writers: borrowing wrappers

```go
package io

type Reader interface{ Read(p mutview[byte]) (int, error) }
type Writer interface{ Write(p view[byte]) (int, error) }
```

`bufio.Scanner`, `bufio.Reader` and `bufio.Writer` are borrowing structs
(0008): they hold a shared borrow of an `io.Reader`/`io.Writer` and
cannot outlive it.

```go
sc := bufio.NewScanner(&os.Stdin)      // Scanner[a] borrows os.Stdin
for sc.Scan() {
	line := sc.Text()                  // an owned copy
	...
}
if err := sc.Err(); err != nil { ... }

f, err := os.Open(&path)
if err != nil { return err }
r := bufio.NewReader(&f)               // borrows f: f outlives r
w := bufio.NewWriter(&os.Stdout)
fmt.Fprintf(&w, "%d lines\n", n)       // w is borrowed mutably by the call
w.Flush()
```

* Because the wrapped stream is borrowed *shared*, wrapped writers must
  have a shared `Write` (files, the standard streams); a
  `strings.Builder` (whose `Write` is `mut`) cannot be wrapped — write
  to it directly.
* `Scanner.Text()` returns an owned copy; `Bytes()` returns a
  `view[byte]` borrowing the scanner (valid until the next `Scan`, which
  the borrow checker enforces). `Err()` *moves* the error out (a second
  call returns nil), since an `error` value has one owner.
* Split functions have a GBC signature that reports the token as a range
  of `data` instead of returning a sub-slice:
  `func(data view[byte], atEOF bool) (advance, start, end int, err error)`.
  `ScanLines` (default; strips `\r\n`/`\n`), `ScanWords`, `ScanRunes`,
  `ScanBytes` are provided with that signature; user split functions use
  it too.
* `bufio.Writer` does not flush on destruction (Go): unflushed data is
  lost. (Flushing in `Drop` would hide write errors; the leak check does
  not cover it.)

## fmt.Fprint*

`fmt.Fprint(w, ...)`, `Fprintf`, `Fprintln` take as first argument a
borrow of a value with a `Write(view[byte]) (int, error)` method — `&f`,
`&os.Stderr`, `mut(bw)` (bufio.Writer's `Write` is `mut`) — and return
`(int, error)` like Go. The text is formatted into a temporary buffer and
written with one `Write` call.

## time

`Duration` is `int64` nanoseconds with Go's constants and `String()`
format (`1h2m3.5s`, `1.5µs`, `0s`). `Time` holds a wall-clock reading
and a monotonic reading; `Sub`/`Since`/`Until` use the monotonic clock
when both times have one (Go). `Sleep` blocks the calling OS thread
(goroutines are threads, 0010). `Time` printing and formatting are not
provided (`t.Unix()` and friends are).

## Implementation

* GBC source in `stdlib/_src/{os,io,bufio,time}`, externs in
  `runtime/gbc_std.h` (`open`, `read`, `write`, `close`, `unlink`,
  `getenv`, `clock_gettime`, `nanosleep`, argv access); `File` is
  `struct{fd int; name string}` with a `Drop`.
* The runtime records `argc`/`argv` in `main` and counts opened/closed
  descriptors for the leak check.
* `fmt.Fprint*` is lowered like `Sprint*` followed by an interface call
  of `Write` on the borrowed writer.
* `os.Exit` calls a runtime function that flushes stdout and calls
  `_exit` semantics without running GBC cleanup.

## Verification

* Run fixtures: reading/writing files in a temporary directory with
  descriptor counters (open/close balanced on normal return, early
  return, error paths and unwinding panics; a leaked file reported by
  `-leakcheck`); stdin processing driven by the test harness (a new
  `// stdin:` fixture header); `os.Args` (`// args:`); exit codes from
  `os.Exit`; `time` arithmetic and `Duration.String` (gocompat where the
  output is deterministic).
* Fail fixtures: a `bufio.Scanner`/`Reader`/`Writer` outliving the file
  it borrows, closing or moving a file while a reader borrows it,
  `Bytes()` views used after the next `Scan`, wrapping a `mut`-writer,
  using a file after moving it, `Fprintf` to a non-writer.
* Differential tests vs Go for `Duration.String` and the scanners'
  tokenization (generated inputs with `\r\n`, empty lines, missing final
  newline, long tokens).
* GC audit: `open`, `read`, `write`, `close`, `unlink`, `clock_gettime`,
  `nanosleep`, `getenv` added to the allow-list.

## Compatibility impact

Readers and writers are borrowed (`bufio.NewScanner(&os.Stdin)` for Go's
`bufio.NewScanner(os.Stdin)`), `Scanner.Err` moves the error, split
functions return token ranges, wrapped writers need a shared `Write`,
`os.Args` is a read-only global, and files close on destruction (Go
closes them only with `Close` or the finalizer).

## Unresolved questions

* Owning wrappers (`bufio.NewScanner` taking ownership of a `*File`)
  would avoid borrowing structs in simple programs; they need either
  overloads or separate constructor names.
* A writer abstraction over `mut` receivers (wrapping a
  `strings.Builder`) needs `mut[io.Writer]` in borrowing structs.
