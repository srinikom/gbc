# Progress: M68-owning-struct-fields

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): T1-T11 done; full test suite and sanitize green at 7593bc5 (+ test fix 4f4e645); plan in plans/done/ with a retrospective.

- T1 done: empty views for unset view fields, definite initialization of `var s S` (0052 decisions 1, 2).
- T2 done: borrowing structs as parameters and results with elided lifetimes, `*S` results and local boxes held as values, a parameter stored into a `*S` parameter with a named lifetime (decision 3); owned-only fields of a borrowing struct stay owned; `type S T` storing borrowed data rejected instead of crashing.
- T3 done: owning stores at constructions of local structs hoisted into locals the fields borrow (decision 4a); `type S T` written with T's fields; parameters stored into mutview fields borrowed mutably. encoding/binary passes the borrowing-struct gate.
- T4 done: GBC types `maybe[T, a]` / `mutmaybe[T, a]` in types, IR, borrow checker and codegen (decision 4b).
- T5 done: the translator emits maybe/mutmaybe fields where hoisting does not apply (image's `Pix`).
- T6 done: `*S[a]` boxes of borrowing structs in types and checker; the translator emits box fields (`lx *Lexer[a]`).
- T7 done: `I[a]` / `I[_]` interface values in types and checker (destruction uses the loans); the translator emits `I[_]` for single interface results and `var x I` locals receiving `&S{...}`. Fixed a T6 use after free: a box's destruction was not a use of its loans.
- T8 done: survey table complete for decisions 1-6; corpus re-run (logfmt past the gate; borrowing-struct 650 -> 281 errors), manifest rewritten, docs/ecosystem.md M68 section; `make ecosystem` green.
- Plan change approved (delegated): self-referential slice fields as offsets (0052 decision 7).
- T9 done: offsetfields.go rewrites qualifying slice fields into offset pairs (Go-to-Go, before planning; positions mapped back); lzw past the gate, base32/ascii85 decoders no longer borrow; a sub-slice written in place is mut(...).
- T10 done: survey column T9, corpus unchanged (make ecosystem green, blocker report identical, manifest not rewritten), 0052 decision 7 implemented, testing counts.
- T11 done (recorded): flate's pointer fields to sibling fields have no clearly sound and useful translator form; "decision needed (soundness)" with the options under Blockers (recommended: port flate in stdlib/gosrc, no translator rule). 0052 decision 7 notes record the outcome.
- The plan is ready for close-out (coordinator: full `make check` on merge; sanitize was run for the T7 fixtures; no codegen/runtime/stdlib change in T9-T11, so no sanitize/tsan needed; `make ecosystem` run in T10, green).

## Survey  (first-gate diagnostics: total / borrowing-struct)
Method: Go 1.26.2 sources (`go list -tags purego`) copied into a module, `gbc check .`.

| Package | Baseline (616b9f6) | T1 | T2 | T3 | T4 | T5 | T6 | T7 | T9 |
|---|---|---|---|---|---|---|---|---|---|
| encoding/binary | 6 / 6 | 6 / 6 | 3 / 3 | 88 / 0 | 82 / 0 | 82 / 0 | 82 / 0 | 82 / 0 | - |
| compress/flate | 15 / 14 | 14 / 13 | 14 / 13 | 14 / 13 | 14 / 13 | 14 / 13 | 14 / 13 | 14 / 13 | 14 / 13 |
| compress/lzw | 6 / 6 | 5 / 5 | 5 / 5 | 5 / 5 | 5 / 5 | 5 / 5 | 5 / 5 | 5 / 5 | 26 / 0 |
| encoding/csv | 7 / 7 | 2 / 2 | 7 / 0 | 7 / 0 | 7 / 0 | 7 / 0 | 7 / 0 | 7 / 0 | - |
| encoding/base32 | 2 / 2 | 1 / 1 | 1 / 1 | 1 / 1 | 1 / 1 | 1 / 1 | 1 / 1 | 10 / 0 | 10 / 0 |
| encoding/ascii85 | 2 / 2 | 1 / 1 | 1 / 1 | 1 / 1 | 1 / 1 | 1 / 1 | 1 / 1 | 5 / 0 | 5 / 0 |
| image | 77 / 76 | 60 / 59 | 36 / 35 | 36 / 35 | 36 / 35 | 26 / 25 | 26 / 25 | 2 / 1 | - |

T9 notes ("-": not re-measured, T9 changes only self-referential slice fields): lzw passes the borrowing-struct gate (`toRead` is two offsets into `output`); its 26 are later gates (io.ByteReader/ByteWriter, untyped shifts, method expressions, `w.write(w, ...)` receivers passed as `*Writer`, mutating `Read`/`Write` against shared interface methods). base32/ascii85 counts unchanged, but `decoder` no longer borrows (`d.out` is offsets; its `&decoder{...}` result is a plain `io.Reader`, no longer `io.Reader[_]`). flate unchanged: `f.toRead = f.dict.readFlush()` stores a slice of another struct's slice field through a method (not decision 7's shape) and `f.hl = &f.h1` is T11's.

T7 notes: image passes 24 of its 25 (the `SubImage` results are `Image[_]`); its last is `NYCbCrA` embedding the borrowing `YCbCr` (a borrowing struct inside another, 0008's one level). base32 and ascii85 pass the borrowing-struct gate: their `&decoder{...}` is an `io.Reader[_]`, and their first gate is now other translator errors (`slices.Grow`, sub-slices returned as owned slices, `encoder`/`decoder` whose mutating `Write`/`Read` do not match the library interfaces' shared methods); the self-referential `d.out = d.outbuf[0:n]` is behind those (the checker will reject the self-borrow; plan change below).

T6 notes: unchanged; the surveyed packages' boxes of borrowing structs are returned as interfaces (T7) or are self-referential (plan change request).

T5 notes: image's 25 are `&RGBA{...}`-style boxes returned into `Image` interfaces (T6/T7); `Pix` no longer reported.

T4 notes: the translator is unchanged by T4; binary's 88 -> 82 comes from main (M69 merged in between).

T2 notes: csv passes the borrowing-struct gate (its 7 are later-gate: missing `bufio.Reader.ReadSlice`, `lastRecord` aliasing, nil views); binary's 3 are `type decoder coder` (2) and the owned+borrowed `d.buf` (T3); image's 35 are `&RGBA{...}` boxes returned into `Image` interfaces (T6/T7) and `Pix` owned+borrowed (T5); base32/ascii85 `&decoder{...}` returned as `io.Reader` (T7; the self-referential `d.out` is behind it).

T3 notes: encoding/binary passes the borrowing-struct gate; its 88 are later gates (float32 and `math.Float32bits`, reflect setters, `sync.Map`, `io.ByteReader`, ranging over `*[]T` parameters, `slices.Grow`).

Corpus after T7 (2026-12-05, `-update-ecosystem`, then `make ecosystem` green): `go-logfmt/logfmt` blocked:borrowing-struct -> needs-hints, nothing else changed status (7 packages still blocked:borrowing-struct: yaml.v3, blackfriday/v2, x/mod/modfile, x/mod/zip, btree, go-md2man/v2, md2man); blocker report borrowing-struct 15 packages / 281 errors, owns-and-borrows 5 / 10.

Corpus baseline (616b9f6): 8 packages blocked:borrowing-struct; blocker report borrowing-struct 16 packages / 650 errors (unique: 374 "literal leaves F unset", 310 "passed to or returned from a function", 85 "used as a type here", 40 "both owns and borrows", 29 interfaces, 20 slices).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): design 0052 amending 0025, 0049, 0008; decisions 1-6 (empty views, definite initialization, elided borrowing-struct signatures, maybe-owned fields static then run-time, `*S[a]` boxes, `I[a]` interface values).
- 2026-12-05 (planning, delegated): empty views for unset view fields added as the zero-value half of definite initialization (corpus: 374 of 650 diagnostics).
- 2026-12-05 (planning, delegated): GBC's elided result (borrows every reference argument, 0008) stands in for Rust's elision; named lifetimes only where a parameter is stored into another parameter's struct.
- 2026-12-05 (planning, delegated): writes through maybe fields: `mutmaybe` (borrowed state exclusive) so no run-time panic; `maybe` read-only; no move-out.
- 2026-12-05 (planning, delegated): owning stores at constructions of non-escaping structs are hoisted into locals before any run-time maybe field is used.
- 2026-12-05 (planning, delegated): no clones introduced by these rules (open question 2).

- 2026-12-05 (T1): the empty array is one per field (`gbcNone_S_f`), declared after the struct in its own file, so its element type is written where the struct's imports are; empty views only for non-generic structs of the literal's own package.
- 2026-12-05 (T1): a struct rejected for another reason still reports its unset/zero sites, for the fields that were stored borrowed data (honest first-gate counts).

- 2026-12-05 (T2): a `*S` result is held as a value only where its every use is `v.f`, `v.M()`, `*v` (Copy S), an argument for a `*S` parameter or a return of the same S; otherwise the struct is rejected with "holds a S by value in GBC" (no aliasing Go's pointer could observe).
- 2026-12-05 (T2): a value-result function whose returns are all literals is an inferred constructor with a named lifetime (`S[a]`); others are elided. Inferred constructors are registered after the borrow decision, so they never make a struct borrow.
- 2026-12-05 (T2): a field of a borrowing struct only stored owned data stays owned (0025 decision 1, previously every slice/pointer field became a borrow).
- 2026-12-05 (T2): `type S T` (T a struct) storing borrowed data is rejected with its own message; giving S T's field list is left to a later task (draft `aliasFields` in the scratchpad, not committed).
- 2026-12-05 (T3): a store is hoisted only from a literal initializing a local used through fields, methods and call arguments outside closures/go/defer, with no calls before the owned value in the literal; anything else keeps "both owns and borrows" until T5.
- 2026-12-05 (T3): a parameter stored into a mutview field is borrowed mutably everywhere the struct is built (the field mode is per struct), e.g. `func decode(buf mutview[byte], n int)`.
- 2026-12-05 (T3): `type S T` gets T's field list only for a non-generic struct T of the same file, without embedded fields and with no S/T conversion written (a conversion would need T to carry S's lifetime).

- 2026-12-05 (T4): maybe/mutmaybe only as the whole type of a field of a borrowing struct, with elements without references or destructors (an owned, re-sliced state cannot tell which elements are live); `cap`, `append`, `&s.f`, `mut(s.f)` rejected.
- 2026-12-05 (T4): a variable initialized from a maybe field is a `view[T]` (shared reborrow of the field); `mut(s.f[i:j])` for a mutable one.
- 2026-12-05 (T4): a view of a maybe field borrows the struct (rootLoans of the field place), so a method returning it cannot give it the struct's lifetime `a`: decision 3's "method result takes the struct's lifetime" applies to view fields only (0052 T4 notes; SubImage's example corrected).
- 2026-12-05 (T4): writes through a read-only maybe are rejected by the borrow checker (mutability), not the type checker, so every write path (index assignment, mut borrow, take, mut methods on elements) is covered at one place.
- 2026-12-05 (T5): a maybe field only when hoisting (4a) does not apply, declared alone in a non-generic struct, numeric/bool (or arrays of them) elements, no `append` among its owning stores; `maybe` unless written through, then `mutmaybe`.
- 2026-12-05 (T5): a local initialized by `make` or a literal and stored into a literal returned by its function counts as an owning store (it moves in; the checker rejects any other use of it).
- 2026-12-05 (T5): a copy of a struct with a maybe field is rejected in the translator ("may own the array of its field"), as for `mut` fields; Go's copies share the array.
- 2026-12-05 (T5): fixtures that showed "both owns and borrows" for `[]byte` (`fail/borrowing.go`, `suggest/stored.go`) now use `[]string`, which stays rejected.
- 2026-12-05 (T6): a box holds one loan set (the union of its struct's lifetime positions), not one per position as the task description says: sound, less precise (a `*S[a, b]` parameter cannot return `b`'s data alone); per-position box sets left open (0052 T6 notes).
- 2026-12-05 (T6): boxes only of non-generic borrowing structs; a box of a borrowing struct in a lifetime-free interface is a lifetime error (T7 adds `I[a]`).
- 2026-12-05 (T6): the translator emits box fields only (a `*S` field every literal sets to a new `&S{...}`, never assigned); a `*S` result copied by callers keeps T2's rejection; such structs' constructors elide lifetimes.
- 2026-12-05 (T6): `lifetime_annots_types.go`'s `var b *U` is no longer an error (decision 5 allows `*U` where U is).

- 2026-12-05 (T7): `I[a]` is the interface type with a mark (`LifeIface`) and `Life`; `I[_]` spells the elided form (the translator always emits it: a sub-image borrows its receiver, where a maybe field's owned state lives, so a named `a` would not check). It is not identical to `I`, so neither `I[a]` nor references to it convert to lifetime-free forms.
- 2026-12-05 (T7): an `I[a]`'s destruction always uses its loans (its dynamic type may have a `Drop`, as Rust's drop check of `Box<dyn I + 'a>`): sound, and the borrow lasts to the end of the value's scope; translations keep sub-images in helper functions.
- 2026-12-05 (T7): a type assertion on `I[a]` lends `S[a, ..., a]`, through `mut[I[a]]` mutably too: borrowing structs are covariant (their fields point to data without references), so the converted `S[b, ...]` is an `S[a, ...]`.
- 2026-12-05 (T7): a box `*S[a]` is now a use of its loans at its destruction when `S` (or its fields) has a `Drop` (`types.HasUserDrop` looks through boxes); T6 missed it, a use after free under ASan (`adversarial_gbc.go` boxDropUAF).
- 2026-12-05 (T7): only a declared function's single named-interface result and a local `var x I = &S{...}` become `I[_]`; boxes passed as interface arguments, assigned later, returned among several results or from function literals keep "stored in a box".

- 2026-12-05 (planning, delegated): the self-referential plan change request approved for slice fields (0052 decision 7, offsets into the struct's own array); pointer fields to sibling fields left to T11 (flate also stores a global and nil into them, so a selector alone does not cover it).

- 2026-12-05 (T9): the offset rewrite is a Go-to-Go source rewrite after type checking (offsetfields.go); the rewritten sources are type-checked and translated as any input (the rest of the translator never sees the slice field), positions mapped back to the original (lines unchanged; inside a rewritten range, its start). Falls back to the original sources if the rewrite does not type-check.
- 2026-12-05 (T9): `s.f = s.f[i:j]` and `s.f[i:j]` with a high bound keep the slice (rejected), unlike the amendment's "checking i <= j <= len": Go allows j up to the capacity, and offsets cannot tell nil (cap 0) from `g[k:k]` (cap len(g)-k), so a len check would panic where Go does not. Only `[i:]` re-slices are rewritten.
- 2026-12-05 (T9): any copy of the struct value (a value use of `*p`, an S argument/result, a value receiver, S by value inside another type, a literal setting f, a positional literal) keeps the slice: Go's copy keeps pointing into the original's array.
- 2026-12-05 (T11): no translator rule for pointer fields to sibling fields; flate's case recorded as "decision needed (soundness)" (Blockers), recommended a stdlib port instead.
- 2026-12-05 (T9): general translator fix found on the way: a sub-slice written in place (`xs[a:b][i] = v`, `++`, `&`) is `mut(xs[a:b])` (planWrittenSubs), previously "cannot assign to temporary value".
- 2026-12-05 (coordinator, delegated): T11 flate pointer-to-sibling fields → option 4: no translator rule (none is clearly sound and useful); flate is ported in stdlib/gosrc by M71 (enum selector, immutable fixed table, bit reader split from the tables). Options 1-3 not taken; nothing weakened.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- APPROVED 2026-12-05 (delegated; plan "Plan changes", tasks T9-T11, 0052 amendment decision 7): the slice-offset rewrite outputs owned GBC without references that the checkers verify like any other code, so it adds no ownership rule and weakens no rejection. Pointer fields to sibling fields (flate) only to be decided (T11). Original request:
- Self-referential fields (`compress/flate` `f.hl = &f.h1`, `f.toRead = f.dict.readFlush()`; `compress/lzw` `r.toRead = r.output[:]`; `encoding/base32`/`ascii85` `d.out = d.outbuf[0:n]`): not expressible with lifetimes, outside the trio. Proposed follow-up: an index rewrite (a slice field only ever assigned sub-slices of the same struct's array field becomes an offset range into it; a pointer field only ever assigned `&s.f`/`&s.g` of the same struct becomes a selector). Needs a design decision in a planning session.

## Blockers
- DECISION NEEDED (soundness), M68 T11, 2026-12-05: compress/flate's pointer fields to sibling fields. `decompressor.hl`/`hd *huffmanDecoder` are assigned `&f.h1`/`&f.h2` (siblings), `&fixedHuffmanDecoder` (a package-level variable written once under `fixedOnce.Do` in `fixedHuffmanDecoderInit`) and nil (`f.hd = nil`, tested by `f.hd == nil`); their only value use is `f.huffSym(f.hl)` / `f.huffSym(f.hd)`, where `huffSym` takes `f` mutably (it writes `f.b`, `f.nb`, `f.err`) and reads `*h`. No translator option is both clearly sound and useful for it, so none was chosen. Options:
  1. Selector tag (`hl` -> an int naming `h1`/`h2`, an accessor or inline switch at each use), only when every store is `&x.h` of a sibling field of the same value (no nil, no global), with T9's copy restrictions. Sound (a Go-to-Go rewrite the checkers verify), but flate does not qualify (nil and a global are stored), and even if it did, `f.huffSym(f.hl)` lends `*f` mutably and `f.h1` shared at once: the checker rejects the aliasing (Rust does too). No surveyed beneficiary: not implemented.
  2. Nil as tag 0: value uses either panic at the use (differs from Go where the callee tests for nil) or need an option type GBC does not have. A semantics decision (behaviour), not taken.
  3. The global as a target: a reference held in a struct to a package-level variable that is written after initialization. Sound only if the global is frozen after its once-initialization; GBC has no such rule (global-mutation class). Soundness decision, not taken.
  4. (Recommended) No translator rule; port flate in `stdlib/gosrc` (a later stdlib plan): keep an enum for the selected table, make the fixed table an immutable value computed once, and split `huffSym`'s bit-reader state from the tables so the mutable borrow of the reader and the shared borrow of a table are disjoint. Also `f.toRead = f.dict.readFlush()` (a sub-slice of `f.dict.hist`, another struct's owned slice, returned by a method): outside decision 7 (not an array field of `f`); the port can return offsets from `readFlush`.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Surveyed the seven packages and the corpus (baseline above), wrote 0052 and the amendments to 0025/0049/0008, the plan, tasks and this file.

### Session: 2026-12-05, implementation (T1)
- Empty views and definite initialization in the translator (zerofields.go); translate run and fail fixtures; survey after T1 (table). translate tests, driver fail/gocompat fixtures green.

### Session: 2026-12-05, implementation (T2)
- boxlocals.go (value results, local boxes, inferred constructors, use checks), elided parameter lifetimes, named lifetime for a parameter stored into a `*S` parameter; translate fixtures struct_args, fail/struct_values; Go fail fixture struct_args and two adversarial cases. Found and fixed: a translator panic on `type decoder coder` (encoding/binary) and owned-only fields turned into views. Survey after T2 (table).

### Session: 2026-12-05, implementation (T3)
- hoiststores.go (hoisted owning stores, `type S T` field lists), mutable borrow of parameters stored into mutview fields (modes.go); translate fixtures struct_hoist and fail/struct_hoist; borrowing.go and suggest/stored.go changed to a returned owned struct (the local one is now hoisted, soundly). Survey after T3 (table).

### Session: 2026-12-05, implementation (T4)
- maybe/mutmaybe kinds in types (resolution, coercions, re-slice), IR (conversion and re-slice builtins), borrow checker (read-only maybe elements, no move-out, lifetime positions) and codegen ({ptr, len, own}); GBC-syntax run fixture (equals the equivalent Go program), two fail fixtures, three adversarial cases; sanitize green. Survey after T4 (table).
### Session: 2026-12-05, implementation (T5)
- Translator maybe fields (maybefields.go): eligibility, owning stores incl. returned fresh locals, elided method results, copy rejection; translate run and fail fixtures, a Go fail fixture for the checker's side; struct_hoist/borrowing/stored fixtures updated. Survey: image 36 -> 26.
### Session: 2026-12-05, implementation (T6)
- `*S[a]` in types (Borrows/Lifetimes through boxes, field lifetimes required, owned interfaces rejected), checker unchanged beyond that (one loan set per box, verified on multi-lifetime probes); translator box fields (boxfields.go) with a fixpoint; GBC-syntax run/fail fixtures, adversarial cases, translate run/fail fixtures, Go fail fixture.
### Session: 2026-12-05, implementation (T7)
- `I[a]`/`I[_]` in types (iface.go, check.go, types.go): parsing, borrowing, identity, conversions in and out, assertions; destruction of `I[a]` and of borrowing boxes uses the loans (fixes a T6 use after free); borrow note naming the destruction. Translator `ifaceresults.go`; unset maybe fields in literals are zero. GBC-syntax run/fail fixtures, four adversarial cases, translate run/fail fixtures, two Go fail fixtures. Survey: image 26 -> 2, base32/ascii85 past the gate.
### Session: 2026-12-05, implementation (T8) and planning (delegated)
- Plan change request for self-referential fields approved (0052 decision 7, tasks T9-T11). Corpus re-run and manifest rewrite, docs/ecosystem.md M68 section, `make ecosystem` green.
### Session: 2026-12-05, implementation (T9)
- offsetfields.go (candidates, use classification, copy/containment checks, rendering, position remap), translateOnce re-translation, planWrittenSubs; translate run fixture struct_offsets and three fail fixtures (struct_offsets, struct_offsets_check, struct_offsets_slice3). Survey: lzw 5/5 -> 26/0; base32/ascii85 decoders no longer borrow.
### Session: 2026-12-05, implementation (T10)
- make ecosystem green with no status change (report: borrowing-struct 15 / 281, owns-and-borrows 5 / 10, as after T7); docs (0052 status, testing counts).
### Session: 2026-12-05, implementation (T11)
- Read flate's stores and uses of `hl`/`hd` (`&f.h1`, `&f.h2`, `&fixedHuffmanDecoder`, nil; `f.huffSym(f.hl)` with `huffSym` writing `f`); recorded the options as "decision needed (soundness)"; 0052 amendment note.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
