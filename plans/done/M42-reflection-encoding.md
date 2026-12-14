---
id: M42-reflection-encoding
title: Struct tags, type descriptors, a read-only reflect, encoding and templates
status: done
approved: 2026-12-05
shipped: 2026-12-05
priority: 6
summary: Struct tags and compiler-emitted reflection data, a public read-only reflect subset scoped by the corpus decoders (Value borrows its target), and encoding/json (v1 and v2 core calls) on an internal mut[any] write path, then encoding/xml and text/template (0038, amended 2026-12-05)
---

# M42: Struct tags, type descriptors, a read-only reflect, encoding and templates

Approved 2026-12-05 under the human's delegation (planning approval for
the queue delegated to the plan agent, 2026-12-05, except soundness
risks): design in
[0038](../../docs/design/0038-type-descriptors.md) "Amendment
(2026-12-05, delegated)", tasks rewritten for the new scope. One part is
**not** decided: public setters on `reflect.Value` (amendment A4,
"decision needed (soundness)", in progress Blockers).

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`).

**Revised scope (human, 2026-12-05): a public, read-only `reflect`
subset.** `reflect` blocks 13 corpus packages with 219 errors (decoders:
`toml`, `yaml`, `mapstructure`, `go-querystring`; `pflag`, `logfmt`).
On top of the type descriptors (0038 decisions 2-3), M42 also provides
a public `reflect` subset scoped by what those packages use (expected:
`TypeOf`, `ValueOf`, `Kind`, `NumField`, `Field`, `Tag`, `Elem`,
`Index`, `Len`, `Interface`, and setters on addressable values), with
ownership rules for `Value` (a borrow of the inspected value; setters
only through `mut`). This reverses 0038's "no public reflect" and needs
an amendment to 0038 (decision needed in planning: which calls, and
how `Value` borrows and moves). The tasks file is rewritten when this
plan is reactivated.

Moved back to queued 2026-12-03 (human): not part of branch `go-compatible-directives`. No task started. Its 2026-11-21 approval is kept for reference; reactivating it is a planning decision.

Queued 2026-11-21 from the Go by Example run (M37 has the table);
planned in the 2026-11-21 planning session.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** struct tags (T1); reflection data in type descriptors (T2); public read-only reflect (T3); encoding/json encoding (T4) and decoding on json's own internal write path (T5); encoding/json/v2 core calls over v1 and slog JSON values via json (T6); encoding/xml Marshal/Unmarshal (T7); text/template with method tables and root+path values (T8, design 0038 A6); ecosystem re-run and docs (T9). Plan changes: Go by Example json is `shape` (Go's v2 map order); fmt calls Go value-receiver String/Error on non-Copy types so xml is `ok`.
- **Results:** differential tests against Go for json encode/decode, v2, slog, xml and templates under the leak check; FuzzJSONUnmarshal (~646k inputs) and FuzzTemplate (1.08M runs) clean; Go by Example json (shape), xml and text-templates ok; ecosystem blocked:reflect 10 → 7 packages, reflect errors 219 → 40; full test suite green on the merge at fccea3d.
- **Surprises:** two rebases onto moving main (M58, M61 descriptor fields); slog now links json and reflect (hello world 246 → 424 KB); FuzzTemplate found two runtime fmt bugs (multi-byte verbs, lost flags on unknown verbs), fixed.
- **Follow-ups / decisions needed:** public reflect setters (soundness, human); empty non-nil slices encoding as null (semantics, design 0024); Execute with a direct struct/slice/map value treated as a pointer; `&sb` (strings.Builder) rejected as io.Writer for Go-input std functions; Marshal of a nil pointer variable panics; `gbc translate` reports text/template as not a standard-library package; `p := s.P; s.P = nil` makes p a borrow.
- Commits: `git log --grep '^M42-reflection-encoding'`.

## Goal
Go programs can inspect values with a read-only `reflect` (the calls the
corpus decoders read with) and encode and decode JSON with
`encoding/json` (struct tags, `omitempty`, maps, `any`, `Marshaler`),
matching Go; Go by Example's json builds and matches `go run`
(`GOEXPERIMENT=jsonv2` on the Go side), then xml and text-templates.

## Design
[0038-type-descriptors](../../docs/design/0038-type-descriptors.md)
(`Status: accepted`, amended 2026-12-05). Decisions 1, 2, 4-7 of the
2026-11-21 session stand; the amendment adds:
- **A1** `reflect.Type`: a struct handle to static reflection data
  (unforgeable, never dangles); `Equal`/`IsNil` replace `==`.
- **A2** `reflect.Value[a]`: a shared borrow with the target's lifetime;
  everything derived from it (fields, elements, map entries, pointees)
  has the same lifetime; `Interface()` returns `ref[any, a]` (never an
  owned copy); no setters.
- **A3** writes (json decoding) go through an exclusive `mut[any]`
  borrow with package-private externs that reborrow per step and drop
  what they overwrite.
- **A4** public setters: decision needed (soundness), not in M42.
- **A5** granularity: reflection data for every descriptor of programs
  that link `reflect`, none otherwise.

## Decided (2026-12-05, delegated)
- **Which reflect calls?** The read calls the corpus decoders use
  (amendment table): `TypeOf`, `ValueOf`, `Indirect`, `Type`
  (`Kind`/`Name`/`String`/`PkgPath`/`Size`/`Elem`/`Key`/`Len`/
  `NumField`/`Field`/`FieldByName`), `StructField`, `StructTag`
  (`Get`/`Lookup`), `Value` (`Kind`/`Type`/`IsValid`/`IsNil`/`IsZero`/
  `Len`/`Cap`/`Index`/`NumField`/`Field`/`FieldByName`/`Elem`/`Int`/
  `Uint`/`Float`/`Bool`/`String`/`Interface`/`CanInterface`/`CanSet`/
  `CanAddr`/`MapIndex`/`MapRange`), `MapIter`. `MapKeys` is left out (a
  slice of borrowing values is not expressible: GBC slices hold no
  references); `MapRange` covers it.
- **How does a Value borrow?** A2: `Value[a]` holds `ref[any, a]`;
  derived values share `a`; the borrow checker's ordinary rules then
  forbid writing, moving or dropping the target while a Value lives
  (fixtures).
- **Interface()?** Returns a borrow (`ref[any, a]`): no owned alias;
  owning copies are explicit clones.
- **Setters?** Not public (A4: decision needed, soundness); json's
  decoder uses A3's internal write path.
- **Granularity?** A5, measured on the benchmark programs (T2).
- **json signatures?** Decision 4 as written: `Marshal(v ref[any])`,
  `Unmarshal(data view[byte], v mut[any])`; the translator maps Go's
  `&x` through the std signatures.
- **slog JSON values?** M41's JSON handler writes non-basic `KindAny`
  values as `%+v` strings pending this plan; T6 switches it to
  `json.Marshal`, as Go's handler does.

## Constraints
- Values built or walked through descriptors obey GBC ownership (no
  leaks on decode errors: `-leakcheck` fixtures); reflection never
  writes through a shared borrow or produces an owned alias.
- Descriptors carry reflection data only in programs that link
  `reflect`; code size of the benchmark programs unchanged (measured).
- Concurrent work (M56, M58, M60, M61, M41 T4) owns the translator's
  general paths, `stdlib/unicode` and `regexp`: translator changes here
  stay specific to `reflect`/`json` names.
- Depends on M37, M41 (`bytes`, slog) and M38.

## Out of scope
Public `reflect` setters (A4, until decided), `reflect.DeepEqual`,
`Implements`, `Method`/`Call`, `MakeFunc`, type constructors (`SliceOf`,
`MapOf`), `html/template`, `encoding/gob`, `encoding/csv`.

## Acceptance (milestone)
- `make gobyexample`: json `ok` (or `unordered`, see T5); xml and
  text-templates `ok` (T7, T8).
- Differential tests vs Go (reflect reads, json v1, v2 with
  GOEXPERIMENT, xml, text/template); fuzz `json.Unmarshal` and the
  template parser 120 s clean; `make check`, `make sanitize` green.
- 0038 `Status: implemented (M42)`; 0001 (struct tags), 0014,
  gbc_vs_go, `docs/limitations.md`, `docs/performance.md` (code size,
  json speed vs Go), `docs/testing.md` updated; the corpus re-run and
  the `blocked:reflect` change reported.

## Tasks
[M42-reflection-encoding.tasks.yaml](M42-reflection-encoding.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Struct tags (decision 1) | — |
| T2 | Reflection data in descriptors (A5), measured | T1 |
| T3 | Public read-only `reflect` (A1, A2), fixtures, translator | T2 |
| T4 | `encoding/json` v1 encoding (Marshal, MarshalIndent, Encoder, Marshaler, Valid/Compact/Indent) | T3 |
| T5 | `encoding/json` v1 decoding (A3 write path; Unmarshal, Decoder, Unmarshaler, `any`), differential tests, fuzz | T4 |
| T6 | `encoding/json/v2` core calls; slog JSON values; Go by Example json | T5 |
| T7 | `encoding/xml` (decision 5) | T5 |
| T8 | `text/template` (decision 6); fuzz parser | T3 |
| T9 | Corpus re-run, docs, milestone acceptance | T6, T7, T8 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-05 | Re-scoped (above): a public read-only `reflect` subset on the descriptors, scoped by the corpus decoders; 0038 amendment needed; tasks to be rewritten at reactivation. | human |
| 2026-12-05 | Reactivated: 0038 amended (A1-A5; public setters left as a soundness decision), tasks rewritten (T1-T9). | plan agent under the human's delegation |
| 2026-12-05 | T6 acceptance: Go by Example json is `shape` (with `env=GOEXPERIMENT=jsonv2`), not `ok`/`unordered`: Go's encoding/json/v2 writes map entries in random order within a line. | approved: the human's delegation of 2026-12-05 (coordinator) |
| 2026-12-05 | T7 acceptance: Go by Example xml ok after the fmt value-receiver String fix | approved: the human's delegation of 2026-12-05 (coordinator) |
