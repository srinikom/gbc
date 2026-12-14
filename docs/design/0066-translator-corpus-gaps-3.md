# 0066 — Translator corpus gaps, round 3

Status: implemented (M91), except decision 8's borrowing-struct shapes
(moved to a follow-up plan, M91 T7) and the library members
`errors.ErrUnsupported`, `io.MultiWriter` and `ioutil.Discard` (a
follow-up, M91 T4). Accepted (delegated by the human, 2026-12-06;
decision 1's soundness rule decided by the human, 2026-12-06). Plan:
M91-translator-corpus-gaps-3. Builds on 0003 (slice views), 0004
(closures), 0013 (package-level variables), 0016 (translator), 0043 and
0063 (rounds 1 and 2), 0047 (held guards), 0052 (borrowing structs),
0054 (empty slices), 0057 (reflect setters), 0060 (initialization
order).

## Motivation

The Wave 1-3 plans (M64, M65, M70, M71, M72, M86, M87, M88, M89, M90)
recorded translator and library bugs they worked around instead of
fixing ("bugs found, not fixed" in their progress files, "Follow-ups"
in their retrospectives). The corpus re-run on main 8891e8c
(`GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1`, 1255 distinct error lines, 717
in package code) shows which of them block corpus packages:
`x/mod/sumdb/dirhash` (a range over `[]*zip.File`, an `append` of
strings, `filepath.Walk`), `sergi/go-diff` (seven `append`s of `Diff`
structs), `x/mod/sumdb/storage` and `pborman/getopt` (`append` of
string structs), methods on named function types (20 errors in six
packages: `pflag`, `mux`, `backoff`, `tlog`, `toml`), `errgroup`
(a function parameter captured by a goroutine), and M73 (`math/big`'s
`nat` re-slices `z[:n]` up to its capacity). The others force library
workarounds (`crypto.MD5.New`, `import _`, `nil` for a byte-slice
parameter, guarded-field bugs, missing members).

Two rules hold throughout, as in 0043 and 0063: the translator never
weakens GBC's checks (everything it emits is checked again), and a
rewrite keeps Go's semantics for every program GBC accepts, except
where a decision below says otherwise.

## Decisions

### 1. Re-slicing an owned slice in place, up to its capacity

Decided by the human (2026-12-06, soundness): re-slicing past the
length up to the capacity is allowed only when the element type owns
nothing; the runtime zeroes the newly exposed slots; owning element
types keep the current rejection.

* **Form.** `s = s[:hi]` (also `s = s[0:hi]`), the same place on both
  sides, where `s` is an owned slice (`[]T`, a variable, parameter or
  field reached through owned or `mut` places), is an in-place resize
  when `T` owns nothing: no destructor and no owned pointer, so
  numbers, bools, `byte`, and structs and arrays of them (a type the
  checker treats as Copy). `return s[:hi]` with `s` an owned local
  variable or owned parameter moves `s` and resizes it the same way.
* **Semantics.** `0 <= hi <= cap(s)` is checked at run time (Go's
  message, `slice bounds out of range [:hi] with capacity c`); the
  length becomes `hi`, the capacity and the allocation stay; when `hi`
  is larger than the old length the slots `[len, hi)` are set to the
  zero value first. No stale or uninitialised value is ever visible.
* **Difference from Go.** A slot exposed again after a shrink reads as
  zero, where Go shows the value it held before (`s = s[:1]; s =
  s[:2]`). Programs that overwrite the exposed slots, as `math/big`'s
  `nat.make` and buffer-reuse code do, behave as in Go.
* **Borrow checking.** The resize writes `s` itself: it needs `s`
  writable and no live view or borrow of it, as `s = append(s, x)` does.
* **Translator.** Go's `s = s[:hi]` on an owned slice of such elements
  is emitted as is (before, it was copied: `s = clone(s[:hi])`, which
  dropped the capacity); `return p[:hi]` of a slice parameter makes the
  parameter owned (callers move it in, as `z = z.make(n)` does).
* **Rejected.** An element type that owns memory (`[]string`, `[]*T`,
  slices of slices, maps or interfaces) keeps the current rejection:
  GBC syntax `s = s[:hi]` is still "cannot use s[:hi] (type view[T]) as
  type []T"; Go's
  `s = s[:hi]` still copies the window (bounded by the length), and
  `return p[:hi]` of such a parameter still needs `//gbc:result
  borrows(p)` or `//gbc:clone`. A view (`v := s[:cap(s)]`, a sub-slice
  that is not stored back into `s`) is still bounded by the length:
  zeroing its new slots would be a write through a shared borrow.

### 2. Appending the elements of a slice whose copy is exact

`append(dst, src...)` copies `src`'s elements in Go; GBC rejected it
when the element type is not Copy ("copies the elements, but string is
not copyable"). When a copy of the element type is exact (strings, and
structs and arrays of strings and Copy values: no slice, map, pointer,
interface or function inside, the translator's existing `exactClone`),
the elements are cloned one by one (`append(dst, clone(src)...)` over a
view; GBC's clone of a string is indistinguishable from Go's shared
copy, strings being immutable). Element types holding slices, maps,
pointers or interfaces keep the error (Go shares what they point to).

### 3. `nil` where a view is expected

An untyped `nil` passed or assigned where GBC expects `view[T]` or
`mutview[T]` (a read-only or written-in-place `[]T` parameter,
`u.UnmarshalBinary(nil)`, `subtle.XORBytes(dst, nil, y)`) is the empty
view of no storage (`{NULL, 0}`), as a nil slice's view is: `len` 0,
nothing to read or write. Comparing a view with `nil` stays out of
scope (docs/limitations.md).

### 4. Blank imports

`import _ "path"` is accepted: the package is linked and initialized in
Go's order (0060), and its names are not bound. Library packages that
register themselves at initialization (`crypto/md5` with
`crypto.RegisterHash`) therefore register when imported blank. Dot
imports stay rejected.

### 5. Method values of non-addressable receivers

A method value whose receiver is not addressable (a constant
`crypto.MD5.New`, a call result) evaluates the receiver once, as Go
does. For a Copy receiver type the method value holds a copy of it (Go
copies the receiver of a method value); otherwise the receiver is a
temporary owned by the method value. Before, the receiver was a
temporary borrowed by the method value and dropped at the end of the
statement ("temporary value dropped while borrowed").

### 6. Methods on named function types

A method on a named function type (`func (f HandlerFunc) ServeHTTP(w,
r)`, `func (f funcValue) Set(s string) error { return f(s) }`) is
translated: its receiver is the owning closure (0063 decision 7)
borrowed as any receiver is, `mut[F]` when the method calls it (calling
a closure needs exclusive access, 0004) and `ref[F]` otherwise. The
type implements interfaces with these modes, so a method that calls the
closure satisfies an interface method only where that method takes its
receiver mutably (as pflag's `Value.Set` does); a shared interface
method implemented by a call of the closure keeps the mode-mismatch
error. Conversions `F(func(...) {...})` stay owning closures.

### 7. Calling owning closures held in containers and parameters

* `m[k](args)` with `m` a local map of owning closures borrows the
  entry mutably for the call (the map is borrowed exclusively); a
  missing key calls a nil closure, which panics as in Go.
* A function parameter captured by a `go` statement's literal or by an
  owning closure that escapes (`errgroup`'s `g.Go(f)`) is owned: its
  callers pass an owning closure, as for parameters of a named function
  type (0063 decision 7).

### 8. Bugs fixed without new semantics

* A range by value over `[]*T` reached through an embedded field
  (`for _, file := range z.File` with `z` a `*zip.ReadCloser`) borrows
  each element as a range over the direct field does.
* Guarded fields (0047): a guarded field read in a composite literal of
  its own type (`return &digest{s: d.s}`) is read through the guard;
  `//gbc:take` on a nested guarded field (`return r.s.rerr`) is
  honoured.
* Borrowing structs (0052): a borrowed interface field passed to an
  interface parameter is passed as the borrow (no reference to a
  reference); a field of a library borrowing struct type
  (`*bufio.Reader`) in a `//gbc:borrows` struct takes the struct's
  lifetime; `*p` of a pointer parameter or field of a library type is
  one dereference (no "invalid indirect").
* `//gbc:clone` above a statement moving two elements of one slice
  clones both.
* Library members: `errors.ErrUnsupported`, `slices.Clone`,
  `io.MultiWriter`, `io.WriteString`, `bufio.Reader.WriteTo`,
  `filepath.Walk`/`WalkFunc`, `ioutil.Discard` as `io.Discard`;
  `io.ReadAll` grows its buffer as Go's does (512 bytes first).

## Examples

Accepted after M91:

```go
func (z nat) make(n int) nat {
	if n <= cap(z) {
		return z[:n] // reuse z: moves z, zeroes new slots
	}
	return make(nat, n, n+4)
}

buf = buf[:cap(buf)] // []byte: in place, keeps the allocation

files = append([]string(nil), files...) // each string cloned
diffs = append(diffs, more...)          // []Diff{Type int8; Text string}

type funcValue func(string) error
func (f funcValue) Set(s string) error { return f(s) } // mut[funcValue] receiver

import _ "crypto/sha256"
h := crypto.SHA256.New()
```

Still rejected:

```go
var names []string
names = names[:cap(names)] // GBC syntax: string elements own memory

func grow(ps []*T, n int) []*T { return ps[:n] } // needs //gbc:result borrows(ps)

type P struct{ xs []int }
all = append(all, ps...) // P holds a slice: Go shares it

func (f HashReaderFunc) ReadHashes(i []int64) ([]Hash, error) {
	return f(i) // HashReader.ReadHashes is shared: mode mismatch
}
```

## Ownership invariants

* Decision 1: the resize is a write of the owned slice (exclusive);
  slots between the length and the capacity are never read before they
  are zeroed; elements that own nothing have no destructor, so
  shrinking drops nothing and growing needs no constructor. Owning
  element types are excluded, so no destructor can run twice and no
  dropped element can be read.
* Decision 2 adds clones only where the clone is exact; ownership of
  `dst` and the borrow of `src` are checked by GBC.
* Decision 3: an empty view has no storage to alias.
* Decision 5: the method value owns its receiver (a copy or a moved
  temporary), checked by the closure rules.
* Decisions 6 and 7 use existing forms (`mut[F]` receivers, mutable
  borrows of map entries, owning closure parameters) that the checker
  verifies.

## Compatibility impact

Go programs: more translate. `s = s[:hi]` on plain slices now keeps the
capacity (Go's behaviour) where it was copied. GBC syntax: in-place
re-slice of an owned slice of plain elements, `nil` as an empty view,
blank imports and methods on named function types are new accepted
forms; nothing accepted before is rejected.

## Unresolved questions

* Package-level variables of function type (0013; `dirhash.DefaultHash`,
  `semver`'s `constraintOps`, `getopt`'s `exit`): a decision needed
  (soundness), recorded in progress/M91: accepting them relaxes 0013's
  rejection.
* The reflect build-then-store pattern (M64): a decision needed
  (soundness), recorded there.
* Lending an `F` value to a callee that only calls it (closures
  capturing borrowed parameters passed as callbacks: `dirhash.HashDir`,
  `doublestar`'s walkers), views compared with `nil`, a `nil` `*T` in
  an interface, `sync.Once` fields, `Unwrap` returning something other
  than a field (`singleflight`), `nil` channels: not in this round.
