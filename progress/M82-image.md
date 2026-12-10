# Progress: M82-image

## Current State  (rewritten each session)
T1 done (2026-12-10, lane d): image, image/color, image/color/palette lowered from Go's source; SubImage an owned copy typed Image[_] (0081 1 (A)) with the translator's end-of-use, draw-into, //gbc:clone (image.Owned) and subImager rules. image has no format.go yet (Decode, DecodeConfig, RegisterFormat, ErrFormat come with T3). Next ready task: T2 (image/internal/imageutil and image/draw).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0081 decision 1 (A): `SubImage` returns an owned copy of the bytes Go would share, typed `Image[_]` so it keeps the parent shared-borrowed while it lives; drawing into a sub-image is a translate error; `//gbc:clone` gives an independent copy.
- 2026-12-09 (the human, soundness): 0081 decision 4 (a): static function parameters (only named functions or capture-free literals, checked at the call site; Copy, Send, Sync, storable in tables and registries), recorded in 0081 as an amendment of 0013 and 0048; also serves M81's `expvar.Func`, template `Funcs` later, and `crypto.RegisterHash`'s shape. Task T4 added.
- 2026-12-09 (planning, delegated): image types own their buffers and are Send/Sync; YCbCr/NYCbCrA planes are separate allocations (0081 d2).
- 2026-12-09 (planning, delegated): `draw` takes `dst` mutable and `src`/`mask` shared; the same image as both stays the checker's rejection; parallel drawing into one image is a limitation (d2).
- 2026-12-09 (planning, delegated): predefined color models are concrete types; palette globals by extending the interface-global rule element-wise (d3).
- 2026-12-09 (planning, delegated): the standard codecs register owned format objects in a mutex-guarded table (d4).
- 2026-12-09 (planning, delegated): `NewPaletted` owns its palette; gif copies the global color table per frame (d5).
- 2026-12-09 (planning, delegated): png pools only scratch buffers; jpeg builds the visible image directly (d6).

- 2026-12-10 (T1, default taken under the human's delegation of 2026-12-10, pending review): `color.Color` and `color.Model` embed `cloneable` (0039), so palette entries, Uniform colors and models can be returned as owned interface values; every color and model type must be cloneable.
- 2026-12-10 (T1, default under the delegation, pending review): a `color.Color` copy counts as exact for the translator (the library's colors are values; Color has only a read method); moving a package-level variable of image/color or image/color/palette copies it (models are empty structs; palettes per 0081 d5).
- 2026-12-10 (T1, default under the delegation, pending review): Go's assignability between an unnamed and a defined type with identical underlying types extended from arrays (0072 7g) to slices (`[]color.Color` as `color.Palette`).
- 2026-12-10 (T1, default under the delegation, pending review): 0081 d3's element-wise rule implemented for user globals: a slice/array/map literal of interface elements is accepted when every element (and key) is a value of a non-interface Sync type with no interface inside, or such a literal.
- 2026-12-10 (T1, default under the delegation, pending review): a use of a library function marked //gbc:unsupported is a translate error (was a run-time panic); applies to tabwriter.Writer.Init, httptrace.ContextClientTrace, godebugs.Lookup, saferio.SliceCap too.
- 2026-12-10 (T1, default under the delegation, pending review): an interface declaring `SubImage(image.Rectangle) image.Image` is a translate error (no GBC image type implements it; Go's subImager assertion would silently fail).
- 2026-12-10 (T1): the translator ends a local sub-image with `v = nil` after the last statement of its block using it or a derived value (an I[a]'s destruction uses its loans; the copy has no destructor); `//gbc:clone` wraps SubImage calls in the GBC-only `image.Owned`; `Paletted.Set` takes c owned like the other Set methods.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0081 accepted, tasks written.
- 2026-12-10 (lane d): T1 done: image/color/palette lowered; translator: I[_] from //gbc:result on interface results, sub-image rules (subimage.go), mutable assertions on owned interfaces (assertmut.go), unsupported library functions, palette/model globals copied; checker: unnamed→defined slice assignability, element-wise interface globals. TestStdDifferentialImage, run/fail/translate fixtures.
- 2026-12-10 (lane d): corpus re-run for T1 decision 5 (unsupported library calls a translate error): no corpus change from it (no package worse, no diagnostic names an unsupported library function); three statuses improved from earlier main commits (go-homedir, sumdb/tlog, levenshtein tests), manifest refreshed, docs/ecosystem.md 'M82 re-runs'. Decision 5 kept.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
