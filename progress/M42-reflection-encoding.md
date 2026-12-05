# Progress: M42-reflection-encoding

## Current State  (rewritten each session)
- Reactivated 2026-12-05 under the human's delegation: 0038 amended (A1-A5), plan in `plans/active/`, tasks T1-T9 rewritten.
- T1 (struct tags), T2 (reflection data in descriptors), T3 (public read-only reflect), T4 (json encoding) done. Next: T5 (json decoding on the A3 write path: package-private externs over mut[any] in runtime/gbc_std.h — field/element/map-slot reborrows, slice growth, typed setters dropping the old value through the descriptor's drop thunk, and setting an empty interface, which needs the descriptors of float64, string, bool, []any and map[string]any emitted whenever encoding/json is linked). The scanner (scanner.go) and unquote (string.go) are already in the package. T6 (slog's JSON handler via json.Marshal, Go by Example json) waits on T5: the Go by Example program calls Unmarshal.
- Public `reflect` setters are a "decision needed (soundness)" (Blockers); M42 ships the read-only subset and an internal write path for json.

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

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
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
