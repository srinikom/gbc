---
id: M94-translator-corpus-gaps-4
title: Translator corpus gaps 4
status: queued
priority: 71
summary: Bugs left by M91, M73, M74, M75 and M84, starting with corpus blockers
---

# M94: Translator corpus gaps 4

Queued 2026-12-06 from M91's close-out. Not planned or approved yet.

## Goal
Fix the translator and library bugs recorded but not fixed by M91 and
the Wave 4 plans (see their progress files and retrospectives). Known:
- semver's functions take pointer parameters that become borrowed
  parameters and stop matching the defined function type in a map;
- borrowed pointers kept in a map (dirhash's `*zip.File`): needs a design;
- `errors.ErrUnsupported` (the checker's built-in errors package),
  `io.MultiWriter`, `ioutil.Discard` as `io.Discard`;
- a missing key's closure in a map of closures panics with a message
  different from Go's nil-call panic;
- errgroup: `sync.Once`, `var g Group` needing an arc;
- M84: `errors.As` inside larger expressions, `have[d.Name] = d`
  partial move, strconv.QuotedPrefix;
- M75: a function returning `&wg` prints unparsable GBC; `x, ok :=
  v.(T)` on a mutable interface reference; `&exec.Cmd{...}` literals;
  `Header.Clone` of an empty header; header values with newlines in
  the client;
- M74: `e.Value == nil`; returning `e.Value` as an owned `any`.
- function registries through `//gbc:registry` (M90) for function values.

## Constraints
- Never weaken a borrow-checker rejection; soundness choices go to the
  human. Run and fail fixtures for ownership fixes; corpus re-run.
