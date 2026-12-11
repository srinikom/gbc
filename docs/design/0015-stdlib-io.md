# 0015 — Standard library II: os, io, bufio, time

Status: implemented (M13.3). Builds on 0014 (standard library I), 0013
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
| `os` | `Args`, `Exit`, `Getenv`, `LookupEnv`, `ReadFile`, `WriteFile`, `Remove`, `Open`, `Create`, `OpenFile` (`O_RDONLY`, `O_WRONLY`, `O_RDWR`, `O_APPEND`, `O_CREATE`, `O_EXCL`, `O_TRUNC`), `File` (`Read`, `Write`, `WriteString`, `Close`, `Name`, `Fd`), `Stdin`, `Stdout`, `Stderr`, `FileMode`, `PathError`, `ErrNotExist`, `ErrExist`, `ErrPermission`, `ErrClosed`, `IsNotExist`, `IsExist`; since M40 (0036 decision 1): `TempDir`, `UserHomeDir`, `Getwd`, `Chdir`, `Mkdir`, `MkdirAll`, `Remove` (files and empty directories), `RemoveAll`, `Rename` (`LinkError`), `Stat`, `Lstat` (`FileInfo`), `ReadDir` (`DirEntry`, sorted), `CreateTemp`, `MkdirTemp`, `Truncate`, `Setenv`, `Unsetenv`, `Environ`, `Getpid`, `Hostname`, `Executable`, `SyscallError`, `FileMode` bits and `String`/`IsDir`/`IsRegular`/`Perm`/`Type`, `File.Seek`/`Sync`/`Stat`/`ReadAt`/`WriteAt`/`Truncate`/`ReadDir`; `Signal` (a cloneable interface: `clone(os.Interrupt)`), `Interrupt`, `Kill`, `NewFile`, `Process` (`Pid`, `Kill`, `Signal`), `ProcessState` (`Pid`, `Exited`, `ExitCode`, `Success`, `String`) for os/exec; since M99 T4 (0078 decision 4): `File.Readdir`/`Readdirnames`/`ReadFrom`/`WriteTo`/`Chdir`/`Chmod`/`Chown`, `Pipe`, `Expand`, `ExpandEnv`, `Clearenv`, `UserCacheDir`, `UserConfigDir`, `SameFile`, `IsPathSeparator`, `PathSeparator`, `PathListSeparator`, `DevNull`, `IsTimeout`, `NewSyscallError`, `SyscallError.Timeout`, `Errno.Timeout` M99 T11: `CopyStdFile(f)` (GBC only), another handle to `Stdin`/`Stdout`/`Stderr` for a parameter that owns its file (the translator writes it: `slog.NewTextHandler(os.Stdout, nil)`). M99 T13 (0078 decision 15): `StartProcess` (owns its `*ProcAttr`: `Dir`, `Env`, `Files`; no `Sys`), `FindProcess`, `Process.Wait`/`Release`, `ErrProcessDone`, `ErrNoHandle`, `ProcessState.Sys`/`SysUsage`/`UserTime`/`SystemTime`; `DupFile(f)` (GBC only), a duplicate descriptor the translator writes for a `ProcAttr.Files` element used again. M99 T14: `OpenRoot`, `OpenInRoot`, `Root` (`Name`, `Close`, `Open`, `Create`, `OpenFile`, `OpenRoot`, `Chmod`, `Chown`, `Lchown`, `Chtimes`, `Mkdir`, `MkdirAll`, `Remove`, `RemoveAll`, `Stat`, `Lstat`, `Readlink`, `Rename`, `Link`, `Symlink`, `ReadFile`, `WriteFile`, `FS`). |
| `io` | `Reader`, `Writer`, `EOF`, `ErrUnexpectedEOF`, `ReadAll`; since M40: `SeekStart`/`SeekCurrent`/`SeekEnd`, `Copy(dst ref[Writer], src ref[Reader])`; `Closer` (`Close(mut) error`: a mutating method, which `*os.File` implements), `ReadCloser`, `WriteCloser`; since M40 T7: `ReadAtLeast(r ref[Reader], buf mutview[byte], min int)`, `ReadFull(r ref[Reader], buf mutview[byte])`, `ErrShortBuffer`; since M70: `ByteReader` (`ReadByte(mut) (byte, error)`, which `bufio.Reader`, `bytes.Reader` and `strings.Reader` implement), `Discard` and `NopCloser` (Go's; the ReadCloser owns the reader); since M91: `StringWriter`, `WriteString(w ref[Writer], s)` (writes the bytes through `Write`), and `ReadAll` reads with Go 1.26's chunk sizes; since M75: `ReadWriter`, `ReadWriteCloser` (`net.Conn` for `textproto.NewConn`); since M94 (0072 decision 7b): `LimitReader(r ref[Reader], n) LimitedReader[a]` and `LimitedReader` (a borrowing struct: `R` borrows the reader, `N` behind a lock; Go's `LimitReader` returns an `io.Reader`, GBC's the `LimitedReader`, used while `r` lives and not stored in an owned `io.Reader`); since M99 T6: `Seeker` (`Seek(offset, whence)` with a shared receiver, as `Read`: `*os.File`, `bytes.Reader` and `strings.Reader` implement it), `ReadSeeker`, `ReadSeekCloser` M99 T11: `NewDiscard()` (GBC only), a writer equivalent to `Discard` for a parameter that owns its writer (the translator writes it, as `crypto/rand.NewReader`). |
| `bufio` | `Scanner` (`NewScanner`, `Scan`, `Text`, `Bytes`, `Err`, `Split`, `Buffer`, `ScanLines`, `ScanWords`, `ScanRunes`, `ScanBytes`, `MaxScanTokenSize`, `ErrTooLong`), `Reader` (`NewReader`, `ReadString`, `ReadByte`, `ReadRune`, `UnreadByte`; since M40 T7 `Peek(n int) (view[byte], error)`, whose view borrows the Reader until its last use, and `ErrBufferFull`; since M75 `ReadSlice` and `ReadLine`, whose views borrow the Reader as `Peek`'s do, `ReadBytes` and `Discard`), `Writer` (`NewWriter`, `Write`, `WriteString`, `WriteByte`, `WriteRune`, `Flush`, `Buffered`, `Available`); since M91: `(*Reader).WriteTo(w ref[io.Writer])` |
| `time` | `Duration` and its constants (`Nanosecond` … `Hour`), `Duration.String`/`Seconds`/`Milliseconds`/`Microseconds`/`Nanoseconds`/`Minutes`/`Hours`, `Time` (`Now`, `Since`, `Until`, `Sub`, `Add`, `Before`, `After`, `Equal`, `Unix`, `UnixMilli`, `UnixNano`), `Sleep`; since M39 (0035): `Location`, `UTC`, `Local`, `FixedZone`, `LoadLocation`, `LoadLocationFromTZData`, `Time.In`/`UTC`/`Local`/`Location`/`Zone`/`ZoneBounds`/`IsDST`, `Date`, calendar fields, `Month`, `Weekday`, `AddDate`, `Truncate`, `Round`, `String`, `GoString`, `Format`, `AppendFormat`, layout constants, `Parse`, `ParseInLocation`, `ParseError`, `ParseDuration`, `Timer`, `NewTimer`, `After`, `AfterFunc`, `Ticker`, `NewTicker`, `Tick` |
| `context` (M39, 0035 decision 6) | `Context` (cloneable interface), `Background`, `TODO`, `WithCancel`, `WithCancelCause`, `WithDeadline`, `WithDeadlineCause`, `WithTimeout`, `WithTimeoutCause`, `WithValue`, `WithoutCancel`, `Cause`, `AfterFunc`, `CancelFunc`, `CancelCauseFunc`, `Canceled`, `DeadlineExceeded` |
| `fmt` | adds `Fprint`, `Fprintf`, `Fprintln` to any borrowed `io.Writer` |

Not provided (rejected as undefined names): directories, `os.Stat`,
`exec`, signals (time zones, `Format`, `Parse`, timers since M39),
`io.Copy` and the other `io` helpers, `bufio.ReadWriter`, custom
`bufio.SplitFunc`s with Go's signature (below).

## Files: deterministic close

The library's GBC signatures (Go code calls `f.Read(buf)`, `f.Close()`
and the translator maps the calls onto them, 0014):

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
  ("1 file(s) not closed").
* `os.Exit(code)` exits immediately: deferred calls and destructors do
  not run (Go), stdout is flushed, and the leak check is skipped.

## Errors

`*os.PathError{Op, Path string; Err error}` prints like Go
(`open /x: no such file or directory`); `Err` is an `Errno` with Go's
Linux message texts. `PathError` unwraps to the errno (`Unwrap()
ref[error]`, 0028; an `Is` method until M27), whose `Is` method makes
`errors.Is(&err, &os.ErrNotExist)` (and `ErrExist`, `ErrPermission`)
work, as in Go. `io.EOF` is a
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

User code (Go since M53):

```go
func count(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	r := bufio.NewReader(f) // borrows f: f outlives r
	n := 0
	for {
		_, err := r.ReadString('\n')
		if err != nil {
			break
		}
		n++
	}
	w := bufio.NewWriter(os.Stdout)
	fmt.Fprintf(w, "%d lines\n", n) // w is borrowed mutably by the call
	return w.Flush()
}

func main() {
	sc := bufio.NewScanner(os.Stdin) // borrows os.Stdin
	for sc.Scan() {
		line := sc.Text() // an owned copy
		fmt.Println(line)
	}
	if err := sc.Err(); err != nil {
		fmt.Println(err)
	}
	if err := count("args.txt"); err != nil {
		fmt.Println(err)
	}
}
```

`gbc run` prints what `go run` prints. `gbc translate -emit-gbc` shows
the borrows: `bufio.NewScanner(&*os.Stdin)`, `bufio.NewReader(&*f)`,
`bufio.NewWriter(&*os.Stdout)`, `fmt.Fprintf(mut(w), "%d lines\n", n)`
and `func count(path ref[string]) error`.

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
(goroutines are threads, 0010); since M15 it parks only the calling
goroutine under the default `-sched=user` (0017). Since M39 (0035)
`Time` is Go's representation and API: zones (`Location`, T1), calendar
fields and arithmetic (`Date`, `AddDate`, `Truncate`, `Round`, `In`,
`Unix*`), `String` with Go's ` m=±s` monotonic suffix, `GoString`
(fmt's `%#v`), `Format`/`AppendFormat`/`Parse`/`ParseInLocation`
with Go's layouts, the predefined layout constants and Go's error
messages (`*ParseError`; T3), `ParseDuration`. Timers and tickers
(T4) are runtime timer-heap entries (0017): `NewTimer`/`NewTicker`
return an owned `*Timer`/`*Ticker` whose destruction stops the timer;
`After`/`Tick` channels are collected with their last handle;
`AfterFunc(d, f *func())` runs `f` on its own goroutine (one run at a
time per timer) and still fires when its `*Timer` is dropped; `Stop`
and `Reset` discard an unreceived value and timer channels report `len`
and `cap` 0 (Go 1.23).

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

## Implementation notes (M13.3)

Decisions taken while implementing, within the approved design:

* **Extras.** Also provided: `os.IsPermission`, `os.ErrInvalid`,
  `os.Errno`, `os.ModePerm`, `os.O_SYNC`; `io.ErrShortWrite`,
  `io.ErrNoProgress`; `bufio.NewReaderSize`, `NewWriterSize`,
  `Reader.Read`/`UnreadRune`/`Size`/`Buffered`, `Writer.Size`;
  `Duration.Abs`/`Round`/`Truncate`; `time.Unix(sec, nsec)`,
  `time.UnixMilli`, `Time.UnixMicro`/`Nanosecond`/`IsZero`;
  `utf8.FullRune`.
* **No `uintptr`.** `File.Fd()` returns `int` and `Errno` is an `int`
  type with Go's Linux messages ("no such file or directory"); unknown
  numbers print as `errno N`.
* **File state.** `File` is `struct{h int; name string; std bool}` with
  `h` = descriptor + 1, so a zero `File` is a closed file and never
  closes descriptor 0. `Read`/`Write`/`Close` on a closed file return a
  `*PathError` wrapping `ErrClosed`. `Write` writes everything (retrying
  short writes and `EINTR`); on an error it reports 0 bytes written.
  Descriptors are opened with `O_CLOEXEC`.
* **Ordering with `fmt`.** `fmt.Print*` writes through C stdio; writing
  to descriptor 1 or 2, or reading descriptor 0, first flushes stdout, so
  output stays in program order and prompts appear before reads.
* **Idle flush** (amended 2026-12-03, human decision in the M48 review).
  stdout stays fully buffered when it is a pipe or file, but it is also
  flushed when the program goes idle, so output printed before a wait
  (a channel, `select`, `time.Sleep`, `signal.Notify`'s channel) reaches
  the reader while the program waits, as with Go's unbuffered writes.
  The user-space scheduler flushes when no processor runs a goroutine:
  the last worker goes idle, or the last running goroutine enters a
  blocking system call. The threads runtime flushes when a goroutine
  parks or sleeps and every goroutine is parked or sleeping (armed
  timers and service goroutines such as the signal dispatcher aside).
  The flush runs with no scheduler lock held. A program that never waits
  (a busy loop printing) is flushed only when the buffer fills or the
  program exits. Cost: none measured on output-heavy programs (3M lines
  in a loop: 0.27 s before and after; a 300k-round-trip ping-pong that
  prints each step: the same 1,704 writes before and after, times within
  noise, on both runtimes). Test: `TestSchedIdleFlush`
  (`testdata/sched/idleflush.go`).
* **Descriptor leak check.** The runtime counts successful `open`s and
  `close`s; `-leakcheck` reports `N file(s) not closed` (exit status 3)
  next to leaked memory. The standard streams are not counted.
* **Writer errors.** A `bufio.Writer` returns the underlying error from
  the call that hit it; since an `error` has one owner, later calls
  return the new sentinel `bufio.ErrWriterFailed`.
* **Scanner details.** `Err()` moves the error out and also ends the
  scan (later `Scan` calls return false, as in Go). `Buffer(buf, max)`
  uses the whole capacity of `buf` (as Go does). Because tokens are
  ranges of the input, `ScanRunes` reports an invalid encoding with the
  exported marker `bufio.RuneErrorToken` (-2) as token start and end; the
  scanner then yields U+FFFD (`Text()` and `Bytes()`), matching Go. Any
  token range outside the split function's input panics.
* **`fmt.Fprint*`** are calls of two prelude functions taking
  `ref[__gbc_writer]` / `mut[__gbc_mutWriter]` (chosen by the borrow
  passed); the formatted string's buffer is adopted as the `[]byte`
  handed to `Write`. Errors name the problem in user terms ("the Write
  method of strings.Builder is mutating; pass a mutable borrow,
  mut(...)"). `defer fmt.Fprint*` is rejected like `defer fmt.Errorf`.
* **Language fixes found on the way.** Typed constants of defined basic
  types (`type Errno int; const ENOENT Errno = 2`) were rejected
  (constants are declared before underlying types are resolved; types
  defined by a predeclared type are now resolved on demand), and
  package-qualified functions could not be used as owning closures
  (`sc.Split(bufio.ScanWords)`).
* **`time.Time`** was `{wall, mono int64; hasMono bool}`, with the Unix
  epoch as zero value; since M39 it is Go's representation (0035).

## Verification done

* Run fixtures: `std_os` (files closed on normal return, early returns,
  error paths and unwinding — checked by the descriptor leak check;
  `O_EXCL`/`O_APPEND`, double `Close`, use after `Close`, `errors.Is`
  through `PathError`, `os.Args` via `// args:`, stderr), `std_bufio`
  (stdin via `// stdin:`, `\r\n`/empty/unterminated lines, words with
  Unicode spaces, runes with invalid UTF-8, a custom split function,
  `ErrTooLong`, `Reader` byte/rune/unread/`ReadString`, `Writer`
  buffering and a failing writer), `std_time` (also identical under
  `go run`), `os_exit` (status 7, no destructors or deferred calls,
  flushed output), `file_leak` (a file in an `rc` cycle reported as an
  unclosed descriptor), `conc_files` (goroutines sharing a borrowed file,
  a file sent over a channel; TSan-clean).
* Fail fixtures `std_io.go`, `std_io_types.go`: scanners outliving or
  conflicting with their file, moving or closing a borrowed file,
  `Bytes()` across `Scan`, use after move, writes/mutable borrows/moves
  of `os` globals, wrapping a `mut`-`Write` writer, `Fprint*` writer
  errors, `defer fmt.Fprintln`.
* `TestStdDifferentialIO`: scanner tokenization (4 split functions, 3
  chunk sizes, small token limits) on ~80 generated inputs, and
  `Duration` `String`/`Abs`/`Round`/`Truncate`/`Seconds`/`Minutes`/
  `Hours` on ~100 values, compared with Go.
* GC audit: `std_os` and `std_bufio` link only libc (`open`, `read`,
  `write`, `close`, `unlink`, `clock_gettime`, ...).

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

## Amendment (2026-12-05, delegated): compression and archive wrappers (M71)

Planned under the human's delegation of 2026-12-05 (M71). No new
language rule: the shapes below follow from bufio's borrowing structs,
0052 decision 6 (`I[a]` interface values, which may not hold a borrowed
interface: "error[send]") and 0011 (a `mutex[T]` holds no borrow).

* A constructor that Go declares with a **concrete pointer** result
  (`gzip.NewReader`, `gzip.NewWriter`, `zlib.NewWriter`,
  `flate.NewWriter`, `tar.NewReader`/`NewWriter`,
  `zip.NewReader`/`NewWriter`) returns a borrowing struct holding a
  shared borrow of the caller's stream (`ref[io.Reader, a]`,
  `ref[io.Writer, a]`, `ref[io.ReaderAt, a]`), written in a gbc-tagged
  file: `gzip.NewReader(f)` borrows `f`, which outlives the reader.
* A constructor that Go declares with an **interface** result
  (`flate.NewReader`, `flate.NewReaderDict`, `zlib.NewReader`,
  `lzw.NewReader`, `lzw.NewWriter`, `bzip2.NewReader`) takes
  ownership of its stream: `flate.NewReader(bytes.NewReader(b))`
  compiles, `flate.NewReader(&buf)` is "an owned interface value
  cannot be made from a reference".
* Either way the mutable state is behind a `sync.Mutex`
  (`//gbc:guards`), so `Read`/`Write` take a shared receiver and the
  types implement `io.Reader`/`io.Writer`; the borrowed stream stays
  outside the mutex and is passed to the state's methods.
* Readers read a stream that is an `io.ByteReader` one byte at a time
  (nothing past the compressed data is consumed, as in Go) and other
  streams in 4 KiB blocks (Go's bufio). Writers compress into an owned
  buffer and write it out before each `Write`/`Flush`/`Close` returns:
  the bytes are Go's, the number of underlying `Write` calls may differ.

Accepted (Go source, unchanged):

```go
zr, err := gzip.NewReader(f) // borrows f
data, err := io.ReadAll(zr)
r := flate.NewReader(bytes.NewReader(comp)) // owns the bytes.Reader
var buf bytes.Buffer
zw := gzip.NewWriter(&buf) // borrows buf
zw.Write(data)
zw.Close()
```

Rejected: `flate.NewReader(&buf)` (an owned interface from a borrow);
using `buf` mutably while `zw` is alive (borrow error, as for bufio).
