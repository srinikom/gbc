# 0018 — Labels, `goto` and `fallthrough`

Status: implemented (M16). Builds on 0001 (cleanup on every exit path),
0009 (unwinding).

## Motivation

Go programs use labeled `break`/`continue` to leave nested loops, `goto`
in state machines and generated code, and `fallthrough` in switches. GBC
rejected all of them. None of them is a memory-safety question: the
borrow checker and drop elaboration already work on a control-flow graph,
so the work is giving each jump the right cleanup.

## Semantics

The syntax and static rules are Go's:

* A label is scoped to its function body (function literals have their
  own). Duplicate labels and unused labels are errors.
* `break L` needs `L` to label an enclosing `for`, `range`, `switch`,
  type switch or `select`; `continue L` an enclosing `for` or `range`.
* `goto L` needs `L` in the same function, in a statement list that
  encloses the `goto` (no jumping into a block), and a forward `goto` may
  not skip a variable declaration in that list.
* `fallthrough` is allowed only as the last statement of a non-final
  clause of an expression switch.
* Terminating statements follow the specification: `goto` and
  `fallthrough` terminate, a labeled statement terminates if its
  statement does, and a `break L` inside a loop or switch makes it
  non-terminating.

### Cleanup

A jump leaves scopes, and every owned value in a scope it leaves is
destroyed, in reverse declaration order, before the jump — exactly as at
`break`, `continue` and `return` (0001 §4):

* `break L` / `continue L` destroy the locals of every scope between the
  branch and the labeled statement (for `continue`, including the loop
  body's).
* `goto L` destroys the locals of every scope deeper than the label's,
  and, for a backward jump, the locals the label's own block declared
  after the label. A forward `goto` cannot skip declarations, so it
  destroys nothing in the label's block.
* `fallthrough` destroys the clause's locals, then enters the next
  clause body (without testing its expressions).

Moved-out values are not destroyed again (drop elaboration zeroes moved
places). Panics raised by destructors during a jump unwind with the
deferred calls registered at the jump.

```go
func backward() {
	n := 0
top:
	x := T{fmt.Sprint("x", n)}
	{
		y := T{fmt.Sprint("y", n)}
		n++
		if n < 3 {
			goto top // destroys y, then x
		}
	}
}
```

### Borrows and moves

A backward `goto` makes a loop, and the borrow checker treats it as one:
a borrow used after the jump back conflicts with a write before it; a
value moved in the loop is "moved in a previous iteration".

```go
xs := []int{1}
r := &xs
n := 0
top:
	println(len(*r))
	xs = append(xs, n) // main.go:9:2: error[translate]: cannot translate: cannot assign to xs because it is borrowed; a view or borrow of xs is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
	n++
	if n < 3 {
		goto top
	}
```

### `defer` in a `goto` loop

A `defer` between a label and a backward `goto` to it runs once per pass,
which needs the dynamic deferred-call list of M20. It was rejected with
the "defer inside a loop" diagnostic until M20 lifted the restriction for
both kinds of loop (0022-defer-loops.md).

## Implementation

* `internal/types/labels.go`: a pass per function body before statement
  checking — label table, enclosing labeled statements for
  `break`/`continue`, statement-list paths for `goto` (enclosure and
  skipped declarations), `fallthrough` placement, defers in `goto`
  loops; `isTerminating` gained label awareness.
* `internal/ir/lower_labels.go`: each label owns a block; the builder
  records the scope chain (each scope and its local count) at the label
  and at each `goto`. A backward `goto` emits the cleanup and the jump at
  once; a forward one jumps to a trampoline block filled when the label
  is reached. Loop contexts carry their label, and switch contexts the
  next clause body for `fallthrough`.
* The translator (M14) passes labels and `goto` through.
* Range-over-func loops (M38, 0034): a labeled `break`/`continue` or a
  `goto` leaving the loop body records an exit code; the body returns
  false and the branch runs after the iterator returns. `break L` and
  `continue L` naming the range-over-func loop itself become the body's
  `return false` / `return true`.

## Tests

* `testdata/run/labels.go` (`// gocompat`: same output under Go):
  labeled break/continue out of nested loops, `select` and `switch`;
  `goto` loops and forward exits; `fallthrough` chains.
* `testdata/run/labels_drop.go`: destructor order on every kind of jump,
  values moved inside a `goto` loop, a panic inside a `goto` loop
  (deferred call, then destruction); leak check and ASan/UBSan clean.
* `testdata/gbcsyntax/fail/labels_types.go`: every label diagnostic.
* `testdata/fail/labels.go`: a borrow live across a backward `goto`,
  moves in `goto` and labeled-`continue` loops.

## Unresolved questions

None.
