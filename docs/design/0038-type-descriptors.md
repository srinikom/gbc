# 0038 — Struct tags, type descriptors, encoding and templates

Status: implemented (M42, 2026-12-05); accepted 2026-11-21, amended
2026-12-05 (delegated by the human): a public read-only `reflect`
(section "Amendment"). Implemented: decision 1 (M42 T1), A5 (T2), A1-A2
(T3), decision 4 encoding (T4) and decoding on A3 (T5), json/v2 and
slog's JSON values (T6), decision 5 `encoding/xml` (T7), decision 6
`text/template` with A6 (T8). A4 (public setters) decided by the human
(2026-12-05): an affine `MutValue`, design 0057 (plan M64). Not
provided: `Funcs` and the `call` builtin of decision 6 (no reflective
calls; docs/limitations.md). Builds on 0001, 0005 (interfaces and `any`),
0023 (generics), 0037 (utility packages).

## Motivation

`encoding/json`, `encoding/xml` and `text/template` read and build
values of arbitrary types by field name, which Go does with `reflect`.
GBC has no `reflect` and rejects struct tags ("struct tag is not
supported"). Go by Example's json, xml and text-templates fail; slog
(0037) also wants structured values.

## Decisions

Taken in the 2026-11-21 planning session.

1. **Struct tags** are legal syntax (Go's raw/interpreted string after a
   field) with Go's conventional `key:"value"` format; they have no
   effect on the type's identity beyond Go's rules (tags are part of
   struct type identity, as in Go).
2. **Type descriptors.** For every type that reaches a descriptor
   consumer (an argument of type `any` or `ref[any]`/`mut[any]` passed to
   a package that requests descriptors, marked in the stdlib with a
   `//gbc:descriptors` directive on the parameter), the compiler emits
   a read-only descriptor: kind; name and package; for structs the
   fields (name, exported, tag, offset, descriptor, embedded); element,
   key and value descriptors for slices, arrays, maps, boxes, `rc`; the
   method set's names for `fmt.Stringer`, `json.Marshaler`,
   `encoding.TextMarshaler` checks; and **thunks**: zero-value
   constructor (if the type has one), drop, clone (if cloneable),
   slice append, map insert/iterate, box allocate. Descriptors are
   emitted per instantiation of generic types and only for reachable
   types (code size).
3. **`internal/reflectlite` API** (stdlib-internal, not user-visible):
   walk a `ref[any]` (read), build into a `mut[any]` target (write),
   through the descriptor's thunks only. Writes go through the
   ownership operations the thunks implement (a field is dropped before
   it is overwritten; slices grow by append; boxes allocate), so the
   library cannot create aliasing or leaks. User code has no `reflect`
   (unresolved: a public subset later).
4. **`encoding/json` (v1)**: `Marshal`, `MarshalIndent`, `Unmarshal`,
   `Valid`, `Compact`, `Indent`, `NewEncoder`/`NewDecoder` (`Encode`,
   `Decode`, `SetIndent`), `RawMessage`, `Number`, `Marshaler`/
   `Unmarshaler`, tags (`name`, `omitempty`, `omitzero`, `string`,
   `-`), `map[string]any`/`[]any` decoding into owned dynamic values.
   Signatures: `Marshal(v ref[any]) ([]byte, error)`, `Unmarshal(data
   view[byte], v mut[any]) error` (the target is borrowed exclusively,
   not a pointer). **`encoding/json/v2`**: `Marshal`, `Unmarshal`,
   `MarshalWrite`, `UnmarshalRead` over the same engine with v2's
   defaults where they differ (case-sensitive names, nil slices as
   `[]`, …), enough for Go by Example; the corpus runs `go run` for
   json with `GOEXPERIMENT=jsonv2`.
5. **`encoding/xml`**: `Marshal`, `MarshalIndent`, `Unmarshal`,
   `Header`, `Name`, tags (`attr`, `chardata`, `innerxml`, `comment`,
   `omitempty`, `a>b` nesting).
6. **`text/template`**: Go's template language parsed at run time
   (`New`, `Parse`, `Must`, `Execute`, `Funcs` with borrowing/owning
   function values from 0032), evaluating field and map access, method
   calls with no arguments or arguments of descriptor-described types,
   `range`, `if`, `with`, pipelines, builtins (`len`, `index`, `printf`,
   comparison functions). `html/template` is out of scope.
7. **Translator**: maps Go's `json.Unmarshal(data, &v)` to
   `json.Unmarshal(data[:], mut(v))`, struct tags pass through, and
   `interface{}` decode targets become owned dynamic values.

## Accepted examples

Not implemented yet (M42 is queued): today `gbc run` rejects this
program ("cannot find package \"encoding/json\"", "struct tag is not
supported by GBC"). User code is Go (since M53); the output shown is `go
run`'s, which GBC must match:

```go
type response2 struct {
	Page   int      `json:"page"`
	Fruits []string `json:"fruits"`
}

type T struct{ f func() }

func main() {
	res := response2{Page: 1, Fruits: []string{"apple", "peach"}}
	b, _ := json.Marshal(&res)
	fmt.Println(string(b)) // {"page":1,"fruits":["apple","peach"]}
	var r2 response2
	if err := json.Unmarshal(b, &r2); err != nil {
		panic(err)
	}
	fmt.Println(r2.Fruits) // [apple peach]
	byt := []byte(`{"num":6.13}`)
	var dat map[string]any
	if err := json.Unmarshal(byt, &dat); err != nil {
		panic(err)
	}
	num := dat["num"].(float64)
	fmt.Println(num) // 6.13

	t1 := template.Must(template.New("t1").Parse("Value: {{.}}\n"))
	t1.Execute(os.Stdout, "some text") // Value: some text

	_, err := json.Marshal(&T{})
	fmt.Println(err) // json: unsupported type: func(), at run time as in Go
}
```

The calls in the GBC form the translator produces (decision 7):

```go
b, _ := json.Marshal(&res)
if err := json.Unmarshal(b[:], mut(r2)); err != nil { ... }
json.Unmarshal(byt[:], mut(dat))
t1.Execute(mut(os.Stdout), &"some text")
```

## Rejected examples

In the escape-hatch dialect (a `//go:build gbc` file; Go input's
`&r2` is translated to `mut(r2)`):

```go
//go:build gbc

json.Unmarshal(b[:], &r2)     // error: Unmarshal needs mut[any] (borrow the target with mut(r2))
```

## Ownership invariants

* Descriptor thunks are generated by the compiler from the type's own
  ownership operations, so a value built or walked by reflectlite obeys
  the same move/drop rules as compiled code; no consumer can retain a
  borrow of the walked value past the call.
* Descriptors are immutable static data.

## Compatibility impact

Struct tags become accepted (they were rejected); everything else adds
packages. Binary size grows only for programs using descriptor
consumers.

## Tests

Differential tests against Go's json (v1, and v2 with GOEXPERIMENT),
xml and text/template over a corpus of types × values; fuzz targets for
`json.Unmarshal` (no crash, no leak, same accept/reject as Go) and the
template parser; `-leakcheck` on decode errors mid-value; `make
sanitize`. Go by Example: json, xml, text-templates.

## Unresolved questions

* A public `reflect` subset (TypeOf, ValueOf reads) built on descriptors:
  settled by the amendment (read-only; setters: decision needed, A4).
* `html/template` (escaping contexts) as a later milestone.
* Descriptor emission granularity: per package that requests them vs
  whole program (link-time) — settled by the amendment (A5).

## Amendment (2026-12-05, delegated)

Planning session for M42's re-scope (the human delegated the approval,
2026-12-05, except for soundness risks). The human re-scoped M42 to
provide a public, read-only `reflect` subset on the descriptors, which
reverses decision 3's "no public reflect". Decisions 1, 2, 4-7 stand;
decision 3 and the unresolved questions change as follows.

### Which calls are public (scoped by the corpus)

`reflect` blocks 13 corpus packages (219 errors, `docs/ecosystem.md`).
Counting the `reflect` calls of the corpus decoders and encoders
(non-test files; `toml`, `yaml.v3`, `mapstructure`, `go-querystring`,
`pflag`, `logfmt`, `samber/lo`) and of Go by Example's json:

| Group | Calls (corpus uses) | M42 |
|---|---|---|
| Inspect a type | `TypeOf` (30), `Type.Kind/Name/String/PkgPath/Elem/Key/Len/NumField/Field` (`StructField.Name/Tag/Type/Anonymous/PkgPath/Index`), `StructTag.Get/Lookup` | public |
| Read a value | `ValueOf` (62), `Value.Kind/Type/Elem/Field/FieldByName/NumField/Index/Len/Cap/IsNil/IsValid/IsZero/Int/Uint/Float/Bool/String/Interface/CanInterface/MapIndex/MapRange`, `MapIter`, `Indirect` | public; `MapKeys` (7) is not: a slice cannot hold borrowing values, `MapRange` replaces it |
| Write a value | `Set` (46), `SetString/SetInt/SetUint/SetFloat/SetBool` (36), `New` (38), `MakeMap/MakeSlice/SetMapIndex/SetLen/Append/Zero`, `Addr`, `CanSet/CanAddr` | **decision needed (soundness)**: not public in M42; the stdlib's encoders use an internal write path (below) |
| Other | `Implements`, `NumMethod`, `Convert`, `DeepEqual`, `MapOf/SliceOf/PtrTo`, `Method/Call`, `Pointer` | not provided (later, by corpus need) |

GBC has no `uintptr` or `unsafe.Pointer`: their `Kind` constants exist
and are never reported. `complex128` (M69, 0053) reports `Complex128`,
`float32` and `complex64` (M88, 0056) report `Float32` and
`Complex64`; `Value.Float` reads a `float32`; `Value.Complex` is not
provided.

### A1. `Type`: a handle to a static descriptor

`reflect.Type` is a struct holding the address of the type's reflection
data (static, immutable, emitted by the compiler). It cannot be forged
(its field is unexported; the zero `Type` is the nil `Type`) and never
dangles. Go's `Type` is an interface compared with `==`; GBC structs
have no `==`, so `t.Equal(u)` and `t.IsNil()` replace `t == u` and
`t == nil` in GBC syntax; Go source comparing types is reported
(listed in `docs/limitations.md`).

### A2. `Value[a]`: a shared borrow with the target's lifetime

```go
type Value[a lifetime] struct{ v ref[any, a]; flag int }
func ValueOf[a lifetime](i ref[any, a]) Value[a]
func (v Value[a]) Field(i int) Value[a]
func (v Value[a]) Index(i int) Value[a]
func (v Value[a]) Elem() Value[a]
func (v Value[a]) MapIndex(key ref[any]) Value[a]
func (v Value[a]) Interface() ref[any, a]
```

* A `Value` is a borrowed `any` (`{address, method table}`, 0005) plus
  Go's read-only flag. `ValueOf(&x)` borrows `x` shared for `a`; Go's
  `reflect.ValueOf(x)` translates to it (the parameter is `ref[any]`).
* Every `Value` derived from it (field, array or slice element, map key
  or value, pointee, an interface's dynamic value) points into memory
  *owned* by the borrowed value and has the same lifetime `a`. While any
  of them is live, the loan on `x` is live, so `x` cannot be written,
  moved or dropped: no slice can grow, no map can rehash, no box can be
  freed under a `Value`. A `Value` cannot outlive `x` (returning one
  made from a local is the usual "returns a reference to a local"
  error).
* Navigation follows ownership only: through `ref`/`mut` fields of
  borrowing structs (kind `Pointer`, read-only) too, since the loan's
  lifetime bounds theirs. `rc`, `arc`, `cell`, mutexes, atomics, views
  and closures are opaque (kind `Invalid`, or `Chan`/`Func` without
  navigation): reaching through them would bypass their run-time checks.
* **Interface() returns `ref[any, a]`, a borrow, never an owned copy**:
  no owned heap data is ever aliased. Go code that needs an owned value
  asserts and clones (`clone(*v.Interface().(T))`; for Copy types `*`
  suffices); an owning `Interface()` is not provided. `CanInterface` and
  the unexported-field panic follow Go.
* **No setters.** `Value` is Copy; a Copy value that could write would let
  two copies alias one mutable place: `e := v.Index(0); v.Set(other)`
  frees the slice `e` points into. `CanSet`/`CanAddr` report false.

### A3. Writes: internal, through `mut[any]` (decision 3, kept)

The encoders that build values (`json.Unmarshal`, later `xml`) write
through an exclusive borrow of the target, `mut[any, a]`, with
package-private externs over the same descriptors: `fieldMut(v mut[any,
a], i int) mut[any, a]`, `elemMut` (allocating a nil box), slice
resize/element, map insert-or-find, and typed setters (`setInt`,
`setString`, `setIface` only into the empty interface, ...). Each
navigation result reborrows its argument (Rust's `&mut` rules), so at
most one path to a place is usable at a time; a setter drops the old
value first; a slice shrinks by dropping its tail elements; only kinds
whose zero value is all zero bytes (no user `Drop`, no references) are
created (otherwise "json: cannot unmarshal into T: GBC cannot create a
value of this type"). Nothing writes through a `ref` field.

Implemented (M42 T5) as encoding/json's package-private externs
(runtime/gbc_std.h, "encoding/json's write path"; decode_gbc.go):
`wField`, `wIndex`, `wElem`, `wMapStr`/`wMapInt` (insert-or-find; an
existing entry's value is dropped and zeroed, as Go stores a fresh
value), `wSetLen`, `wZero`, `wSet{Int,Uint,Float,Bool,String,Bytes,Any}`
and the static-type queries. Type flags in the descriptor decide what may
be created (`GBC_RT_ZERO`: zero value all zero bytes, no user `Drop`) and
what is never written through or replaced (`GBC_RT_REF`: `ref`/`mut`
fields; json reports an `UnmarshalTypeError`). Two consequences of
borrowing the target rather than taking a pointer: `mut(a)` of an `any`
variable lends the value `a` holds, not the variable, so a nil `a` is
refused (`InvalidUnmarshalError`) and a non-nil one is decoded into in
place where Go replaces it; an `any` field is the empty interface itself
and is replaced, also when it holds a box Go would decode through.
*Changed by 0076 decision 1 (A) (the human, 2026-12-10, "lend the
slot"; M80 T2):* `mut(a)` of an `any` variable passed as a `mut[any]`
argument lends the variable itself (`kInterface`, as a field), so a nil
`a` gets the decoded value and a non-pointer one is replaced, as in Go;
an interface (variable or field) holding a non-nil pointer to a struct
or an array is decoded through it unless the value is `null` (Go's
`indirect`; `wHoldsPtr`, `wIfaceElem`). A boxed basic value (a `*int`
in an `any`) cannot be told from the value and is replaced.
Since M65 (0054 decision 5) `wMakeEmpty` stores an empty non-nil value:
decoding `[]` replaces a slice with `{GBC_EMPTY, 0, 0}` (Go's
`MakeSlice(t, 0, 0)`; the old elements are dropped) and an object
decoded into a nil map makes the map first (Go's `MakeMap`).

encoding/xml (M42 T7, decision 5) has its own package-private externs
(runtime/gbc_std.h, "encoding/xml's write path"; read_gbc.go) with the
same operations and rules, as thin wrappers over json's; it uses no map
or `any` setters (Go's xml skips `any` targets and has no maps). A
field reached through embedded boxes is prepared (nil boxes created
when allowed) and then reached again, so that at most one path to a
place is held at a time, as above.

### A4. Decision needed (soundness): public setters

Not decided under the delegation (recorded in M42's progress, Blockers):
whether to make the write path public and how. Options: (a) a separate
affine `MutValue[a]` made from `mut[any, a]`, whose navigation methods
take a `mut` receiver and return values reborrowing it, setters drop
the old value (A3's API, public; recommended); (b) Go's single `Value`
with a run-time `CanSet` flag (rejected: see A2, copies alias a mutable
place); (c) none. Until the human decides, the corpus decoders that need
`Set*`/`New`/`MakeMap` stay blocked.

**Decided (human, 2026-12-05): option (a).** The design is
[0057-reflect-mutvalue](0057-reflect-mutvalue.md) (accepted under the
delegation; plan M64-reflect-setters). `Value` stays the read-only Copy
handle of A2.

### A5. Descriptor granularity (unresolved question settled)

Whole-program, keyed on the package: when a program links `reflect`
(directly or through `encoding/json`), every dynamic-type descriptor
carries reflection data (`gbc_type.rt`: kind, names, size, fields with
tags and offsets, element/key method tables, map entry layout and
lookup/insert thunks, in-place destructor), generating the descriptors
of its component types; programs that do not link `reflect` get
`rt = NULL` and unchanged code (measured in M42 T2).

### A6. Method sets for `text/template` (decided 2026-12-05 under the delegation; implemented in M42 T8)

Decision 6 lets templates call methods. Reflection data gains a method
table only in programs that link `text/template` (A5's rule, keyed on
that package): for each named type, its methods callable from a template
that only reads, sorted by name: no parameters; a shared (`ref`)
receiver, or a value receiver of a Copy type (called on a copy); result
`T` or `(T, error)` where `T` holds no borrow. Each entry is a name and
a thunk that calls the method on the borrowed value and returns the
result as an owned `any` (and the error). Methods with parameters,
`mut` or consuming receivers, or borrowed results are not in the table:
a template naming one fails at execution with Go's "can't evaluate field"
error (docs/limitations.md). Nothing public is added to
`reflect` (no `Method`/`Call`).

As built (T8): the table is `gbc_rtype.methods` (`gbc_rmethod`: name,
flags, thunk; codegen `templateMethods`), filled only for named types
of programs that link `text/template`; a flag marks a method Go would
call on a value (a value receiver, or a Go value receiver lowered to
`ref` and marked `/*gbc:value*/`), the others need an addressable
receiver (reached through a pointer or a slice) as in Go. Package
`text/template` reaches it through package-private externs
(`methodFind`, `methodCall`) and keeps a method's result in the
per-execution list of owned values. Further externs: map entries by
position (`mapNext`, `mapKey`, `mapVal`, `mapPos`), fmt's value printing
of a struct, array or slice that Go stored as `T` (`asValue`: the
descriptor's value method table `gbc_rtype.vvt`), the data Go passed
as a pointer (`goPointer`: the translator lends the pointee, so the
executor adds the pointer level back for printing, `len`, errors and
method sets), and `==` of two values for `eq` (`compareAny`; in these
programs the type descriptor's `==` covers structs and arrays that
could be map keys).

Template values cannot be stored as `reflect.Value`s (variables, `range`
and `with` keep them, and GBC slices hold no borrows): the executor
names a value by its root (the data argument, or an owned result such as
a method's, kept in a per-execution list of owned `any`s) and a path of
steps (field index, element index, box or interface element, map entry
position in iteration order: the data cannot change during `Execute`),
and rebuilds the `Value` from them when it reads.

### Accepted examples (amendment)

```go
//go:build gbc

t := T{Name: "bob", Tags: []string{"a"}}
v := reflect.ValueOf(&t)            // Value[a] borrowing t
f := v.Field(1)                     // borrows t too
fmt.Println(v.Type().Field(0).Tag.Get("json"), f.Len())
if s, ok := f.Index(0).Interface().(string); ok {
	fmt.Println(*s)                 // ref[string] into t.Tags
}
own := clone(*v.Field(0).Interface().(string)) // an owned copy
```

### Rejected examples (amendment)

```go
//go:build gbc

v := reflect.ValueOf(&t)
t.Tags = nil                 // error[borrow]: t is borrowed by v (used below)
fmt.Println(v.Field(1).Len())

func leak() reflect.Value[a] { // error: returns a reference to local x
	x := 1
	return reflect.ValueOf(&x)
}

var s string = *v.Field(0).Interface().(string) // error[move]: cannot move out of a borrow
v.Field(0).SetString("x")    // error: Value has no method SetString (A4)
```

### Ownership invariants (amendment)

* A `Value[a]` is a shared borrow: everything it reaches is owned by the
  borrowed value, whose loan is live while the `Value` is; reflection
  never extends a lifetime, never writes through a shared borrow, and
  never produces an owned alias.
* The write path takes an exclusive borrow and reborrows it for every
  navigation step; it creates values only from all-zero bytes and drops
  what it overwrites, so a decode error part-way leaves an initialized,
  leak-free target.
