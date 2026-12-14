---
id: M82-image
title: image, color, draw and the gif, jpeg and png codecs
status: done
priority: 71
approved: 2026-12-09
shipped: 2026-12-11
approval: delegated by the human (2026-12-09); soundness decisions of design 0081 by the human (2026-12-09): 1 (A), 4 (a) (static function parameters, amending 0013 and 0048)
summary: The image packages: Image interfaces over owned pixel buffers, draw, and the three codecs
---

# M82: image, color, draw and the gif, jpeg and png codecs

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Approved 2026-12-09 under the human's delegation (design 0081), on main
897265f8.

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 2

## Retrospective
Closed 2026-12-11 (close-out under the human's delegation, for the
coordinator by lane e).
- **Shipped:** `image`, `image/color` and `image/color/palette`
  lowered from Go 1.26.2 with owned pixel buffers, `SubImage` an owned
  copy typed `image.Image[_]` that keeps its parent shared-borrowed,
  drawing into a sub-image a translate error, `//gbc:clone` through
  the GBC-only `image.Owned`; predefined color models as concrete
  types, palette globals by the element-wise interface-global rule
  (T1, 90192b15, corpus re-run 1995e00b; d1 (A), the human; d2, d3);
  `image/internal/imageutil` and `image/draw` with `dst` lent mutably
  and `src`/`mask` shared (T2, 7d5bbe4b; d2); the format table of
  owned codecs behind a mutex and `image/png` (T3, f7613b4c; d4, d6);
  static function parameters `func(static, ...)` (named functions or
  capture-free literals; Copy, Send, Sync, storable), turning on
  `image.RegisterFormat` and `color.ModelFunc` (T4, f0d8390e; 0081
  4 (a), the human, amending 0013 and 0048; also used by M81's
  `expvar.Func`); `image/gif` with per-frame palette copies and a
  gif-local LZW (T5, 4b1ae769; d5); `image/jpeg` with the visible
  image built directly and a buffered encoder (T6, 462c1093; d6);
  wrap-up: `image_thumbnail` gocompat fixture, bench/image, docs,
  sanitizer runs (T7, 35aa7049). Design 0081 implemented.
- **Results:** docs/stdlib-coverage.md: image 181 of 181 names, color
  20 of 20, draw 8 of 8, gif 5 of 5, jpeg 5 of 5, png 8 of 8, palette
  (no functions); 131 of 176 packages. Differential tests
  TestStdDifferentialImage, TestStdDifferentialDraw,
  TestStdDifferentialPNG, TestStdDifferentialGIF,
  TestStdDifferentialJPEG; fuzz targets FuzzPNG, FuzzGIF, FuzzJPEG
  (each also under GBC_SANITIZE=1). bench/image (docs/performance.md):
  encoding and drawing at or above Go's, PNG decoding ~0.53x Go's,
  JPEG decoding ~0.67x.
- **Decisions:** defaults under the delegation of 2026-12-10, pending
  review (progress/M82 Decisions; the human accepted the cloneable
  colors and models and the `//gbc:unsupported` translate error on
  2026-12-11), among them: `color.Color` and
  `color.Model` cloneable; unnamed-to-defined slice assignability
  (`[]color.Color` as `color.Palette`); a use of a library function
  marked `//gbc:unsupported` a translate error (also for four existing
  library functions); an interface declaring Go's `SubImage` a
  translate error; `image.Codec`/`RegisterCodec` and
  `color.SameModel` as GBC-only API; `image.Decode` through its own
  4 KiB buffer; an empty palette or `GIF.Disposal` the same as nil;
  borrowing structs lent to interface parameters the callee only
  lends; the `func(static, ...)` spelling, static values only the
  function or literal itself (not a local bound to one), nil allowed;
  `color.ModelFunc(f)` as a package-level interface initializer; gif's
  and jpeg's encoders buffering every writer in 4096 bytes. None
  accepts more than the design states.
- **Surprises:** a nil-able library parameter (`ref[T, nil]`) lent a
  box as `&*p`, a nil dereference (fixed in T5, also for math/big's
  nil-able parameters); png's sticky inflater error lost its type
  (FuzzPNG; maintenance 7e30337b); `*q = v` through a pointer to a
  library value type (maintenance 55dde85d, with T2); a named function with
  an interface parameter passed to a library callback and also used as
  a value fails to translate (the open translator gap below; a draft
  fix was not landed).
- **Follow-ups:** in M108: the library-callback gap above (the draft
  on branch lane-d-wip changes the parameter modes of stored and
  passed functions and needs design); PNG and JPEG decoding speed
  (not profiled). Still open from 0081: moving instead of copying a
  sub-image of a value not used again; parallel drawing into disjoint
  bands.
- Full check green at 35aa7049 (coordinator batch run 2026-12-11,
  EXIT=0); T1-T5 also cite the earlier one at b6ffe0a4.
- Commits: `git log --grep '^M82'`.

## Goal
`image` types own their pixel slices (`RGBA.Pix`). Go's `SubImage`
aliases the parent's pixels; that one store makes the translator infer
every image type as a borrowing struct, which then cannot be in
`image.Image` values, slices (`gif.GIF`), type switches or boxes.
Design 0081 decides what a sub-image is (the human: an owned copy that
keeps its parent borrowed) and keeps image values owned. `image/draw` (181 translate diagnostics) works
through interfaces over borrowed images. The codecs need `compress/*`
(M71) and `hash/crc32` (M70).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `image` | 2102 | 77 | borrowing-struct 59, translate 18 |
| `image/color` | 720 | 13 | translate 13 |
| `image/color/palette` | 511 | 1 | pkg:image/color 1 |
| `image/draw` | 1084 | 200 | translate 181, unsupported 16, pkg:image 1, pkg:image/color 1 |
| `image/gif` | 1107 | 46 | translate 32, pkg-member:io 5, pkg:compress/lzw 2, pkg:image 2 |
| `image/jpeg` | 2769 | 46 | translate 34, unsupported 4, pkg:image 3, pkg-member:io 2 |
| `image/png` | 1785 | 80 | translate 68, pkg:compress/zlib 2, pkg:encoding/binary 2, pkg:hash/crc32 2 |
| **total** | 10078 | 463 | |

Re-survey 2026-12-09 (one module, packages seeing each other; first
gate): image 2, color 12, palette 2, draw 31, png 12, jpeg 9, gif
(stops in draw). The old `pkg:` and `pkg-member:io` blockers are gone
(M67, M70, M71 done). Size: ~10k lines of Go, seven session-sized
tasks; the codecs are M71-sized ports each. No split.

## Depends on
- M68-owning-struct-fields, M71-compression-archives (png, gif),
  M70-encodings-hashes-text (crc32, binary), M67-internal-std-packages
  (image/internal/imageutil): all done.

## Open questions (answered by 0081)
- `SubImage` shares the parent's pixels: decision 1 (A), the human: an
  owned copy that keeps the parent shared-borrowed while it lives.
- `image.RegisterFormat`: the standard codecs register owned format
  objects behind a mutex (delegated); user formats through static
  function parameters (decision 4 (a), the human; T4).

## Out of scope
- Parallel drawing into one image from several goroutines.
- Drawing into a sub-image (rejected with advice; 1 (A)).
- x/image formats.

## Decided
- The human, 2026-12-09: 0081 decision 1 (A): `SubImage` returns an
  owned copy of the bytes Go would share, typed so it keeps the parent
  shared-borrowed while it lives; drawing into a sub-image is a
  translate error; `//gbc:clone` gives an independent copy.
- The human, 2026-12-09: 0081 decision 4 (a): static function
  parameters (named functions or capture-free literals, checked at the
  call site; Copy, Send, Sync, storable), recorded in 0081 as an
  amendment of 0013 and 0048; it also serves M81 (`expvar.Func`) and
  `crypto.RegisterHash`'s shape. Implemented in T4.
- Delegated, 2026-12-09: image types own their buffers and are
  Send/Sync; YCbCr/NYCbCrA planes are separate allocations (d2).
- Delegated: `draw` takes `dst` as a mutable and `src`/`mask` as shared
  borrowed interfaces; the same image as both stays the checker's
  rejection; parallel drawing into one image is a listed limitation (d2).
- Delegated: `color`'s predefined models are concrete types; palette
  globals accepted by extending the interface-global rule element-wise
  (d3).
- Delegated: the standard codecs register owned format objects in a
  mutex-guarded table (M72's precedent), so `image.Decode` works, also
  during initialization (d4).
- Delegated: `NewPaletted` owns its palette; gif copies the global
  color table per frame (d5).
- Delegated: png pools only scratch buffers, jpeg builds the visible
  image directly, readers/writers as in M71 (d6).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Tasks
[M82-image.tasks.yaml](M82-image.tasks.yaml). Design:
[0081](../../docs/design/0081-image.md) (`Status: accepted`).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | image, image/color, palette with owned pixels; SubImage per 0081 d1 (A); color models as concrete types | — |
| T2 | image/internal/imageutil and image/draw over borrowed interfaces | T1 |
| T3 | Format table of owned format objects and image/png | T2 |
| T4 | Static function parameters (0081 4 (a), amends 0013/0048): user RegisterFormat, color.ModelFunc | T3 |
| T5 | image/gif (frames, per-frame palettes, lzw) | T3 |
| T6 | image/jpeg (visible image built directly, encoder) | T3 |
| T7 | Wrap-up: gocompat fixtures, bench, stdcov, docs, full make check | T1-T6 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | T4 added at approval (static function parameters, 0081 4 (a)); the draft's gif, jpeg and wrap-up tasks renumbered T5-T7 | the human (decision), planning, delegated (task) |
