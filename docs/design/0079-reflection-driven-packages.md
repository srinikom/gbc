# 0079 — Reflection-driven packages: DeepEqual, testing/quick, encoding/gob, net/rpc, jsonrpc, testing/slogtest

Status: accepted (delegated, 2026-12-09). The human decided the
soundness question on 2026-12-09: 3 (a), a GBC-only `reflect.Func`
that borrows the function exclusively for one call, arguments moved
in; no public `Value.Call`. Decided under the delegation: 2, library
code builds values in GBC syntax over `MutValue` (no wait on M92); 6,
the `rpc.Conn` interface with shared methods, rpc methods with a
mutating receiver reported at `Register`; every "decided, delegated"
item as written; the split below. Plans: M79-reflection-driven-packages
(decisions 1-4 and 9: `DeepEqual`, reflective calls, `testing/quick`,
`testing/slogtest`) and M107-gob-net-rpc (decisions 5-8: `encoding/gob`,
`net/rpc`, `net/rpc/jsonrpc`; queued). Builds on 0005 (interfaces and `any`),
0014/0015 (standard library; the 0015 amendment on stream-holding
constructors), 0038 (type descriptors; A5 whole-program reflection
data, A6 method tables for `text/template`), 0050 (networking: handlers
shared through `arc`, `DefaultServeMux` with interior mutability), 0055
and its M90 amendment (set-once globals, registries), 0057 (affine
`reflect.MutValue`), 0060 (counting WaitGroup), 0064 (out of scope by
design), 0072 decision 1 (`sync.Once`, `once[T]`). Related queued plans:
M92 (reflect build-then-store in Go input, design 0075), M99 (slog
`Handler` interface, design 0078), M101 (net/http `Hijacker`).

## Motivation

Five Go packages are built on run-time reflection and are rejected
today at the import:

```
main.go:5:2: error[translate]: cannot translate: cannot find package "testing/quick": it is neither in module ex/quick nor a GBC standard-library package (go.mod requires no module)
main.go:5:2: error[translate]: cannot translate: cannot find package "encoding/gob": ...
main.go:5:2: error[translate]: cannot translate: cannot find package "net/rpc": ...
```

The corpus reaches only `testing/quick`, and only from tests:
go-shellquote (`both_test.go:26`, its package is `ok` and its tests are
`tests:blocked:reflect`), oklog/ulid/v2 (`ulid_test.go`, 7 calls of
`Check`/`CheckEqual`), dustin/go-humanize (`ftoa_test.go:36`) and
x/sync/syncmap (`map_test.go:102`, with a `Generator`). Each of those
tests also calls `reflect.DeepEqual`, directly (shellquote) or through
`CheckEqual`, which GBC's reflect does not provide:

```
main.go:9:14: error[translate]: main uses package reflect (reflect.DeepEqual), which GBC's reflect does not provide (main); replace it with a gbc-tagged twin (docs/directives.md)
```

No corpus package and no Go by Example program uses `gob`, `rpc` or
`slogtest`; they are here because the standard-library survey tiered
them together (tier 2) and they share the missing reflect capabilities.

### What each package needs from reflect

| Package | Needs | GBC today |
|---|---|---|
| `reflect.DeepEqual` (prerequisite) | read-only walk of two values | `Value` reads everything needed; no `DeepEqual` |
| `testing/quick` | build arbitrary values (`New`, `MakeSlice`, `MakeMap`, `Set*`): build-then-store; **call the property function** with them (`Value.Call`, `Type.NumIn/In/NumOut/Out`); `DeepEqual` for `CheckEqual`; a `Generator` interface whose method returns a `reflect.Value` | building: `MutValue` (0057) in GBC syntax; no call, no `NumIn`; `Value` cannot be returned or stored in a slice |
| `encoding/gob` encode | read-only walk (lowered from Go; `Value` as parameters of the encoder's op functions) | `Value` (0038) |
| `encoding/gob` decode | build values of a type known at run time (`reflect.New`, `MakeSlice`, `MakeMap`, element-by-element `Set`), including interface values of **registered** types; `decAlloc` returns a settable Value | `MutValue` in GBC syntax; Go-input translation of these shapes is M92's question |
| `net/rpc` server | a method table per registered receiver (`Type.NumMethod`, `Method(i)`, `In`, `Out`), `reflect.New` of the argument and reply types, **`Value.Call` of a method** with (receiver, args, reply) | nothing beyond 0038 A6's template table (no parameters) |
| `net/rpc` client | decode a reply into the caller's `reply` value, from the client's reader goroutine | — |
| `net/rpc/jsonrpc` | `encoding/json` into `any` targets | json (M42) |
| `testing/slogtest` | the `slog.Handler` **interface**; `DeepEqual` | GBC's slog has a struct `Handler[a]` borrowing its writer and no `Handler` interface (0037 T10); M99/0078 is drafting the interface |

A reflective call in Go input is rejected today on ownership grounds:

```go
f := reflect.ValueOf(add)
out := f.Call([]reflect.Value{reflect.ValueOf(1), reflect.ValueOf(2)})
```
```
main.go:12:11: error[translate]: cannot translate: f.Call undefined (type reflect.Value[a] has no field or method Call)
main.go:12:18: error[translate]: cannot translate: reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in a slice or array; ...
main.go:13:37: error[translate]: cannot translate: f.Type(...).NumIn undefined (type reflect.Type has no field or method NumIn)
```

## Relation to M92 (read first)

M92 asks how **Go input** that builds a value with `reflect.New`, fills
it through reflection and stores it (`field.Set(v)`) is translated: the
human reserved that rule. The **GBC-syntax** form of the same operation
is already accepted and checked (0057's accepted example:
`n := reflect.New(t); reflect.MutValueOf(mut(n)).Elem().Field(0).SetInt(1); v.Reborrow().Field(3).Set(n)`),
and json/xml's decoders use it (0038 A3). This design writes the
building halves of `quick` and `gob` (and the reply path of `rpc`) in
GBC syntax over `MutValue`, so **M79 does not depend on M92's outcome**
and does not pre-empt it: no Go-input rule changes, and user Go code
that does build-then-store itself stays rejected until M92. Decision 2
records this as a design choice; if the planning session prefers to
wait for M92 anyway, only tasks T5/T6 (gob decoding) and T8 (rpc
replies) wait.

## Decisions

Plan split (decided, delegated, 2026-12-09): M79 owns decisions 1-4
and 9 (`DeepEqual`, reflective calls, `testing/quick`,
`testing/slogtest`); **M107-gob-net-rpc** owns decisions 5-8
(`encoding/gob`, `net/rpc`, `net/rpc/jsonrpc`), queued, after M79's
reflective-call task. Decision 2 serves both.

### 1. `reflect.DeepEqual` (decided, delegated)

Go's `DeepEqual(x, y any) bool` with Go's rules (same dynamic type;
arrays, structs, slices, maps element-wise; NaN unequal; nil and empty
slice/map unequal; functions equal only if both nil), over two
`ref[any]` (the translator passes `&x` where Go copies, as for `fmt`).
It only reads, through the existing `Value` externs. Go's cycle
detection (visited map of pointer pairs) is kept for boxes: GBC's owned
values form no cycles, but `rc`/`arc` handles may, and through them
reflection sees an opaque value (0038 A2), so `DeepEqual` compares an
`rc`/`arc` handle by identity (Go compares pointers equal if identical,
otherwise deeply): **divergence**, listed in docs/limitations.md.
Opaque kinds (channels, closures, mutexes) compare by identity or nil,
as Go's functions and channels do.

Accepted: `reflect.DeepEqual(strs, split)`; `reflect.DeepEqual(m1, m2)`
of `map[string][]int`. Nothing to reject (read-only).

### 2. Library code builds values in GBC syntax (Decided (delegated, 2026-12-09): accept)

`quick`'s value generator, `gob`'s decoder and `rpc`'s reply path are
written in `//go:build gbc` files over `MutValue`, `New`, `MakeSlice`,
`MakeMap` and `Set` (0057), with `!gbc` Go twins for `go vet`; `gob`'s
encoder and the wire-format code are lowered from Go 1.26.2's source.
Only creatable types are built (0057 decision 7: zero value all zero
bytes, no user `Drop`); for any other type the package returns Go's
error for a type it cannot handle (`quick`: `SetupError("cannot create
arbitrary value of type T for argument N")`; `gob`: `gob: type T cannot
be created by GBC (it has a Drop method or a reference field)`, a GBC
message in Go's error type).

Why not lower Go's decoder: it keeps settable `reflect.Value`s in op
tables, passes them to `decAlloc` which returns them, and stores them in
`decoderState`; these are exactly the shapes 0057 decision 9 reports and
M92 has not decided. Rewriting ~1 500 lines of decode logic (decode.go,
decoder.go, dec_helpers.go) as GBC is the same route json took
(0038 A3).

Alternative: wait for M92 and lower Go's decoder. **Decided
(delegated, 2026-12-09): the GBC-syntax route**; it needs no new rule and is checked by the
borrow checker like every library file.

### 3. Reflective calls: a borrowed call handle (**Decided (the human, 2026-12-09): (a)**)

**Decided (the human, 2026-12-09): (a) — a GBC-only `reflect.Func`
that borrows the function exclusively for one call; arguments move in;
no public `Value.Call`.** The options below are kept as the record.

`quick.Check(f, cfg)` calls `f` with generated arguments; `rpc` calls
a registered receiver's methods. Neither the checker nor the type
system sees these calls: a generated **call thunk** (one per function
type, as 0038 A6 generates one per template method) unpacks owned
argument values, calls the function, and packs the results. The corpus
properties capture `t` (`t.Logf`, `t.Fatal`: shellquote, ulid), so the
function value is a **borrowing closure**, which cannot be put in an
`any` (0001: references cannot be stored in interfaces). The question
for the human is under which rules library code may call a function it
only knows at run time.

Options:

* **(a) `reflect.Func[a]`, a borrowed call handle (chosen by the human).** A
  GBC-only type `Func[a]` holds an **exclusive** borrow of a function
  value (named function, owning or borrowing closure, method value)
  plus its function-type descriptor. It is made only by the compiler,
  at a call of a library function whose parameter is declared
  `reflect.Func` (here `quick.Check`, `quick.CheckEqual`), from an
  argument of function type; it is not Copy, not Send, cannot be stored
  in a field, slice, map or interface, and dies with the call (0008:
  a parameter-lifetime borrow). `(f mut[Func[a]]) Call(args []any)
  ([]any, bool)` moves owned argument values in (each `any` must hold
  exactly the parameter's type: descriptor identity, else panic with
  Go's `reflect: Call using X as type Y`), lends them to `ref`/`mut`/
  `view` parameters for the call only, drops them afterwards, and moves
  the results out as owned `any`s. Function types with a borrowed
  result (`ref`, `view`, a borrowing struct) or a `func` parameter are
  not callable: the handle cannot be made, a compile error at the
  argument ("quick.Check cannot call f: its result borrows an
  argument"). Calls run on the calling goroutine only. This is sound
  by the same argument as an ordinary call of `f` inside `Check`'s
  frame: the exclusive borrow excludes other uses of `f` and its
  captures for `Check`'s duration, and nothing borrowed escapes the
  thunk.
* **(b) (a) plus a public `reflect.Value.Call`** for Go input
  (`f.Call([]reflect.Value{...})` translated to `[]any` of moved or
  exactly cloned arguments). Wider: Go's `Call` shares the slices, maps
  and pointers its argument Values hold; a copy changes meaning unless
  acknowledged (as `SetFrom` needs `//gbc:clone`, 0057). No corpus
  package needs it; not recommended now.
* **(c) Only functions that fit in an `any`**: named functions and
  owning closures (captures moved in). No new type; but every corpus
  property that captures `t` is rejected ("owning closure cannot
  capture t"), so quick serves none of the corpus tests.

`rpc` method calls (decision 7) use the same thunks with the receiver
lent **shared** (`ref`) from the server's `arc`; with (a) they are a
package-private table, not a public API, as 0038 A6.

### 4. `testing/quick` (decided, delegated; depends on 3)

GBC-syntax package with Go's API and Go's generation algorithm, so a
given `Config.Rand` produces Go's values and Go's failure messages
(`#N: failed on input ...`, `CheckEqualError` with `Out1`/`Out2`):

```go
func Check(f reflect.Func, config *Config) error           // f: any function value (decision 3)
func CheckEqual(f, g reflect.Func, config *Config) error
func Value(t reflect.Type, rand *rand.Rand) (any, bool)    // Go: (reflect.Value, bool)
type Generator interface {
	Generate(rand *rand.Rand, size int) any                 // Go: reflect.Value
}
```

* `Value` and `Generate` return an owned `any` where Go returns a
  `reflect.Value` (a GBC `Value` borrows and cannot be returned from
  the function that built it). The translator rewrites a user's
  `Generate` method: result type `any`, and each `return
  reflect.ValueOf(x)` becomes `return x` (x/sync/syncmap's
  `mapCall.Generate`); any other `return` of a `reflect.Value` is
  reported ("quick.Generator.Generate returns the generated value
  itself in GBC").
* `Config.Values func([]reflect.Value, *rand.Rand)` becomes `Values
  *func(args mut[[]any], r mut[rand.Rand])` (an owning closure field;
  it fills owned values). Go code that sets `Values` is translated only
  when the function only assigns `args[i] = reflect.ValueOf(x)`
  (rewritten to `args[i] = x`); otherwise reported.
* Generated kinds: Go's (bool, ints, uints, floats, complex, strings,
  slices, maps, arrays, structs with exported and unexported fields,
  pointers as boxes with Go's 1-in-`size` nil); interfaces and channels
  fail as in Go (`SetupError`); types that are not creatable fail with
  decision 2's message.
* `CheckEqual` compares result lists with `DeepEqual` (decision 1).

### 5. `encoding/gob` (decided, delegated; M107; depends on 2)

* **API and wire format are Go's**: `NewEncoder`, `NewDecoder`,
  `Encode`, `EncodeValue`, `Decode`, `DecodeValue`, `Register`,
  `RegisterName`, `GobEncoder`/`GobDecoder`, `CommonType`; encoded bytes
  equal Go's for the same values and order (differential tests compare
  bytes).
* **Streams**: `Encoder[a]` borrows its `io.Writer` and `Decoder[a]`
  its `io.Reader` (`ref[io.Writer, a]`), as json's (0015 amendment):
  `gob.NewEncoder(&buf)`, `gob.NewDecoder(conn)` keep Go's form; using
  `buf` while the encoder lives is a borrow error. Package-private
  owning variants serve rpc (decision 7). `Decoder` reads through its
  own buffer (Go wraps non-`ByteReader`s in `bufio`), so reading past a
  message never loses bytes the next `Decode` needs.
* **Decoding targets**: `Decode(e any)` takes `mut[any]` (Go's pointer
  argument; the translator lends `&q`, as for `json.Unmarshal`); a nil
  target discards the value as Go's `Decode(nil)`. Into existing values
  it writes through `MutValue`; new slices, maps, boxes and interface
  values are built (decision 2) and moved in.
* **Type registry**: `Register`/`RegisterName` record name ↔ type in a
  **package-private mutex-guarded table** (0013 mutex globals; Go uses
  `sync.Map`), so they may be called at any time, as in Go (not a
  `//gbc:registry`, whose writes are limited to initialization).
  Registration stores a type descriptor (`reflect.Type`) and the name,
  never the user's value. Decoding an interface value creates the
  registered type with `reflect.New` (creatable types only).
  `Register`'s panics are Go's ("gob: registering duplicate types for
  ...").
* **Type cache**: Go's `userTypeCache`/`typeInfoMap` become a
  mutex-guarded map from descriptor to type info (no `atomic.Value` of
  a map, which GBC cannot publish safely).
* **Not provided**: `debug.go` (build-tagged out in Go too). Pointers
  to pointers, `chan` and `func` fields are refused as Go refuses them;
  recursive types through boxes work; through `rc`/`arc` they are
  opaque and refused (`gob: type T has no exportable fields`-style
  error with a GBC note).

### 6. `net/rpc` server (decided, delegated; M107; depends on 3, 5)

* **Method table**: in programs that link `net/rpc`, every named type's
  methods of rpc's shape (exported method, exported or builtin argument
  type, a pointer second argument, result `error`) get an entry: name,
  argument and reply descriptors, and a call thunk (decision 3) that
  takes the receiver **shared**. `Register(rcvr any)` moves the
  receiver into the server (an `arc` per service, shared by connection
  goroutines, as 0050 decision 8 shares a `Handler`).
* **Concurrency**: Go runs each request's method on its own goroutine
  against the same receiver. GBC calls only methods whose receiver is
  `ref` (read-only, or with state behind a mutex): a method that writes
  its receiver is a data race in Go too. When the argument of
  `Register`/`RegisterName` has a static type whose exported method of
  rpc shape has a `mut` receiver, the translator reports it ("rpc calls
  Arith.Add from several goroutines, and it writes its receiver: guard
  the receiver's state with a sync.Mutex"); Go's run-time log and error
  for methods of the wrong shape are kept. The receiver type must be
  Send and Sync.
* **Arguments and replies**: for each request the server builds the
  argument value (`reflect.New`, decoded by the codec into `mut[any]`),
  a zero reply, calls the thunk lending `ref` args and `mut` reply, and
  encodes the reply; both are owned by the request's goroutine and
  dropped after the response is written.
* **Connections**: `ServeConn(conn io.ReadWriteCloser)` needs one
  reader and concurrent writers (responses are written under Go's
  `sending` mutex while the next request is read). The codec keeps the
  connection in an `arc` with a reading and a writing handle; this
  requires `Read`, `Write` and `Close` to be shared methods of a Send
  and Sync value, which `net.Conn` values are (0050 decision 4). The
  parameter type is a GBC-only interface `rpc.Conn` (those three
  methods, shared) that `net.Conn` satisfies; a value whose `Read`
  mutates (a `bytes.Buffer`) is rejected at the conversion with the
  existing interface message. **Decided (delegated, 2026-12-09):
  `rpc.Conn`**; the alternative (any `io.ReadWriteCloser` behind one
  mutex) deadlocks when a response is written while the reader waits.
* **Package state**: `DefaultServer` is a read-only package-level
  `*Server` whose service map has interior mutability (a mutex), as
  `DefaultServeMux` (0050 decision 9). `HandleHTTP`/`ServeHTTP` use
  GBC's `net/http`: `CONNECT` hijacks the connection in Go
  (`Hijacker`), which GBC's server does not provide (0050/0069);
  **`HandleHTTP` and `DialHTTP` are not provided until net/http has
  `Hijacker`** (0078 decision 13, M101 T9), listed in
  docs/limitations.md.
  The debug page (`debug.go`, html/template) is not provided.

### 7. `net/rpc` client (decided, delegated; M107; depends on 6)

* `Call(serviceMethod string, args any, reply mut[any]) error`: the
  client's reader goroutine decodes the reply body into an **owned**
  value it builds with the reply's descriptor (decision 2), and hands
  it to the caller with the call's completion; `Call` moves it into
  `*reply` on the caller's goroutine. No goroutine ever holds a borrow
  of the caller's variable, so `reply` is borrowed only for `Call`'s
  duration.
* `Go(serviceMethod string, args any, reply any, done chan *Call)
  *Call`: the reply is **moved into** the `Call` (Go passes a pointer
  to the caller's variable and fills it later). `*Call` is a shared
  handle (`arc`) whose `Reply` and `Error` are set once by the reader
  goroutine before `Done` receives the call (0072's `once[T]` cell), so
  reading `call.Error`/`call.Reply` after `<-call.Done` sees Go's
  values. A Go program passing `&local` as `Go`'s reply is rejected (a
  goroutine would keep a borrow of `local`), with a suggestion to pass
  `new(T)` and read `call.Reply.(*T)` after `Done`.
* `NewClient(conn rpc.Conn)`, `NewClientWithCodec`, `Dial`, `Close`,
  `ErrShutdown`, `ServerError`: Go's behaviour; pending calls fail with
  `ErrShutdown` when the connection breaks, as Go's.
* Codecs: `ClientCodec`/`ServerCodec` keep Go's methods with
  `ReadRequestBody(body mut[any])`/`ReadResponseBody(body mut[any])`
  (a nil body discards, as Go's), `WriteRequest(r ref[Request], body
  ref[any])`, `WriteResponse(r ref[Response], body ref[any])`.

### 8. `net/rpc/jsonrpc` (decided, delegated; M107; depends on 7)

Lowered from Go's source over GBC's `encoding/json`; `var null =
json.RawMessage(...)` becomes a constant-valued function (it is never
written: 0055 makes it a set-once global otherwise). Same `rpc.Conn`
parameter as decision 6.

### 9. `testing/slogtest` (decided, delegated; depends on M99 T11)

Lowered from Go's source once M99 provides `slog.Handler` as an
interface (design 0078 decision 6 (a), M99 T11). `TestHandler(h slog.Handler, results func()
[]map[string]any)` and `Run` keep Go's signatures; `cases` is a
read-only package-level table; comparisons use `DeepEqual`. Until M99's
Handler task is done this task waits. (0078 decision 6 chose the
interface, so the alternative of a `Handler[a]` parameter is moot.)

## Accepted examples

```go
// go-shellquote's test (gocompat; the property captures t)
f := func(strs []string) bool {
	split, err := Split(Join(strs...))
	if err != nil {
		t.Logf("Error splitting: %v", err)
		return false
	}
	return reflect.DeepEqual(strs, split)
}
if err := quick.Check(f, nil); err != nil { // f lent as a reflect.Func for the call
	t.Error(err)
}

// ulid's CheckEqual of two closures
err := quick.CheckEqual(a, b, &quick.Config{MaxCount: 1000})

// gob round trip
var buf bytes.Buffer
gob.NewEncoder(&buf).Encode(P{3, 4, "p"})
var q P
gob.NewDecoder(&buf).Decode(&q) // q is lent mutably for the call

// interface values of registered types
gob.Register(Circle{})
enc.Encode(Shapes{Items: []Shape{Circle{R: 1}}})

// rpc over loopback
type Arith int
func (t *Arith) Multiply(args *Args, reply *int) error { *reply = args.A * args.B; return nil }
rpc.Register(new(Arith))
// server goroutine: rpc.Accept(ln); client:
var product int
err = client.Call("Arith.Multiply", &Args{7, 8}, &product) // 56
```

## Rejected examples

```go
quick.Check(func(p *T) *int { return &p.n }, nil)
// error: quick.Check cannot call this function: its result borrows an argument

var gen reflect.Value
func (mapCall) Generate(r *rand.Rand, size int) reflect.Value { return gen }
// error: quick.Generator.Generate returns the generated value itself in GBC (return reflect.ValueOf(x))

type Counter struct{ n int }
func (c *Counter) Inc(args *Args, reply *int) error { c.n++; *reply = c.n; return nil }
rpc.Register(new(Counter))
// error: rpc calls Counter.Inc from several goroutines, and it writes its receiver: guard the receiver's state with a sync.Mutex

var quotient Quotient
call := client.Go("Arith.Divide", args, &quotient, nil)
// error: a goroutine would keep a borrow of quotient: pass new(Quotient) and read call.Reply after <-call.Done

enc := gob.NewEncoder(&buf)
buf.Reset()          // error[borrow]: buf is borrowed by enc (used below)
enc.Encode(x)

rpc.ServeConn(&rw)   // rw a bytes.Buffer-based ReadWriteCloser
// error: cannot use rw as rpc.Conn (Read writes its receiver; rpc reads and writes a connection from different goroutines)
```

Run-time refusals (Go's errors where Go has them): `quick.Check` of a
property with a `chan` argument (`SetupError`); a type with a `Drop`
(decision 2's message); `gob` decoding an unregistered interface type
(Go's "name not registered for interface"); a method of the wrong
shape (Go's log and error).

## Ownership invariants

* **I1.** A `reflect.Func[a]` is an exclusive borrow of a function value
  for one library call; it is not Copy or Send and is never stored, so
  calls through it are calls of the function inside that frame.
* **I2.** A call thunk moves owned arguments in, lends them only for the
  call, drops them after it, and returns only results that hold no
  borrow; it never retains an argument or a result.
* **I3.** Library code builds values only through `MutValue`/`New`
  (0057 I1-I5): creatable types, exclusive navigation, exactly-once
  destruction.
* **I4.** An rpc receiver is owned by its server and shared through
  `arc`; methods are called with a shared borrow only; its type is Send
  and Sync.
* **I5.** No goroutine holds a borrow of a caller's variable: replies
  are built by the reader goroutine as owned values and moved to the
  caller (`Call`) or into the shared `Call` handle (`Go`).
* **I6.** Package-level state written after start (gob's registry and
  type cache, rpc's service map) is behind a mutex.

## Compatibility impact

New packages and `reflect.DeepEqual`, `reflect.Func` (GBC-only); no
existing program changes meaning. Differences from Go, each listed in
docs/limitations.md and shown by `-explain` where a translation is
involved: `quick.Value`/`Generator.Generate` return `any`;
`Config.Values` fills `[]any`; only creatable types are generated or
decoded; `DeepEqual` compares `rc`/`arc` handles by identity; rpc calls
only shared-receiver methods; `Client.Go` owns its reply; rpc needs a
connection with shared Read/Write (`net.Conn`); no `HandleHTTP`/
`DialHTTP` (no `Hijacker`) or debug page; gob's registry and caches
behind mutexes (contended `Register` and first-use of a type serialize).

## Tests

Differential tests against Go (`internal/driver`): `DeepEqual` over a
matrix of kinds; quick with fixed `Config.Rand` seeds (values printed,
failures, `CheckEqual` errors, `MaxCount`/`MaxCountScale`); gob bytes
for a corpus of types and values, and decode of Go-encoded streams;
rpc server and client on loopback (concurrent calls, errors,
`ErrShutdown`, `Go` with `Done`); jsonrpc against Go's client and
server byte streams. Fuzz: gob decoding of arbitrary bytes against Go
(no crash, same error-or-value). Fail fixtures for every rejected
example; gocompat run fixtures for the accepted ones; `make sanitize`
on all; `make tsan` for rpc and quick's concurrency-free paths where
the runtime changes. Corpus: go-shellquote tests (target
`tests:same`), and the ulid, go-humanize and syncmap tests re-measured.

## Unresolved questions

* A public `reflect.Value.Call`, `Method`, `NumMethod`, `In`/`Out` for
  Go input (decision 3 (b)): later, by corpus need.
* `rpc.HandleHTTP`/`DialHTTP` once net/http has `Hijacker` (M101 T9;
  M107's scope).
* Lowering Go's gob decoder instead of the GBC-syntax one, once M92
  decides the Go-input build-then-store rule.
