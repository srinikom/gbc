# 0012 — Shared ownership: `rc[T]`, `weak[T]`, `cell[T]`, `arc[T]`

Status: implemented (M12.2). Builds on 0001 (ownership), 0010/0011 (Send,
Sync, mutexes).

## Motivation

Single ownership cannot express data with no single owner that outlives
the others: graphs and DAGs, shared immutable configuration held by many
long-lived objects, caches handing out entries, observers, persistent data
structures. Go programs alias pointers freely (two structs pointing at one
`*Node`); without shared ownership the M14 translator must prove one
pointer is the owner or give up. AGENTS.md: shared ownership must not be
introduced silently, and its cost, cycle behavior and thread-safety
contract must be explicit. These types are that explicit form.

## `rc[T]`: shared, single-threaded

User code (Go since M53) states sharing with directives on the type
(0040, M48 T8-T10): `//gbc:shared` makes `*T` an `rc[cell[T]]`,
`//gbc:weak` on a back pointer makes it a `weak[cell[T]]` (and the type
shared), and `//gbc:shared sync` makes `*T` an `arc[mutex[T]]` for
values that reach goroutines.

```go
type Node struct { // shared: inferred from //gbc:weak
	name     string
	children []*Node
	//gbc:weak
	parent *Node // a back pointer: weak, so the cycle does not leak
}

func main() {
	root := &Node{name: "root"}
	kid := &Node{name: "kid", parent: root}
	root.children = append(root.children, kid) // root and kid share kid
	kid.name = "child"
	fmt.Println(root.children[0].name, kid.parent.name) // child root
}
```

`gbc translate -emit-gbc` prints the inferred form: every statement
borrows the cell for that statement only.

```go
type Node struct {
	name     string
	children []rc[cell[Node]]
	//gbc:weak
	parent weak[cell[Node]]
}

func main() {
	root := rc(cell(Node{name: "root"}))
	kid := rc(cell(Node{name: "kid", parent: weak(root)}))
	_r := root.BorrowMut()
	_r.children = append(_r.children, clone(kid))
	_r.Release()
	_r2 := kid.BorrowMut()
	_r2.name = "child"
	_r2.Release()
	fmt.Println(root.Borrow().children[0].Borrow().name, _weak_Node(&kid.Borrow().parent).Borrow().name)
}
```

Without a directive the pointer has one owner, and the program above
(without `parent`) is rejected where it uses `kid` after storing it:

```
main.go:14:13: error[translate]: cannot translate: cannot assign to kid.name: kid was moved or is uninitialized
```

The rules below are stated in the GBC form; the escape-hatch dialect (a
`//go:build gbc` file) writes it by hand, and only there are guards
held across statements (`g := root.BorrowMut()`) and `cell` without
`rc` available (docs/limitations.md):

```go
type Node struct {
	name     string
	children []rc[cell[Node]]
	parent   weak[cell[Node]]
}

root := rc(cell(Node{name: "root"}))
kid := rc(cell(Node{name: "kid", parent: weak(root)}))
g := root.BorrowMut()           // one exclusive guard for the update
g.children = append(g.children, clone(kid))
```

* `rc(v)` moves `v` into a heap block with two counts and returns a
  handle. `clone(r)` returns another handle to the same value (strong
  count + 1); it never copies the value (`clone(*r)` does, when `T` is
  cloneable). Destroying a handle decrements the count; destroying the
  last handle destroys the value.
* Handles are owned values: they move like boxes (assignment and argument
  passing move; use `clone` to share).
* **Read-only access**: `r.f`, `r.M()` (methods with `ref` or Copy
  by-value receivers), `*r` (reads; Copy values), `&r.f` / `&*r` (shared
  borrows that borrow the handle `r`). Assignment, `mut(...)`, mutating
  methods and moves out of `*r` are rejected: other handles may be
  reading. Mutation goes through `cell[T]` (below) or `mutex[T]`.
* The zero value is a nil handle (`var r rc[T]`, struct fields), as with
  Go pointers; `r == nil` / `r != nil` test it; dereferencing nil panics
  with Go's nil-dereference message.
* **Cost**: one heap allocation per `rc(v)`, a non-atomic increment per
  `clone`, a decrement and test per destruction.

## `weak[T]`: non-owning handles and cycles

* `weak(r)` (with `r` an `rc[T]`, borrowed shared) returns a `weak[T]`
  that does not keep the value alive. `w.Upgrade()` returns
  `(rc[T], bool)`: a new strong handle and true while some strong handle
  exists, nil and false after the value was destroyed. `clone(w)` copies
  a weak handle. The zero `weak[T]` upgrades to false.
* The heap block is freed when no strong and no weak handle remains; the
  value is destroyed earlier, with the last strong handle.
* **Cycles leak.** A cycle of strong handles (a parent and child pointing
  at each other with `rc`) is never destroyed. There is no cycle
  collector — it would be a tracing collector. Back edges (parents,
  observers) must be `weak`. The leak checker (`-leakcheck`) reports
  leaked cycles in tests.

## `cell[T]`: checked mutation of shared values

* `cell(v)` (or the zero `cell[T]`) holds a `T` and a borrow flag.
  `c.Borrow()` returns a shared guard (`cellref[T]`, used like a
  `ref[T]`), `c.BorrowMut()` an exclusive guard (`cellmut[T]`, used like a
  `mut[T]`); both need only a shared borrow of `c`, so they work through
  `rc[cell[T]]`.
* The rules of borrowing are checked **at run time**: `BorrowMut` while any
  guard of the same cell is live panics with `cell already borrowed`;
  `Borrow` while an exclusive guard is live panics with
  `cell already mutably borrowed`. Guards release their borrow when
  destroyed (scope end, early return, unwinding) or by `g.Release()`.
  Statement temporaries are destroyed at the end of the statement, so
  `n.BorrowMut().count++` holds the borrow only for that statement.
* `cell[T]` moves like a struct; it is not Copy or cloneable. It is Send
  when `T` is, never Sync (two goroutines could check the flag at once):
  use `mutex[T]` across goroutines.

## `arc[T]`: shared across goroutines

```go
//gbc:shared sync
type Counter struct{ n int }

func main() {
	c := &Counter{}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.n++ // each statement locks
		}()
	}
	wg.Wait()
	fmt.Println(c.n) // 4
}
```

lowers (`gbc translate -emit-gbc`) to `c := arc(mutex(Counter{}))`, a
`wg.Go` literal per goroutine, and `_r := c.LockChecked(); _r.n++;
_r.Unlock()` for each statement.

* As `rc[T]` with atomic counts; Send and Sync iff `T` is Send and Sync.
  `arc[mutex[T]]` is shared mutable state for goroutines started with
  `go` (scoped `wg.Go` goroutines can simply borrow a `mutex[T]`).
* No `weak` for `arc` in M12.2.
* `m.LockChecked()` (M48 T9) locks a `mutex[T]` like `m.Lock()` and
  returns the same guard, but panics with `mutex already locked by this
  goroutine` when the calling goroutine already holds `m` through
  `LockChecked`, where `Lock` would deadlock. The mutex records the
  owner only for `LockChecked` (one relaxed store per lock, and per
  unlock for every mutex). The translator uses it for `//gbc:shared
  sync` types (0040). Design: 0042.

## Send and Sync

`rc[T]` and `weak[T]` are neither Send nor Sync: their counts are not
atomic. Because the types `*func(...)` and interfaces do not say what
they hold, **values that are not Send cannot be captured by owning
closures or converted to interface values** (otherwise `go f()` could
smuggle an `rc` to another thread). Use `arc` there. Interface values
are Sync too, so their dynamic values must also be Sync (no `cell`;
2026-11-22).

## Destruction order and representation

* A handle is a `T*` to the value inside a block
  `{ int64 strong; int64 weak; T v; }` (so dereferencing is a plain
  pointer access, like boxes); the weak count includes one reference held
  collectively by the strong handles, so the block cannot be freed while
  the value is being destroyed (a value holding a weak handle to itself).
* Destroying the last strong handle destroys the value immediately, at the
  point where that handle is destroyed (scope end, reassignment,
  unwinding) — deterministic, but it depends on which handle goes last.
* `cell[T]` is `{ int64 flag; T v; }`; guards are `T*` and find the flag
  with `offsetof`.

## Implementation and verification

* Types and checks share the M12.1 code (`internal/types/sync.go`,
  `internal/ir/lower_sync.go`, `internal/codegen/sync.go`). `rc`/`arc`
  dereferences are nil-checked like boxes and treated as owned paths by
  the borrow checker (borrows of shared data borrow the handle);
  mutation and moves through them are rejected there.
* Fixtures: `testdata/run/shared*.go` and
  `testdata/gbcsyntax/run/shared*.go` (shared configuration, last-handle
  destruction observed through `weak`, a tree with weak parent links and
  its destruction order, shared `cell` counters, run-time borrow
  conflicts recovered, nil handles, a strong cycle reported by the leak
  checker with status 3, `arc` fan-out to `go` goroutines),
  `testdata/fail/shared*.go`, `testdata/gbcsyntax/fail/shared*.go`.
* Known limitation: destroying a long chain of handles (a list of a
  million nodes each holding the next) recurses in the generated
  destructors and can overflow the C stack, as for boxes.

## Unresolved questions

* `weak` handles for `arc`; `arc[cell]`-like atomic cells (use `mutex`).
* Pointer identity (`same(a, b)`) for translated `p == q` comparisons:
  resolved by 0073 decision 5 (M97 T4) without a builtin: `==` and `!=`
  on two `rc` or `arc` handles of one type compare identity.
* Send-marked owning closure and interface types to lift the capture
  restriction.
* Consuming a unique handle (`rc` → value when the count is 1).
