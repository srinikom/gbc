# 0054 — Empty non-nil slices

Status: implemented (M65, 2026-12-05; accepted under the human's
delegation, 2026-12-05). Plan:
M65-empty-non-nil-slices. The human chose the representation (option
(a) of the M42 question, progress/M42-reflection-encoding.md Blockers):
a static non-NULL sentinel pointer with cap 0, never freed, for empty
slices made by `make` or a literal. Amends 0024 (fmt `%#v`), 0001 (the
`[]T` row), 0007 (maps decoded from `{}`), 0038 amendment A3 (json's
write path). No borrow-checker rule changes.

## Motivation

GBC has no empty non-nil slice: an owned slice is `{ptr, len, cap}` and
every slice of length 0 has `ptr == NULL`, so `[]int{}`,
`make([]int, 0)` and `[]byte("")` are nil. Go says they are not:

| Go code | Go | GBC before M65 |
|---------|----|----------------|
| `[]int{} == nil` | `false` | `true` |
| `make([]int, 0) == nil` | `false` | `true` |
| `[]byte("") == nil` | `false` | `true` |
| `fmt.Printf("%#v", []int{})` | `[]int{}` | `[]int(nil)` |
| `json.Marshal(T{A: []int{}})` | `{"A":[]}` | `{"A":null}` |
| `json.Unmarshal("[]", &s)`; `s == nil` | `false` | `true` |
| `json.Unmarshal("{}", &m)` (nil map); `m == nil` | `false` | `true` |
| `reflect.ValueOf([]int{}).IsNil()` | `false` | `true` |

Maps already tell an empty map from a nil one (0007: `make` and map
literals allocate the table, a nil map has none), so only decoding `{}`
into a nil map differs.

## Decisions

1. **The empty sentinel.** The runtime defines one object,
   `gbc_empty_slice` (4096 bytes, 4096-aligned, zero), and
   `GBC_EMPTY`, its address. An empty non-nil slice is
   `{GBC_EMPTY, 0, 0}`; a nil slice stays `{NULL, 0, 0}` (the zero
   value, all zero bytes: zero values, moved-from places and `nil` do
   not change). The object is a non-`const` `static` variable of
   `gbc_rt.h`, so the runtime splitter (0027 decision 1) makes it one
   extern definition in the runtime unit: every unit of a program sees
   the same address.

2. **What makes an empty non-nil slice** (as in Go):
   `make([]T, 0)` and `make([]T, 0, 0)` (any `make` whose capacity is
   0); a slice literal without elements (`[]T{}`); `[]byte(s)` and
   `[]rune(s)` of an empty string; `clone` of an empty non-nil slice or
   view; json decoding `[]` (decision 5). A non-empty slice is unchanged
   (an allocation of `cap` elements). `make([]T, 0, n)` with `n > 0`
   allocates as before.

3. **What stays nil** (as in Go): the zero value (`var s []T`, a
   struct's zero field, a `maybe` field's zero, 0052), `nil`, a
   moved-from place (`GBC_MOVE` zeroes it), a variadic parameter with no
   arguments (0019), `append` of nothing to a nil slice, `s[0:0]` of a
   nil slice (the view keeps `ptr == NULL`), `clone` of a nil slice or
   view, `slices.Collect` of an empty sequence (Go: `nil`).

4. **The sentinel is never freed, written or grown in place.**
   `gbc_free` returns without freeing for `GBC_EMPTY` (as for `NULL`);
   every path that releases slice storage goes through it (inventory
   below). Growth (`gbc_grow`) copies `oldsize` = 0 bytes from it and
   allocates fresh storage, because its capacity is 0. Every element
   access is bounds-checked against `len` = 0, and every write past
   `len` happens only after growth to `cap > 0`. As a guard, `gbc_init`
   makes the sentinel's page read-only (`mprotect`, on 4 KB-page
   systems), so a write that slipped through would fault in every build,
   not corrupt memory silently; the whole run corpus (and `make sanitize`
   over it) runs with the guard.

5. **Encoders and decoders follow Go.** encoding/json writes `[]` for an
   empty non-nil slice and `null` for a nil one (its existing `IsNil`
   test); `RawMessage.MarshalJSON` writes `null` only for a nil message
   (Go). Decoding `[]` stores an empty non-nil slice (Go's
   `reflect.MakeSlice(t, 0, 0)`) and decoding an object into a nil map
   makes the map first (Go's `reflect.MakeMap`), through a new
   package-private extern of the write path, `wMakeEmpty(v mut[any])`:
   for a slice it drops the value and stores `{GBC_EMPTY, 0, 0}`; for a
   nil map it stores an empty map (`gbc_map_make(0, esize)`). Like the
   other write-path externs it writes only through the `mut[any]` it is
   lent and keeps nothing. `bytes.Clone` returns `nil` for `nil` and an
   empty non-nil slice for an empty one (Go). As implemented (M65 T2):
   both `bytes.Clone` and `RawMessage.MarshalJSON` are GBC-syntax twins
   (`clone(b)` of the view; `*m == nil`), because Go input cannot
   compare a view or a method's receiver with nil; encoding/xml stores
   an empty element's bytes as an empty non-nil slice (Go's "non-nil to
   flag presence").

6. **Maps are in scope only where they differ** (decision 5's decoder):
   `make(map[K]V)` and `map[K]V{}` already allocate a table (0007), so
   `== nil` is already false for them and json already writes `{}`.

7. **Cost.** `make([]T, 0)` and `[]T{}` allocate nothing, as before; an
   empty literal stores a constant pointer instead of `NULL`. `gbc_free`
   gains one pointer comparison. Measured on the benchmark table in
   docs/performance.md.

## Inventory: every path that tests or releases a slice's pointer

Each row names the code, why the sentinel is safe there, and the test
that pins it. `run/empty_slices.go` and `run/empty_slices_json.go` are
`// gocompat` fixtures (output equal to `go run`, TestGoCompat);
`run/empty_slices_owned.go` checks allocation counters and the leak
check with owned elements.

| Path | Code | With the sentinel | Pinned by |
|------|------|-------------------|-----------|
| `make` | `gbc_make_T` (codegen `makeFn`) | cap 0 → `GBC_EMPTY`, no allocation | empty_slices (`== nil`, len, cap), empty_slices_owned (no allocation counted) |
| empty literal | codegen `aggregate` (slice, no operands) | `{GBC_EMPTY, 0, 0}` | empty_slices |
| `[]byte(s)`, `[]rune(s)` | codegen `conv` → `makeFn` | `""` → `GBC_EMPTY` (Go: non-nil) | empty_slices |
| zero value, `nil`, move | `{0}`, `GBC_MOVE` | `NULL`, unchanged | empty_slices (zero values, struct fields), empty_slices_owned (moved-from) |
| variadic without arguments | IR `zeroOp` view; Go input whose variadic became an owned `[]T`: the translator passes `nil` (was `[]T{}`) | `NULL` (Go: nil) | empty_slices, translate/go_variadic |
| `s == nil` | builtin `isnil`: `ptr == NULL` | false for the sentinel | empty_slices |
| `len`, `cap` | fields | 0, 0 | empty_slices |
| destroy | `gbc_drop_T`: element loop over `len`, `gbc_free(ptr)` | loop runs 0 times; `gbc_free` skips `GBC_EMPTY` | empty_slices_owned (leak check, frees counted), sanitize |
| `maybe` field destroy (0052) | `gbc_free(own)` | `own` may be `GBC_EMPTY`: skipped | empty_slices_owned (maybe field from `[]T{}`) |
| `append` one / many | `gbc_push_T`, `gbc_pushn_T` → `gbc_grow` | `len == cap == 0` → grow: copies 0 bytes, frees nothing, allocates | empty_slices, empty_slices_owned |
| `append(s, s...)` overlap test | `gbc_pushn_T`: `src` in `[ptr, ptr+cap)` | empty range: never "self" | empty_slices (`append(e, e...)`) |
| `append` of nothing | `gbc_pushn_T`: `n <= 0` returns | nil stays nil, empty stays non-nil (Go) | empty_slices |
| `clone` of a slice | `gbc_clone_T` | len 0: `ptr ? GBC_EMPTY : NULL`, cap 0 (nil and empty kept apart) | empty_slices, empty_slices_owned |
| `clone` of a view | `gbc_vclone_T` | same rule | empty_slices |
| slicing | codegen `sliceRef`: `_p ? _p + lo : _p` | `lo` = 0: `GBC_EMPTY + 0`; `s[0:0]` of nil stays nil | empty_slices (`s[0:0]`, `s[:]` of nil and empty) |
| `maybe` re-slice (0052) | `reslice`: `if (ptr) ptr += lo` | `lo` = 0 | empty_slices_owned |
| `copy`, `clear` | `gbc_vcopy_T`, `gbc_vclear_T`: `if (n)` / `if (len)` | no memory touched | empty_slices |
| indexing | `GBC_IDX(i, len)` | len 0: panics before any access | empty_slices (recovered index panic) |
| `string(b)`, `string(r)` | `gbc_str_from_bytes`, `gbc_str_from_runes` | n = 0: pointer not read | empty_slices |
| interfaces, channels, map values | slice struct copied by value; destroyed through `gbc_drop_T` | as destroy | empty_slices (any, channel, map value) |
| externs consuming `[]byte` (C ABI `gbc_sbytes`) | `strings.appendRange` (`gbc_grow`), `strings.fromBytes` (`if (b.cap) gbc_free`), json/xml `wSetBytes` (old value destroyed) | grow from cap 0; cap 0 never freed; destroy as above | empty_slices_json (`[]byte` fields), strings tests |
| externs reading `view[byte]` (`gbc_sbview`) | read `len` bytes | 0 bytes | (all string/bytes differential tests) |
| externs returning `[]byte` | return `NULL` or an allocation | unchanged | (existing tests) |
| reflect `IsNil`, `IsZero` | `ptr == NULL` | false for the sentinel (Go) | empty_slices_json |
| reflect `Len`, `Cap` | fields | 0 | empty_slices_json |
| fmt `%v`, `%#v` | `gbc_fmt_T`: `if (!p->ptr)` prints `(nil)` under `%#v` | `[]int{}` (Go) | empty_slices |
| fmt `%p` | `(uintptr_t)ptr` | the sentinel's address (Go prints `zerobase`'s; neither is stable output) | — |
| json encode | `IsNil` → `null`, else `[` … `]` | `[]` (Go) | empty_slices_json |
| json decode `[]` | `wMakeEmpty` (decision 5) | `{GBC_EMPTY, 0, 0}` after dropping the old value | empty_slices_json, empty_slices_owned (old elements freed) |
| json decode `{}` into a nil map | `wMakeEmpty` | empty map | empty_slices_json |
| json `wSetLen` | `gbc_grow` when `n > cap` | grow from cap 0 | empty_slices_json |
| xml decode | appends through `wSetLen` / `wSetBytes` | as above | empty_slices_json |
| frees outside `gbc_free` | `free()` in the runtime: fmt buffers, panic chains, timers | never slice storage | (code review; listed here) |
| writes | every element write is at an index `< len` or after growth | never to the sentinel; read-only page faults otherwise | whole run corpus, `make sanitize` over it |
| threads | the sentinel is never written | no data race | `make tsan` on the concurrency fixtures |
| units | one runtime definition (decision 1) | `gbc_free` compares the same address in every unit | run fixtures (unit builds) and `-release` (one file) |

## Accepted examples

```go
s := []int{}
fmt.Println(s == nil, len(s), cap(s)) // false 0 0
var n []int
fmt.Println(n == nil)                 // true
fmt.Printf("%#v %#v\n", n, s)         // []int(nil) []int{}
b, _ := json.Marshal(struct{ A, B []int }{B: []int{}})
fmt.Println(string(b))                // {"A":null,"B":[]}
var d []int
json.Unmarshal([]byte("[]"), &d)
fmt.Println(d == nil)                 // false
s = append(s, 1)                      // grows from the sentinel
fmt.Println(n[0:0] == nil, s[0:0] == nil) // true false (views)
```

## Rejected examples

None: the change adds no rule and removes none. Programs that compiled
before compile now; some print what Go prints instead.

## Ownership invariants

* (I1) `ptr == GBC_EMPTY` implies `len == 0` and `cap == 0`.
* (I2) Slice storage is released only by `gbc_free`, which ignores
  `NULL` and `GBC_EMPTY`; `gbc_alloc` never returns `GBC_EMPTY`.
* (I3) Every write to a slice's elements is at an index below `len`
  (bounds-checked) or into `[len, cap)` after a growth that made
  `cap > 0`; a slice with `cap == 0` is always grown into fresh storage.
* (I4) Views of an empty non-nil slice have `ptr == GBC_EMPTY` and
  `len == 0`; nothing can be read or written through them.
* (I5) The borrow checker is unchanged: nil-ness is a run-time value,
  not a type or ownership state.

## Compatibility impact

* Go programs: `== nil`, `%#v`, reflect and json now agree with Go for
  slices made by `make`, literals and conversions, and for decoded `[]`
  and `{}`. Fixture goldens that printed `[]int(nil)` for an empty
  literal or `null` for an empty slice change to Go's output.
* GBC-syntax programs: the same: `[]T{}` is non-nil.
* C ABI: unchanged layout; externs that consume `[]byte` already treat
  `cap == 0` as "nothing to free" or free through `gbc_free`.
* Removes the limitations "empty slices are nil" (fmt, json, gbc_vs_go).

## Tests

* `testdata/run/empty_slices.go`, `testdata/run/empty_slices_json.go`
  (`// gocompat`): every Go-visible row of the inventory, compared with
  `go run`.
* `testdata/run/empty_slices_owned.go`: owned elements (strings, a type
  with `Drop`), allocation and free counters, a panic while an empty
  slice is live, moved-from slices, `maybe` fields; leak check.
* The whole run-fixture suite under `make sanitize`
  (`GBC_SANITIZE=1`), with the read-only guard, and `make tsan` on the
  concurrency fixtures.

## Unresolved questions

* None for slices. `%p` of an empty slice prints the sentinel's address
  (Go prints its `zerobase`'s); `%p` output was never comparable.
