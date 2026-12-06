# 0067 — Linked containers: list elements as handles

Status: implemented (M74, 2026-12-06; accepted under the human's
delegation the same day): container/list in T1-T2, container/ring in
T3. Plan:
M74-linked-containers. The human decided the soundness question
(2026-12-06, recorded in the plan): the List and the Ring own their
nodes in an arena; `*list.Element` becomes a handle (an index, a
generation counter and the owning list's identity); a stale handle, or
a handle used with another list, never touches memory it should not:
it is a run-time check; no `rc`/`weak`, no runtime changes. Builds on
0001 (ownership, borrows), 0005 (interfaces), 0014 (standard library),
0016 (translator), 0057 (library types presented to Go programs
differently from Go's declarations).

## Motivation

`container/list` and `container/ring` are doubly linked: every Go
element points at its neighbours and at its list, and Go programs keep
`*Element` pointers in maps and structs (the LRU cache is the
canonical use) while the list changes. Single ownership forbids the
cycles, and the shared alternative (`rc[cell[T]]` with weak back
links, `//gbc:shared`) was ruled out by the human. This is the first
library type whose Go pointers become handles: plain data naming a
slot of an arena that the container owns.

## Decisions

### 1. Representation

```go
//go:build gbc

package list

// Element is a handle: plain data, copied freely; the zero Element
// is Go's nil *Element.
type Element struct {
	list uint64 // the identity of the list it was made by (0: nil)
	idx  int32  // its slot in that list's arena
	gen  uint32 // the slot's generation when it was made
}

type node struct {
	value      any
	next, prev int32 // slots; 0 is the sentinel (Go's l.root)
	gen        uint32
	state      uint8 // free, linked, detached
}

type List struct {
	id    uint64  // unique per process, assigned lazily (0: zero List)
	nodes []node  // nodes[0] is the sentinel
	free  ...     // free slots, reused oldest first
	len   int
}
```

* A list's identity comes from a package-level atomic counter, given
  at the first insertion (Go's lazy `lazyInit`: the zero `List` is an
  empty list) and replaced by `Init`. Identities are never reused.
* A slot's generation is bumped when the slot is reused; a slot whose
  generation reached the maximum is retired (never reused), so a
  stale handle can never match a newer element.
* Every operation on a handle checks, in this order: the handle's
  list identity equals the list's, the index is inside the arena, the
  slot's generation equals the handle's. Only then is the slot read.
  There is no pointer in a handle, so a stale handle can at worst name
  a slot of the right arena that a check then rejects.

### 2. Go's API, presented to Go programs

Go programs keep writing Go: `*list.List`, `*list.Element`, `l :=
list.New()`, `l.PushBack(v)`, `for e := l.Front(); e != nil; e =
e.Next()`, `e.Value`, `e.Value = v`, `l.Remove(e)`. The translator maps
them onto the GBC package:

| Go | GBC |
|---|---|
| `*list.List`, `list.New()` | `list.List` (an owned value; a pointer parameter borrows it, as other library pointers, 0016) |
| `*list.Element` | `list.Element` (a Copy handle) |
| `e == nil`, `e != nil` | `e.IsNil()`, `!e.IsNil()` |
| `e == f`, `e != f` | `e.Equal(f)`, `!e.Equal(f)` |
| `nil` as a `*list.Element` | `list.Element{}` |
| `e.Next()`, `e.Prev()` | `L.Next(e)`, `L.Prev(e)` |
| `e.Value` read | `L.Value(e)` (`ref[any]`, a shared borrow of `L`) |
| `e.Value` written through (`e.Value.(*T).f = x`, a variable bound to `e.Value.(*T)` and written) | `L.ValueMut(e)` (`mut[any]`) |
| `e.Value = x` | `L.SetValue(e, x)` (moves `x` in, destroys the old value) |
| `l.Remove(e)` as a statement | `l.Detach(e)` (decision 4) |
| `v := l.Remove(e)` (result used) | `l.Remove(e)` (moves the value out) |

`L` is the list the element belongs to. A handle cannot reach its list
(it holds no pointer), so the translator finds `L` in the function
(decision 3). GBC programs call the GBC methods directly.

### 3. Which list an element belongs to

For a `*list.Element` expression `x` whose `Next`, `Prev` or `Value`
is used, the translator looks for its list in the enclosing function:

1. `x` is `L.Front()`, `L.Back()`, `L.PushBack(..)`, `L.PushFront(..)`,
   `L.InsertBefore(..)`, `L.InsertAfter(..)`: `L`.
2. `x` is `y.Next()` or `y.Prev()`: `y`'s list.
3. `x` is a local variable or parameter: the values assigned to it
   (rules 1-2; `v = v.Next()` adds nothing) name its list; when none
   does (a map element, a parameter), the list methods it is passed to
   (`L.Remove(v)`, `L.MoveToFront(v)`, `L.InsertBefore(x, v)`, ...)
   do. Where it was made wins: passing an element of `m` to `l`'s
   methods is Go's no-op and does not make it `l`'s. All must name the
   same `L`.
4. Otherwise (a map element, a field, a parameter never passed to a
   list method): the only list in reach, a receiver's single
   `*list.List`/`list.List` field (`c.ll` for a method of `c` whose type
   has exactly one list field) or the function's single list-typed
   local or parameter.

`L` must be an identifier or a selector chain of identifiers (`l`,
`c.ll`, `s.lists.free`); it is written at the use. Two different lists
for one element, or none, is a translate error naming the element
("cannot tell which list e belongs to"). A wrong choice is not a
soundness problem: the identity check (decision 1) turns it into a
run-time panic, never into another list's memory.

### 4. Values move in and out

* `PushBack(v)`, `PushFront(v)`, `InsertBefore(v, mark)`,
  `InsertAfter(v, mark)`, `SetValue(e, v)` take ownership of `v` (an
  owned `any`; numbers and strings are boxed as for any interface).
* `v := l.Remove(e)` moves the value out of the slot (GBC's
  `Remove(e) any`); the slot keeps a nil value.
* Go keeps a removed element's `Value`, and programs read it after
  `Remove` (the LRU eviction: `c.ll.Remove(e); kv :=
  e.Value.(*entry); delete(c.cache, kv.key)`). A `Remove` whose result
  is not used becomes `Detach(e)`: the element leaves the list, its
  slot keeps the value (readable through the handle, as in Go) until
  the slot is reused or the list is destroyed or `Init`ed. Freed slots
  are reused oldest first, so a handle stays readable as long as the
  list has not since grown back by the number of slots freed after it.
* Reading `e.Value` borrows the list (`ref[any]`, or `mut[any]` when
  written through): while the borrow lives, the list cannot be changed
  (decision 9, rejected examples).
* A list destroys its values when it is destroyed or `Init`ed.

### 5. Handles are plain data

`Element` is Copy: assigning it, storing it in a map or a struct,
passing it and returning it copy it, and nothing about the list
changes. `map[string]*list.Element` is `map[string]list.Element`.
Handles have no destructor and own nothing.

### 6. Stale and foreign handles

Go never misbehaves with a removed element: it is a detached object
whose `list` field is nil. GBC reproduces Go's result wherever it does
not need the element's old value, and panics where it does:

| Operation | Go | GBC: removed, slot not reused | GBC: slot reused, or element of another list (or of the list before `Init`) |
|---|---|---|---|
| `e.Next()`, `e.Prev()` | nil | nil | nil (Go's) |
| `e.Value` read | the old value | the old value | **panic** `list: element used after its slot was reused` / `list: element of another list` |
| `e.Value = x` | sets the detached element | sets it (destroyed with the slot) | **panic** (same messages) |
| `l.Remove(e)` as a statement | no-op | no-op | no-op (Go's) |
| `v := l.Remove(e)` | returns `e.Value` | returns the old value (moved out) | **panic** |
| `MoveToFront/Back(e)`, `MoveBefore/After(e, mark)` with `e` or `mark` not in `l` | no-op | no-op | no-op (Go's) |
| `InsertBefore/After(v, mark)` with `mark` not in `l` | nil (`v` dropped) | nil, `v` destroyed | nil, `v` destroyed |

The two GBC-only panics are where Go would return a value GBC no
longer has (the slot was reused) or that lives in another list the
translator's choice (decision 3) did not name. The identity also
catches Go's one silent misbehaviour: `l.Init()` on a non-empty list
leaves Go's old elements pointing into the reset list (`e.Next()`
returns elements of the old chain); in GBC `Init` gives the list a new
identity, so old handles become foreign (nil, no-op, panic for their
value).

### 7. Iteration while mutating

```go
for e := l.Front(); e != nil; {
	next := e.Next()
	l.Remove(e)
	e = next
}
```

works as in Go: `next` is a copied handle, `Remove` (a statement:
`Detach`) does not touch it, and `L.Next(e)` of a removed element
returns nil as Go's does, so the common mistaken form `for e :=
l.Front(); e != nil; e = e.Next() { l.Remove(e) }` stops after the
first element, as in Go.

### 8. The rest of List's API

* `Len`, `Front`, `Back`, `InsertBefore`, `InsertAfter`, `MoveToFront`,
  `MoveToBack`, `MoveBefore`, `MoveAfter`: Go's semantics through
  slots, including Go's no-ops when `e == mark` or an element is not
  in the list.
* `PushBackList(other)`, `PushFrontList(other)` insert **copies** of
  `other`'s values (Go copies the interface values, sharing what they
  point at). A GBC `any` cannot be cloned in general, so values whose
  dynamic type is a boolean, number or string are copied and any other
  value panics: `list: PushBackList copies only booleans, numbers and
  strings`. `l.PushBackList(l)` (Go: the list doubled) borrows `l`
  mutably and shared at once: rejected by the borrow checker.
* `Init()` returns nothing in GBC (Go returns `l` for chaining); the
  translator keeps `l.Init()` as a statement and `list.New().Init()` as
  `list.New()`; another use of its result is rejected.
* Go's `Element` exports no way to reach its list (its `list` field
  is unexported), so nothing else of Go's API needs the list from a
  handle.

### 9. Ring

A Go `*ring.Ring` is both an element and the whole ring; nothing else
owns the ring. In GBC the `ring.Ring` value owns the ring's arena and
holds a cursor (the element Go's pointer names):

| Go | GBC |
|---|---|
| `ring.New(n)` | `ring.New(n)` (n ≤ 0: the nil ring) |
| `r == nil`, `r != nil` | `r.IsNil()`, `!r.IsNil()` |
| `r = r.Next()`, `r.Prev()`, `r.Move(n)` | the same: they **consume** `r` and return the ring with its cursor moved (`func (r Ring) Next() Ring`) |
| `r.Value` read / written through | `r.Value()` (`ref[any]`) / `r.ValueMut()` |
| `r.Value = x` | `r.SetValue(x)` |
| `r.Len()`, `r.Do(f)` | the same; `Do`'s callback borrows each value (`func(ref[any])`) |
| `r.Link(s)` | consumes `r` and `s` (two different rings: GBC has no second handle into one ring) and returns the joined ring with its cursor at Go's result (`r.Next()` before linking) |
| `r.Unlink(n)` | removes the `n` elements after the cursor into a new ring it returns (owned); `n % r.Len() == 0` removes nothing and returns the nil ring (Go: `r.Next()`, a pointer into `r`) |
| `var r ring.Ring` | a one-element ring with a nil value (Go's zero Ring) |

Since a ring has one owner, Go code holding two pointers into one ring
(`p := r.Next()` while `r` is still used, `for p := r.Next(); p != r;
p = p.Next()`, `r.Link(r.Move(2))`) is rejected: "r is used after it
was moved" for the second handle, the comparison as a comparison of
non-handles. `Do` covers the walking loop.

### 10. Packages and files

Both packages are written in Go under `stdlib/gosrc/container/{list,
ring}` with `//gbc:` directives and lowered (0014). Neither is Go's
source: Go's pointer structure is the thing GBC replaces, so each
file's package comment records the divergence (as flate's, M71).

## Examples

Accepted (Go input; each prints what `go run` prints):

```go
// An LRU cache: elements in a map, values read and written through the
// list, the eviction reading a removed element's value.
type entry struct {
	key   string
	value int
}

type Cache struct {
	max   int
	ll    *list.List
	items map[string]*list.Element
}

func (c *Cache) Get(key string) (int, bool) {
	if e, ok := c.items[key]; ok {
		c.ll.MoveToFront(e)        // e's list: c.ll (rule 3)
		return e.Value.(*entry).value, true // c.ll.Value(e)
	}
	return 0, false
}

func (c *Cache) Add(key string, value int) {
	if e, ok := c.items[key]; ok {
		c.ll.MoveToFront(e)
		e.Value.(*entry).value = value // c.ll.ValueMut(e)
		return
	}
	c.items[key] = c.ll.PushFront(&entry{key, value})
	if c.ll.Len() > c.max {
		last := c.ll.Back()
		c.ll.Remove(last)              // Detach: the value stays readable
		delete(c.items, last.Value.(*entry).key)
	}
}
```

```go
// Removing while iterating; e.Next() of a removed element is nil.
for e := l.Front(); e != nil; {
	next := e.Next()
	if e.Value.(int)%2 == 0 {
		l.Remove(e)
	}
	e = next
}
```

```go
// A ring walked by moving its cursor.
r := ring.New(5)
for i := 0; i < r.Len(); i++ {
	r.Value = i
	r = r.Next()
}
r.Do(func(p any) { fmt.Println(p.(int)) })
```

Rejected:

```go
ent := e.Value.(*entry)  // borrows l
l.PushBack(2)            // error: cannot borrow l as mutable because it is also borrowed as immutable
fmt.Println(ent.key)
```

```go
func show(e *list.Element) { fmt.Println(e.Value) } // error: cannot tell which list e belongs to
```

```go
l.PushBackList(l) // error: cannot borrow l as shared because it is also borrowed as mutable
```

```go
p := r.Next()
fmt.Println(r.Len(), p.Value) // error: r is used after it was moved
```

Run-time panics (Go returns a value here; GBC no longer has it):

```go
e := l.PushBack(1)
l.Remove(e)
l.PushBack(2)        // reuses e's slot
fmt.Println(e.Value) // panic: list: element used after its slot was reused
```

## Ownership invariants

* A list owns its nodes and their values; a value is destroyed exactly
  once: moved out by `Remove`, replaced by `SetValue`, or destroyed
  with its slot (reuse, `Init`, the list's destruction).
* A handle owns nothing and points at nothing; reaching a value
  through it borrows the list (`ref`/`mut`), so the borrow checker
  forbids changing the list while a value borrowed from it is used,
  and the arena's reallocation cannot leave a dangling borrow.
* Every handle access checks identity, bounds and generation before
  reading a slot; all checks failing lead to Go's result or a panic,
  never to an unchecked read. The library holds no unsafe code and no
  extern.
* A `ring.Ring` has one owner; cursor moves consume it, so there is
  never a second name for one ring.
* Lists and rings are `Send` when their values are (an owned `any` is);
  sharing one between goroutines needs a mutex, as any owned value.

## Compatibility impact

* Go programs using `container/list` translate when each element's
  list can be found (decision 3); the diagnostics name the element
  otherwise. Programs reading a removed element's value after its slot
  was reused, `PushBackList` of non-basic values,
  aliasing ring pointers, differ or are rejected (docs/limitations.md).
* A removed (detached) element's value lives until its slot is reused,
  `Init` or the list's destruction (Go: until the program drops the
  element): memory held by values of removed elements is bounded by
  the list's largest length.
* No change to the language, the checker or the runtime.

## Unresolved questions

* Elements passed to helper functions without their list: a directive
  naming the list (`//gbc:list`), or passing the list explicitly. Left
  until a corpus program needs it.
* Rings with several live pointers (Go's `p != r` walks): a handle
  form for rings with a separate owner. Left until needed.
