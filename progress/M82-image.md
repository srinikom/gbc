# Progress: M82-image

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0081 accepted, tasks written). No task started. Next ready task: T1 (image, image/color, palette; SubImage per 0081 decision 1 (A)).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0081 decision 1 (A): `SubImage` returns an owned copy of the bytes Go would share, typed `Image[_]` so it keeps the parent shared-borrowed while it lives; drawing into a sub-image is a translate error; `//gbc:clone` gives an independent copy.
- 2026-12-09 (the human, soundness): 0081 decision 4 (a): static function parameters (only named functions or capture-free literals, checked at the call site; Copy, Send, Sync, storable in tables and registries), recorded in 0081 as an amendment of 0013 and 0048; also serves M81's `expvar.Func`, template `Funcs` later, and `crypto.RegisterHash`'s shape. Task T4 added.
- 2026-12-09 (planning, delegated): image types own their buffers and are Send/Sync; YCbCr/NYCbCrA planes are separate allocations (0081 d2).
- 2026-12-09 (planning, delegated): `draw` takes `dst` mutable and `src`/`mask` shared; the same image as both stays the checker's rejection; parallel drawing into one image is a limitation (d2).
- 2026-12-09 (planning, delegated): predefined color models are concrete types; palette globals by extending the interface-global rule element-wise (d3).
- 2026-12-09 (planning, delegated): the standard codecs register owned format objects in a mutex-guarded table (d4).
- 2026-12-09 (planning, delegated): `NewPaletted` owns its palette; gif copies the global color table per frame (d5).
- 2026-12-09 (planning, delegated): png pools only scratch buffers; jpeg builds the visible image directly (d6).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0081 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
