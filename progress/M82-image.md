# Progress: M82-image

## Current State  (rewritten each session)
T1, T2, T3 done (2026-12-10, lane d). T3: image's format table (format.go, format_gbc.go, codec_gbc.go: owned Codec objects behind a mutex, Decode/DecodeConfig through a 4 KiB bufReader) and image/png (decoder and encoder) lowered; flatecore.Compressor.TakeWrites (Go's write boundaries); translator lends borrowing structs to interface parameters the callee only lends. Next ready task: T4 (static function parameters), then T5 (gif) and T6 (jpeg), T7.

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
- 2026-12-10 (T2, default under the delegation, pending review): Go's nil mask passes to `DrawMask`'s `ref[image.Image]` as nil (GBC already accepts nil for a borrowed interface argument; `(*mask) == nil`, 0028); `image.Black`/`White`/`Transparent`/`Opaque` are not copied implicitly when stored (storing needs //gbc:clone; passing lends).
- 2026-12-10 (T2): the 0081 d2 'note' with the clone advice is the translator message's suffix (Go-source errors are one message).
- 2026-12-10 (T3, default under the delegation, pending review): `image.Codec` and `image.RegisterCodec` are exported GBC-only API (codecs live in other packages), beside T1's `image.Owned`; 0081 d4 said "no exported API beyond Go's".
- 2026-12-10 (T3, default under the delegation, pending review): `color.SameModel(a, b)` (GBC only) compares predefined models by dynamic type (Go's `m == color.GrayModel`, rejected in GBC as interface comparison); png's Encode uses it.
- 2026-12-10 (T3, default under the delegation, pending review): `image.Decode`/`DecodeConfig` always read through their own 4 KiB buffer (Go uses a reader with `Peek` directly); only how much of the stream is consumed can differ.
- 2026-12-10 (T3, default under the delegation, pending review): png.Encode treats an empty palette as none (GBC has no nil slices): Go fails `color.Palette{}` with "bad palette length: 0", GBC encodes it as without a palette.
- 2026-12-10 (T3, default under the delegation, pending review): translator: a borrowing struct may be passed to an interface parameter its callee only lends (pinned //gbc:param x=ref|mut, or a library parameter the summary borrows); the checker still checks the lend.
- 2026-12-10 (T3): png retypes an idatReader error the inflater returns again (flatecore's sticky-error copy keeps only the text) to FormatError/UnsupportedError by its prefix (found by FuzzPNG).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0081 accepted, tasks written.
- 2026-12-10 (lane d): T1 done: image/color/palette lowered; translator: I[_] from //gbc:result on interface results, sub-image rules (subimage.go), mutable assertions on owned interfaces (assertmut.go), unsupported library functions, palette/model globals copied; checker: unnamed→defined slice assignability, element-wise interface globals. TestStdDifferentialImage, run/fail/translate fixtures.
- 2026-12-10 (lane d): corpus re-run for T1 decision 5 (unsupported library calls a translate error): no corpus change from it (no package worse, no diagnostic names an unsupported library function); three statuses improved from earlier main commits (go-homedir, sumdb/tlog, levenshtein tests), manifest refreshed, docs/ecosystem.md 'M82 re-runs'. Decision 5 kept.
- 2026-12-10 (lane d): T2 done: imageutil and draw lowered, TestStdDifferentialDraw, image_draw/lend_args_m82 run fixtures, image_draw_self fail fixture; maintenance fix (`*q = v` through pointers to library value types).
- 2026-12-10 (lane d): T3 done: format table and image/png lowered; TestStdDifferentialPNG, FuzzPNG (one regression input kept), image_png run fixture.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
