# 0042 — Checked mutex locking (`LockChecked`)

Status: implemented (M48 T9, a31e8a9). Accepted 2026-12-03 (human),
as written; requested in the M48 review of the same day, since
`mutex[T].LockChecked` had been added and documented in 0012 without its
own proposal.
Builds on 0012 (shared ownership, `mutex[T]`), 0010 (concurrency), 0017
(scheduler). Related: 0040 (`//gbc:shared sync`).

## Motivation

`//gbc:shared sync` (0040, M48 T9) lowers a Go type shared between
goroutines to `arc[mutex[T]]`, and every statement that touches the
value locks it. A statement that reaches the same value again while it
holds the lock would deadlock with `mutex[T].Lock`:

```go
//gbc:shared sync
type Counter struct{ n int }

func (c *Counter) Apply(f func(int) int) { c.n = f(c.n) }

c.Apply(func(x int) int { return x + other.n }) // other == c: a second lock
```

Go itself has no lock here, so the Go program works; the GBC program must
not hang. The 2026-12-03 reviews decided: a compile-time error where the
translator can see the re-entry (M48 T9 follow-up, 970bdcf), and a
run-time panic as the backstop for what it cannot see. `LockChecked` is
that backstop.

## Decisions

1. **`m.LockChecked()`** on a `mutex[T]` (not `rwmutex`, not `cell`)
   locks like `m.Lock()` and returns the same guard type, with the same
   borrow rules (the mutex cannot be moved or reassigned while the guard
   lives) and the same release (`g.Unlock()` or the guard's destructor).
2. **Re-entry panics.** If the calling goroutine already holds `m`
   through `LockChecked`, the call panics with `mutex already locked by
   this goroutine` instead of blocking. The panic unwinds as any panic
   (destructors run, `recover` works); the held guard is released by its
   destructor during the unwind.
3. **Ownership tracking is per mutex, for `LockChecked` only.** The mutex
   gains an `owner` word (the goroutine identity, `gbc_me()`, under both
   schedulers). `LockChecked` compares it before locking and stores it
   after; every unlock clears it. A mutex held through plain `Lock` has
   no owner, so `Lock` then `LockChecked` on one goroutine still
   deadlocks: mixing the two on one mutex is not checked.
4. **Cost.** `LockChecked`: one relaxed load before and one relaxed store
   after the lock. Every unlock (also of `Lock`): one relaxed store.
   Measured on the contended-mutex benchmark (4 goroutines, 4M
   increments): no measurable change, 0.23 s vs 0.27 s median of seven
   runs (noise).
5. **Who uses it.** The translator, for `//gbc:shared sync` values; and
   hand-written GBC, as an opt-in for code that may re-enter. `Lock`
   stays the default and keeps Go's behavior for `sync.Mutex`
   (`//gbc:guards` mutexes use `Lock`: review 2026-12-03).
6. **Not a reentrant mutex.** Re-entry is an error, never permitted:
   GBC's guard is an exclusive borrow, and a second guard to the same
   data would alias it.

## Accepted examples

Go (since M53): a `//gbc:shared sync` type is locked with
`LockChecked` around each statement that uses it (decision 5):

```go
//gbc:shared sync
type Totals struct{ n int }

func (t *Totals) Get() int { return t.n }

func main() {
	t := &Totals{}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t.n++ // locked and released within the statement
		}()
	}
	wg.Wait()
	fmt.Println(t.Get()) // 4
}
```

`gbc translate -emit-gbc` prints `t := arc(mutex(Totals{}))` and, for
each statement, `_r := t.LockChecked(); _r.n++; _r.Unlock()`. A
statement that would lock the same type again is rejected before it
can panic (`func (t *Totals) Bump(u *Totals) { t.n += u.Get() }` called
as `t.Bump(t)`):

```
main.go:14:2: error[translate]: cannot translate: t is locked for this statement (Totals is //gbc:shared sync) and this code may lock a Totals again (deadlock): read what it needs from t in an earlier statement
```

`mutex[T]` values and `LockChecked` written by hand have no Go form
(docs/limitations.md, "Go input cannot state these GBC constructs");
in the escape-hatch dialect (a `//go:build gbc` file):

```go
//go:build gbc

m := mutex(Totals{})
g := m.LockChecked()
g.n++
g.Unlock()
m.LockChecked().n++           // locked and released within the statement

// goroutines lock in turn as with Lock (testdata/gbcsyntax/run/mutex_lockchecked.go)
```

## Rejected examples

Escape-hatch dialect:

```go
//go:build gbc

rw := rwmutex(1)
rw.LockChecked()              // type error: rwmutex has Lock and RLock
c := cell(1)
c.LockChecked()               // type error: cell has Borrow and BorrowMut

g := m.LockChecked()
m = mutex(3)                  // borrow error: m is borrowed by g
k := m                        // borrow error: cannot move m while borrowed

h := m.LockChecked()
m.LockChecked()               // run time: panic "mutex already locked by this goroutine"
```

## Ownership invariants

* At most one guard per mutex exists at a time (as with `Lock`); a
  re-entrant `LockChecked` panics before creating a second one.
* The owner word is only read by the goroutine comparing it with itself:
  a stale value from another goroutine can never equal the caller's
  identity, so relaxed ordering suffices (the lock's own acquire and
  release order the protected data).

## Compatibility impact

A new method on `mutex[T]`; existing programs are unaffected except for
the unlock store (decision 4). The C ABI of `gbc_mutex` gains a word.

## Tests

* `testdata/gbcsyntax/run/mutex_lockchecked.go`: goroutines lock in turn (both
  runtimes, ASan/UBSan, tsan), release by `Unlock` and by destruction,
  and the panic on re-entry (exit 2).
* `testdata/gbcsyntax/fail/lockchecked.go` (only on `mutex`),
  `testdata/gbcsyntax/fail/lockchecked_borrow.go` (borrow rules).
* `testdata/gosrc/shared_sync.go` (`TestSharedSync`): the translator's use.
* `testdata/translate/fail/shared_sync_relock.go`: the compile-time check
  in front of it.

## Unresolved questions

None open. Decided at acceptance (2026-12-03): plain `Lock` records no
owner (mixing `Lock` and `LockChecked` on one mutex stays unchecked, and
`Lock` stays cheap); no checked form for `rwmutex` for now (shared sync
values use `mutex`, and their reads are exclusive).
