---
id: M42-reflection-encoding
title: Struct tags and reflection-based encoding
status: queued
priority: 42
summary: Struct tags and a compile-time alternative to reflect, so encoding/json, encoding/xml and text/template programs build and translate
---

# M42: Struct tags and reflection-based encoding (draft)

Queued 2026-11-21 from the Go by Example run (M37 has the table).

## Goal
Make json, xml and text-templates build, translate and match `go run`.
GBC rejects struct tags ("struct tag is not supported") and has no
`reflect`; `encoding/json`, `encoding/xml` and `text/template` are
built on reflection in Go.

## Open questions (resolve before activating)
- **Mechanism:** compiler-generated marshal/unmarshal code per type
  (derive-style, like serde), a restricted compile-time reflection API,
  or a run-time type descriptor table? GBC values have ownership, so
  `Unmarshal` must build owned values, not write through `interface{}`
  pointers.
- **API shape:** `json.Marshal(&v)` / `json.Unmarshal(data, mut(v))`;
  `map[string]any` decoding needs an owned dynamic value type.
- **json v1 or v2?** The Go by Example json example imports
  `encoding/json/v2`, which Go 1.26 only builds with
  `GOEXPERIMENT=jsonv2`.
- **text/template:** field and method lookup by name at run time; a
  restricted template language checked at compile time instead?
- **Design doc** required (struct tags are user-visible syntax).

Tasks are written when this plan is activated, not before.
