# 0047 — References declared before assignment, and held guards, in Go input

Status: accepted (delegated by the human, 2026-12-05); implemented
(M60: decisions 1-4 in T1, 6-8 in T3, 5 in T4). Plan:
M60-deferred-refs-and-guards. Builds on 0016 (translator, the
`sync.Mutex` pattern), 0025 (translator lifetimes), 0040 (Go source
mode, `//gbc:guards`), 0042 (checked locking), 0011 (`mutex[T]`
guards). Unrelated to M33, whose "guard regions" are goroutine stack
guard pages.

## Motivation

Two Go idioms have no GBC translation today (docs/limitations.md, M53
T6 findings):

1. **A pointer or slice variable declared first and assigned a borrow
   later.**

   ```go
   var best *Item
   if a.score > b.score {
   	best = a
   } else {
   	best = b
   }
   ```

   `var best *Item` is an owning box in GBC, so every borrow assigned to
   it is a type error ("cannot use &x (type ref[int]) as type *int").
   GBC syntax writes `var best ref[Item]`, which Go input cannot state.

2. **A guard held across a call: the "Locked" helper.**

   ```go
   func (s *Stats) totalLocked() int { return s.total } // caller holds s.mu

   func (s *Stats) Add(n int) int {
   	s.mu.Lock()
   	defer s.mu.Unlock()
   	s.total += n
   	return s.totalLocked()
   }
   ```

   With `//gbc:guards` the helper is rejected (an unlocked access).
   Without it, the translator's inferred mutex locks `s.total` in the
   helper implicitly, and the program **deadlocks** (found writing this
   proposal: `fatal error: all goroutines are asleep - deadlock!`, where
   Go prints 2). The translator introduced a second lock path Go does
   not have.

Writing the proposal also found that `mu.Lock(); defer mu.Unlock()` in
a nested block or a loop is translated to a guard that ends with the
block, while Go holds the lock until the function returns (in a loop Go
deadlocks on the second iteration; GBC ran it).

## Decisions

1. **Inference, no directive.** A local `var q *T` (a box type) or `var
   s []T` declared without a value is a reference when *every*
   assignment to it borrows: `&place` (not `&T{...}`), a sub-slice
   `x[i:j]` of a slice or array (for `[]T`), a parameter or another such
   variable of the same type, or a call of a function whose single
   result borrows its arguments (0025 decision 3, or `//gbc:result
   borrows(...)`). It becomes `ref[T]`,
   `mut[T]` when written through (each `&x` becomes `mut(x)`), `view[T]`,
   or `mutview[T]` when its elements are written (each sub-slice becomes
   `mut(x[i:j])`). A `//gbc:ref` directive was considered and rejected:
   the assignments already say it, and a directive could disagree with
   them.
2. **Uses decide, conservatively.** The variable stays Go's (owned)
   type, with today's errors, when it escapes (returned, stored, sent,
   captured by a goroutine or passed to an owned parameter), is compared
   with or assigned `nil` (a reference is never nil), is used inside a
   function literal, is assigned in a tuple or compound assignment, or
   is assigned anything the translator cannot classify.
3. **Paths that disagree are an error.** A variable assigned a borrow on
   one path and a certainly owned value (`new(T)`, `&T{...}`, a
   composite literal, `make`, `append`, a `//gbc:clone` or `//gbc:move`
   statement) on another is rejected at the owned assignment, naming the
   borrow and its line: "q is assigned a borrow (&x, line 10) and an
   owned value here: a variable declared without a value is a reference
   only when every assignment borrows (use two variables)". The
   translator never picks an owning type and copies the borrowed value
   silently.
4. **GBC's checker proves the rest.** Go's zero value hides two errors
   that GBC reports: a use on a path that never assigned ("use of
   possibly uninitialized q", where Go would dereference nil) and a
   borrow that outlives its referent (a block-scoped variable, a moved
   or reassigned referent, a deferred call keeping the reference until
   the function returns). A deferred call with such a variable is not
   rewritten into a deferred literal (M40's `deferAtExit` requires
   variables that are never assigned), so `defer show(q)` evaluates `q`
   at the defer and borrows its referent until the function returns.
5. **`//gbc:locked mu` helpers.** A method whose receiver's struct has
   the mutex field `mu`, marked `//gbc:locked mu`, runs with the
   caller's lock held: it reads and writes the fields `mu` guards without
   locking, through the caller's guard, passed as a hidden parameter
   (`_g mut[SMuGuarded]`, or `ref[...]` when the helper only reads them).
   Rules (each an error otherwise):
   * it is called only directly, on the same receiver as an enclosing
     lock region of `mu` (`s.mu.Lock(); ...; s.helperLocked()`) or from
     another `//gbc:locked mu` method on its own receiver; the receiver
     is a variable the function never reassigns;
   * not as a method value, not in a `go` or `defer` statement (Go runs
     those without the caller's lock at the time they run);
   * it never locks `mu` itself (Go and GBC would both deadlock: a
     compile-time error instead);
   * a helper that writes guarded fields called from an `RLock` region
     is GBC's error "behind a read-lock guard" (in Go, a data race).
   Works for inferred mutexes and `//gbc:guards` mutexes alike; the
   mutex must be locked somewhere ("mu is never locked, so no caller can
   hold it"). Implementation: the helper's body is a lock region without
   Lock/Unlock (`muRegion.helper`), so its accesses use the guard
   parameter; callers pass `mut(*_g)` or `&*_g` of their region's guard.
   **Amended (M98, 0074 decision 2): package functions.** `//gbc:locked
   mu` is also accepted on an unexported, non-generic package function
   when `mu` is a package-level `sync.Mutex`/`sync.RWMutex` of the same
   package that some code locks (an exported function: "an exported
   function cannot be called with the guard from another package").
   Without the directive it is inferred for an unexported function every
   use of which is a direct call inside a lock region of `mu`, or inside
   another such helper (a greatest fixed point; recursion allowed), when
   it reads or writes `mu`'s data directly or through further helpers;
   one that touches none stays an ordinary function. The variables such
   a helper writes join `mu`'s guarded set (a guarded variable may be
   declared in another file). The rules above hold (no function value,
   no `go`/`defer`, never locks `mu`, no write from an `RLock` region);
   a function called both inside and outside the regions that touches
   `mu`'s data is a helper whose outside calls are errors ("f writes v,
   which mu guards, and is called here without mu held: lock mu around
   the call"). The guard parameter is `mut[T]`/`ref[T]` of the one
   guarded variable's type when `mu` guards only one
   (`internal/translate/lockedpkg.go`).
6. **No silent second lock path.** For an inferred mutex (no
   `//gbc:guards`), a call inside a lock region of `mu` (or inside a
   `//gbc:locked` helper) that may reach an access the translator would
   lock implicitly (an unlocked access to `mu`'s data in this package)
   is an error at the call. For a mutex field, the call is a method on
   the region's receiver whose body reaches such an access through its
   own receiver, directly or through further methods on it (the same
   value: always a deadlock; another value of the type is not reported).
   For a package-level or local mutex (one value), any call reaching it
   through 0042's call graph (direct calls, methods, closures, function
   values of literals and functions used as values, interface methods).
   "s.mu is locked here and s.totalLocked would lock it again where it
   uses s.total (GBC locks each access outside a lock region; Go does
   not lock there): mark totalLocked //gbc:locked mu". Explicit `Lock` calls Go also makes are
   not checked: re-locking deadlocks in Go too (as 0042 decision 5 keeps
   plain `Lock` for Go mutexes).
7. **`defer mu.Unlock()` outside the function's top-level block is an
   error.** Go holds the lock until the function returns; GBC's guard
   ends with its block. "defer s.mu.Unlock() in a nested block holds
   s.mu until the function returns in Go, but GBC's lock ends with the
   block: lock in the function's top-level block, or Unlock at the end
   of this block". A function literal's top-level block counts as top
   level.
8. **Guard names never appear in messages.** An error about the
   translator's guard variable (`_g2`) names the lock instead: "cannot
   unlock a.mu while a reference into the data it guards (a.balance) is
   still used", "a.hist is borrowed ... ".
9. **Out of scope.** `mutex[T]`/`rwmutex[T]`/`cell[T]` values and their
   guard APIs (`Lock` results as values, `LockChecked`, `Borrow`,
   `BorrowMut`, `cell` without `rc`, `rwmutex` shared by `arc`) stay
   GBC-library constructs: their fixtures test GBC's library signatures
   and stay in `testdata/gbcsyntax` (testdata/AGENTS.md). A borrowing
   struct declared without a value or held inside another struct is a
   separate gap (docs/limitations.md). The `//gbc:guards` mutex that is
   never locked was fixed as maintenance (6f394f8).

## Accepted examples

```go
func larger(a, b *Item) {
	var big *Item // ref[Item]
	if a.count > b.count {
		big = a
	} else {
		big = b
	}
	fmt.Println(big.name)
}

func bumpTail(s []int) {
	var w []int // mutview[int]; w = mut(s[1:])
	if len(s) > 2 {
		w = s[1:]
	} else {
		w = s[:]
	}
	for i := range w {
		w[i] += 10
	}
}

type Stats struct {
	mu    sync.Mutex //gbc:guards total
	total int
}

//gbc:locked mu
func (s *Stats) totalLocked() int { return s.total }

func (s *Stats) Add(n int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total += n
	return s.totalLocked() // s.totalLocked(mut(*_g))
}
```

## Rejected examples

```go
var q *int
if c {
	q = &x
}
fmt.Println(*q) // use of possibly uninitialized q

var q *int
{
	y := 2
	q = &y // y does not live long enough
}
fmt.Println(*q)

var p *Item
p = &it
defer show(p)
kept := it // cannot move out of it because it is borrowed (//gbc:move above)

var q *int
if c {
	q = &x
} else {
	q = new(int) // q is assigned a borrow (&x, line 3) and an owned value here
}

s.totalLocked()     // outside a region: s.mu is not locked here
t.totalLocked()     // in s.mu's region: t is not s
go s.totalLocked()  // runs without the lock
f := s.totalLocked  // a method value

//gbc:locked mu
func (s *Stats) resetLocked() { s.mu.Lock(); s.total = 0; s.mu.Unlock() } // locks mu again

if c {
	s.mu.Lock()
	defer s.mu.Unlock() // Go holds s.mu until the function returns
	s.total++
}
```

## Ownership invariants

* A reference variable never owns: inferring `ref`/`view` for a
  variable whose every value is a borrow changes no destruction (Go's
  pointer did not own either); GBC's checker validates every use, so
  inference can only turn a type error into a checked borrow, never
  accept an unchecked one.
* The guard passed to a `//gbc:locked` helper is a reborrow of the
  caller's guard (`mut(*_g)`): the helper cannot keep it, references it
  returns borrow the caller's guard (so the caller cannot unlock while
  they live), and the lock is held for the whole call.
* No translation adds a lock acquisition reachable while the same lock
  is held (decision 6), and no translation releases a lock earlier than
  Go (decision 7).

## Compatibility impact

Programs rejected before (type errors on borrows into `*T`/`[]T`
variables; `//gbc:guards` helpers) may now translate. Two newly
rejected forms were mis-translated before: the inferred-mutex re-entry
deadlocked at run time (decision 6), and `defer Unlock` in a nested
block released early (decision 7). Generated signatures of
`//gbc:locked` methods gain a parameter (they cannot be method values or
satisfy interfaces, decision 5).

## Unresolved questions

* A borrowing struct declared without a value (left to a later plan).
* A `//gbc:locked` helper returning a pointer or sub-slice into the
  data it guards: the result would borrow the caller's guard, which no
  Go form states; it stays an owning pointer and is rejected
  (`testdata/translate/fail/locked_result.go`).
* Whether decision 6 should also cover explicit `Lock` calls on the same
  receiver (Go deadlocks there too; not a divergence).
