# 0038 — Struct tags, type descriptors, encoding and templates

Status: accepted (M42, 2026-11-21). Builds on 0001, 0005 (interfaces and `any`),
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
   `json.Unmarshal(view(data), mut(v))`, struct tags pass through, and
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
if err := json.Unmarshal(view(b), mut(r2)); err != nil { ... }
json.Unmarshal(view(byt), mut(dat))
t1.Execute(mut(os.Stdout), &"some text")
```

## Rejected examples

In the escape-hatch dialect (a `//go:build gbc` file; Go input's
`&r2` is translated to `mut(r2)`):

```go
//go:build gbc

json.Unmarshal(view(b), &r2)     // error: Unmarshal needs mut[any] (borrow the target with mut(r2))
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

* A public `reflect` subset (TypeOf, ValueOf reads) built on descriptors.
* `html/template` (escaping contexts) as a later milestone.
* Descriptor emission granularity: per package that requests them vs
  whole program (link-time) — settled in T1 by measuring code size.
