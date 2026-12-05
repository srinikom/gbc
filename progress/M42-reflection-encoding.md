# Progress: M42-reflection-encoding

## Current State  (rewritten each session)
- Reactivated 2026-12-05 under the human's delegation: 0038 amended (A1-A5), plan in `plans/active/`, tasks T1-T9 rewritten.
- T1 (struct tags), T2 (reflection data in descriptors), T3 (public read-only reflect), T4 (json encoding), T5 (json decoding on the A3 write path), T6 (json/v2 core calls over v1, slog's JSON handler via json.Marshal, Go by Example json as `shape` with GOEXPERIMENT=jsonv2) done. Next: T7 (encoding/xml) and T8 (text/template). Neither depends on the public-setter decision: xml's Unmarshal can use an internal write path like json's (its own package-private externs over the same descriptors), and text/template only reads (Value, MethodByName-free field/map/index access; calling methods needs method sets in the reflection data, which T2 did not emit: a sub-decision for T8). Not started this session.
- Public `reflect` setters are a "decision needed (soundness)" and the "empty slice is nil" divergence a "decision needed (semantics)" (Blockers); M42 ships the read-only subset and an internal write path for json.

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-12-05 (planning, delegated by the human): public reflect = read-only calls the corpus decoders use (0038 amendment table); Value[a] is a shared borrow (ref[any, a]) with the target's lifetime, derived Values share it; Interface() returns ref[any, a].
- 2026-12-05 (planning, delegated): reflect.Type is a struct handle to static data (unforgeable); Equal/IsNil replace == (GBC structs have no ==).
- 2026-12-05 (planning, delegated): json decoding writes through mut[any] with package-private externs that reborrow per step (0038 decision 3 kept, amendment A3).
- 2026-12-05 (planning, delegated): reflection data for every descriptor of programs linking reflect, none otherwise (A5; to be measured in T2).
- 2026-12-05 (planning, delegated): MapKeys left out (GBC slices cannot hold borrowing values); MapRange replaces it.
- 2026-12-05 (T2): reflection data keyed by the type's string, not its C representation (named and underlying types share a C type but not a reflect.Type).
- 2026-12-05 (T3): Value.Interface() on a Value reached through an unexported field panics as in Go; the externs never panic (the Go side checks first). MapIndex takes a Value key (a ref[any] key hit a translator ICE).
- 2026-12-05 (T4): json encoding is plain Go lowered by the translator (one recursive kind switch, no per-type encoder cache; field lists recomputed per struct value); only the Encoder (borrowing its writer) is GBC syntax. Map entries are encoded one at a time and sorted by key afterwards (a slice cannot hold the borrowing Values). UnsupportedValueError has no Value field.
- 2026-12-05 (T4): GBC's reflect has no method sets, so a pointer-receiver MarshalJSON/MarshalText is called for every value of the type (Go only for addressable ones), and a named non-integer non-string map key type is accepted until a key lacks MarshalText (docs/limitations.md).
- 2026-12-05 (T3): extern signatures may take mut[any] and return ref/mut[any] tied to a borrowed-any parameter (types.checkExtern); used only by reflect and json.
- 2026-12-05 (T5): the write path is encoding/json's own externs (wField, wIndex, wElem, wMapStr/wMapInt, wSetLen, wZero, typed setters, wSetAny), not reflect's: nothing public can write. Every navigation extern returns mut[any, a] reborrowing its argument; nothing is retained after a call.
- 2026-12-05 (T5): what may be created is decided by a descriptor flag, GBC_RT_ZERO (zero value all zero bytes, no user Drop); references carry GBC_RT_REF and are never written through, replaced or zeroed (an UnmarshalTypeError, as for a type mismatch). A value that cannot be created gives "GBC cannot create a value of this type" (saved like a type error; decoding continues).
- 2026-12-05 (T5): an existing map entry's value is dropped and zeroed before decoding (Go stores a freshly decoded value); an existing slice element or box pointee is decoded in place (as Go).
- 2026-12-05 (T5): mut(a) of an any variable lends the held value, so a nil any is refused with InvalidUnmarshalError ("json: Unmarshal(nil)") and a non-nil one is decoded into in place (Go replaces it); checkExtern now also accepts an owned any parameter (wSetAny consumes it).
- 2026-12-05 (T6): encoding/json/v2 is a thin package over v1 (Encoder with SetEscapeHTML(false), U+2028/U+2029 unescaped; Unmarshal/UnmarshalRead are v1's), without Options; v2's other defaults are listed as limitations. Go by Example json needs GOEXPERIMENT=jsonv2 for gbc too (the translator type-checks with Go's packages); the manifest gained `env=K=V` (such entries run before the parallel ones). Status `shape`, not `ok`/`unordered`: Go's v2 writes map entries in random order within a line.
- 2026-12-05 (T6): slog computes an Any value's JSON form (json.Marshal, HTML unescaped, "!ERROR:" on failure) when the attribute is made, as it already did for the %+v text; so slog links json and reflect (text 246 KB -> 424 KB for a hello world, docs/performance.md).
- 2026-12-05 (T5): Decoder keeps no sticky read error and has no Token API; it reads 512+len(buf) bytes per read through the borrowed reader.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-05 (T6), approved by the coordinator under the human's delegation (plan "Plan changes" row): acceptance "make gobyexample: json ok or unordered" cannot hold as written: Go's encoding/json/v2 writes map entries in random order within a line (3 of 30 runs of the Go binary differed), so neither `ok` nor `unordered` (which sorts lines) is stable; json is `shape` with env=GOEXPERIMENT=jsonv2, and GBC's output equals Go's sorted-order run. Request: accept `shape` for json.

## Blockers
- **Decision needed (semantics), 2026-12-05: empty non-nil slices** (coordinator, 2026-12-05: left recorded; it changes design 0024 and is out of M42's scope). json writes `[]` for an empty non-nil slice and `null` for a nil one; GBC has no empty non-nil slice (`[]int{}` and `make([]int, 0)` are nil, 0024 and docs/limitations.md "empty slices are nil"), so it writes `null`. The coordinator asked whether a non-nil empty marker for slices made by make/literals could fix it. It would change user-visible semantics (`s == nil` and `reflect.Value.IsNil` become false for those slices, as in Go), and the runtime: every slice and map path that tests `ptr == NULL` for "nil" or frees `ptr` (drop, grow, append, copy, clone, the C ABI of `[]byte`/`view[byte]` externs) would have to tell the marker from an allocation; maps have the same question (`{}` vs `null`). Not chosen under the delegation (it needs an accepted design change to 0024): options (a) a static non-NULL sentinel pointer with cap 0, never freed (gbc_free/gbc_grow skip it); (b) keep nil and document (today); (c) a json-only rule (`[]` for nil slices, as json/v2 does by default), which would diverge from Go v1 the other way.
- **Decision needed (soundness), 2026-12-05: public reflect setters** (0038 amendment A4). Go's `Value.Set*`/`New`/`MakeMap`/`SetMapIndex`/`Addr` (used ~140 times by toml, yaml.v3, mapstructure) need a mutable Value. Options: (a) an affine `MutValue[a]` made from `mut[any, a]`, navigation by `mut` receiver returning reborrows, setters dropping the old value (the internal json write path made public; recommended); (b) Go's Copy `Value` with a run-time CanSet flag: rejected, copies alias a mutable place (`e := v.Index(0); v.Set(other)` leaves `e` dangling); (c) none. Not chosen under the delegation; the corpus decoders needing setters stay blocked until the human decides.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-12-05, planning (delegated)
- Corpus reflect survey (toml, yaml.v3, mapstructure, go-querystring, pflag, logfmt, lo); 0038 amendment A1-A5; plan moved to active; tasks rewritten (T1-T9).

### Session: 2026-12-05, implementation (T1)
- Struct tags accepted, part of identity, ignored by conversions (run fixture struct_tags, gocompat).

### Session: 2026-12-05, implementation (T2)
- gbc_rtype per descriptor of programs importing reflect (kind, name, pkg, string, elem/key/len, fields with tags and offsets, map thunks); binary size measured in docs/performance.md.

### Session: 2026-12-05, implementation (T3)
- Public read-only reflect (stdlib/gosrc/reflect), translator reports the reflect names GBC lacks; run, fail and differential tests. Found, not fixed: a nested `any` composite literal in a struct field of type any ICEs in ir (pre-existing); `fmt.Stringer` as a qualified type and `*box`/`T(nil)` passed to any are translator gaps.

### Session: 2026-12-05, implementation (T4)
- encoding/json encoding (stdlib/gosrc/encoding/json: scanner, indent, string, tags, fields, encode in Go; stream_gbc.go); differential test (3 programs) and run fixture json_encode. Fixed on the way (separate `fix:` commit): a boxed map literal inside a composite literal crashed the IR. Found, not fixed: the translator names a struct-literal key `name:` as the variable `name` when cloning (fields.go works around it); a nil pointer passed as an `any` argument becomes `&*p` and panics; an empty slice is nil, so it encodes as null.

### Session: 2026-12-05, implementation (rebase, T5)
- Rebased onto main (M41, M56, M60, M61): descriptors now carry `value` and `rt`; the encoder needed no change for M61's implicit boxing. RawMessage.MarshalJSON lost its receiver nil check (main rejects it).
- T5: encoding/json decoding (decode.go and stream.go in Go; decode_gbc.go: Unmarshal, the walk over mut[any], Decoder) on a package-private write path in runtime/gbc_std.h; differential test (3 programs), FuzzJSONUnmarshal 120 s clean (646k inputs), run fixture json_decode_gbc (GBC syntax: what json may not create or write), fail fixtures json_unmarshal_borrow and json_unmarshal_types. Found, not fixed: `p := s.P` followed by `s.P = nil` makes `p` a ref[*T] in the translator (`p != nil` then fails to type-check; `//gbc:take` works); `json.NewDecoder(nil)` type-checks in GBC syntax (a nil `ref[io.Reader]`).
- T6: stdlib/gosrc/encoding/json/v2 (Marshal, MarshalWrite, Unmarshal, UnmarshalRead); slog's JSON handler writes other values with json.Marshal; TestStdDifferentialJSONv2, TestStdDifferentialSlogJSONValues; gobyexample json `shape` with env=GOEXPERIMENT=jsonv2 (TestGoByExample gained the env= option). Binary-size cost of slog linking json recorded in docs/performance.md.
