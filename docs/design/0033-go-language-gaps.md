# 0033 — Local types, keyed literals, new(expr), errors.AsType, clear

Status: implemented (M38, 2026-11-21). Builds on 0001 (ownership), 0023 (generics),
0028 (error wrapping). Iterators are 0034.

## Motivation

Go by Example (M37's corpus) uses five Go features GBC rejects:

| Go | GBC today | Examples |
|---|---|---|
| `type Person struct{...}` inside a function | "local type declaration (declare types at package level) is not supported" | sorting-by-functions, struct-embedding |
| `[...]int{100, 3: 400, 500}`, `[]string{2: "c"}` | "indexed elements in slice/array literals is not supported" | arrays |
| `p := new(42)` (Go 1.26) | "42 is not a type" | pointers |
| `ae, ok := errors.AsType[*argError](err)` (Go 1.26) | "errors.AsType can only be called directly" | custom-errors, spawning-processes |
| `clear(m)`, `clear(s)` | "undefined: clear" | maps |

## Decisions

Taken in the 2026-11-21 planning session (local types in the compiler).

1. **Local type declarations.** `type T ...` (and `type T = ...`) is
   allowed in any block. Scope is Go's: from the declaration to the end
   of the block. A local type may use the enclosing function's type
   parameters; as in Go it cannot have methods (so it implements only
   interfaces with no methods, or none). Implementation: hoisted to a
   package-level type with a unique internal name (instantiated with the
   enclosing type parameters when it uses them); diagnostics and `%T`
   print the source name as Go does (`main.Person`). Two local types
   with the same name in different blocks are different types.
2. **Keyed array and slice literals.** `[N]T{...}`, `[...]T{...}` and
   `[]T{...}` accept `index: value` elements with Go's rules (constant
   non-negative indexes, no duplicates, the next unkeyed element follows
   the previous index, `[...]`/slice length = highest index + 1).
   Elements are evaluated and moved in source order. Positions not given
   get the element type's zero value; if the element type has none
   (0001: `func`, references, views, type parameters without a zero
   value) a literal with gaps is rejected ("element type T has no zero
   value; give every index").
3. **`new(expr)`.** `new(v)` with a value operand allocates a box
   initialized with `v` (moved; copied if Copy) and has type `*T`, `T`
   being `v`'s type (an untyped constant takes its default type:
   `new(42)` is `*int`). `new(T)` is unchanged.
4. **`errors.AsType`.** `errors.AsType[E](err ref[error]) (ref[E],
   bool)` is the same function as 0028's `errors.As[E]`, under Go 1.26's
   name; it can be called anywhere a function returning a borrow of
   `err` can. The translator maps Go's `errors.AsType[*T](err)` to
   `errors.AsType[T](&err)` (Go's type argument is the pointer type,
   GBC's the boxed type).
5. **`clear`.** `clear(m)` on a map (through `mut`) destroys every entry,
   keeping the map; `clear(s)` on a slice or `mutview` destroys each
   element and stores the zero value (rejected for element types
   without a zero value, as decision 2); `clear` on a nil map or slice
   does nothing.

## Accepted examples

Go (since M53):

```go
type argError struct{ arg int }

func (e *argError) Error() string { return fmt.Sprint(e.arg, " bad") }

func f(n int) (int, error) { return 0, &argError{n} }

func main() {
	type Person struct {
		name string
		age  int
	}
	people := []Person{{"Jax", 37}, {"TJ", 25}}
	slices.SortFunc(people, func(a, b Person) int { return cmp.Compare(a.age, b.age) })
	fmt.Printf("%T\n", people[0]) // main.Person

	b := [...]int{100, 3: 400, 500} // [100 0 0 400 500]
	names := []string{2: "c"}       // ["" "" "c"]
	p := new(42)                    // *int
	*p++
	fmt.Println(people, b, len(names), *p)

	_, err := f(42)
	if ae, ok := errors.AsType[*argError](err); ok {
		fmt.Println(ae.arg) // 42
	}
	m := map[string]int{"k1": 7}
	clear(m)
	fmt.Println(len(m)) // 0
}
```

`gbc run` prints what `go run` prints. In the inferred form (`gbc
translate -emit-gbc`) the comparison takes `func(a ref[Person], b
ref[Person]) int`, the sort `mut(people[:])`, the assertion
`errors.AsType[argError](&err)` and the clear `clear(mut(m))`. A local
generic type holding a reference uses the escape-hatch dialect (a
`//go:build gbc` file):

```go
//go:build gbc

func Map[T, U any](xs view[T], f func(ref[T]) U) []U {
	type pair struct{ in ref[T]; out U } // uses T: hoisted generic
	...
}
```

## Rejected examples

```go
func main() {
	type T struct{ x int }
	func (t T) M() {}                // syntax error, as in Go: no methods on local types
}

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() {}

rs := [3]Res{1: {"b"}}             // Res has Drop: main.go:11:8: error[translate]: cannot translate: element type Res has no zero value; give every index
a := [2]int{0: 1, 0: 2}            // error: duplicate index 0 in array literal (Go's message)

var rs []Res
clear(rs)                          // error: element type Res has no zero value
```

## Ownership invariants

* Local types are ordinary types after hoisting: same Copy/Drop/Send/
  Sync computation.
* A keyed literal initializes every element exactly once (given or zero)
  before the value exists; no element is read before it is written.
* `new(v)` moves `v` into the box: the usual move rules apply.
* `clear` destroys the old elements before the zero values exist; the
  map or slice is borrowed exclusively for the call.

## Compatibility impact

Accepts programs rejected today; no accepted program changes meaning.
The "local type declaration" and "indexed elements" diagnostics are
removed; their fail fixtures become run fixtures.

## Tests

Run fixtures (`// gocompat` where Go-shaped) for every accepted example,
including generic local types, shadowing of a package-level type by a
local one, keyed literals of owned elements (strings, boxes) with gaps,
`clear` on maps and slices of owned values under `-leakcheck`; fail
fixtures for the rejected examples. Go by Example: arrays,
sorting-by-functions, struct-embedding, pointers, custom-errors, maps.

## Implementation notes

* Decision 1 (M38 T1): `checker.localType` declares a `TypeName` in the
  block scope when the declaration is reached (so the type may refer to
  itself, and later declarations are not visible: Go's scope), with
  `TScope` = the block scope for resolving its underlying type, and
  registers it in `Info.TypeNames` like a package-level type: nothing
  after the checker distinguishes local types. Its internal name is
  unique in the package (`Person·2` when `Person` is taken; `·` cannot
  occur in a Go identifier); `GoName` (`%T`) prints the source name plus
  the enclosing instance's type arguments (`main.pair[int]`), and
  diagnostics drop the suffix (`diag.List.Add`). A generic function's
  body is checked per instance, so each instance has its own local
  type. Local types in generic methods using the receiver's type
  parameters work (the first unresolved question below).
* Decision 2 (M38 T2): `checker.listLit` computes each element's index
  (`Info.LitIndex`, only for literals with keys) and a `[...]` array's
  length; the IR evaluates the elements in source order into an
  `Aggregate` whose operands are in index order, zero values in the
  gaps. A panic while the literal is built destroys the elements built
  so far (they are temporaries of the statement). `func` values and
  views cannot be array elements in GBC at all, so the element types
  without a zero value that reach the gap rule are structs with `Drop`
  and type parameters.
* Decisions 3-5 (M38 T3): `new` checks its operand with `c.expr`; a
  value operand (not `TypeExpr`) gives `newbox` of the moved value.
  `errors.AsType` is accepted by `errorsAsCall1` next to `As` (same
  rewrite). `clear` is a built-in whose argument must be `mut[map]`,
  `mut[[]T]` or `mutview[T]` (`clear(m)` without `mut` is a mutability
  error that suggests `clear(mut(m))`); codegen emits `gbc_mclear_*`
  (drop live entries, free, re-make an empty map) and `gbc_vclear_*`
  (drop elements, zero the bytes).

## Unresolved questions

* Local types inside generic *methods* referencing the receiver's type
  parameters: covered by decision 1's hoisting, confirm in T1.
* `clear` on a map being ranged over: Go allows it; GBC's range borrows
  the map, so it is rejected; acceptable.
