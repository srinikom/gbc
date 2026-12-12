# Progress: M82-image

## Current State  (rewritten each session)
**Closed 2026-12-11** (close-out under the human's delegation, for the coordinator by lane e): T1-T7 done (lane d; commits in the plan's retrospective); full make check green at 7aa9938b (coordinator batch run, EXIT=0), cited in the evidence of T6 and T7 (T1-T5 cite the check at 7189c5cf); plan in plans/done/ with a retrospective; 0081 implemented. Counts (docs/stdlib-coverage.md): image 181 of 181 names, color 20 of 20, draw 8 of 8, gif 5 of 5, jpeg 5 of 5, png 8 of 8; 131 of 176 packages.

Open for the human: the defaults taken under the delegation of 2026-12-10 (Decisions, "pending review"). Follow-ups in M108: the library-callback translator gap (Blockers) and PNG/JPEG decoding speed (~0.53x/~0.67x of Go's, docs/performance.md).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0081 decision 1 (A): `SubImage` returns an owned copy of the bytes Go would share, typed `Image[_]` so it keeps the parent shared-borrowed while it lives; drawing into a sub-image is a translate error; `//gbc:clone` gives an independent copy.
- 2026-12-09 (the human, soundness): 0081 decision 4 (a): static function parameters (only named functions or capture-free literals, checked at the call site; Copy, Send, Sync, storable in tables and registries), recorded in 0081 as an amendment of 0013 and 0048; also serves M81's `expvar.Func`, template `Funcs` later, and `crypto.RegisterHash`'s shape. Task T4 added.
- 2026-12-09 (planning, delegated): image types own their buffers and are Send/Sync; YCbCr/NYCbCrA planes are separate allocations (0081 d2).
- 2026-12-09 (planning, delegated): `draw` takes `dst` mutable and `src`/`mask` shared; the same image as both stays the checker's rejection; parallel drawing into one image is a limitation (d2).
- 2026-12-09 (planning, delegated): predefined color models are concrete types; palette globals by extending the interface-global rule element-wise (d3).
- 2026-12-09 (planning, delegated): the standard codecs register owned format objects in a mutex-guarded table (d4).
- 2026-12-09 (planning, delegated): `NewPaletted` owns its palette; gif copies the global color table per frame (d5).
- 2026-12-09 (planning, delegated): png pools only scratch buffers; jpeg builds the visible image directly (d6).

- 2026-12-10 (T1, default taken under the human's delegation of 2026-12-10; accepted by the human 2026-12-11): `color.Color` and `color.Model` embed `cloneable` (0039), so palette entries, Uniform colors and models can be returned as owned interface values; every color and model type must be cloneable.
- 2026-12-10 (T1, default under the delegation, pending review): a `color.Color` copy counts as exact for the translator (the library's colors are values; Color has only a read method); moving a package-level variable of image/color or image/color/palette copies it (models are empty structs; palettes per 0081 d5).
- 2026-12-10 (T1, default under the delegation, pending review): Go's assignability between an unnamed and a defined type with identical underlying types extended from arrays (0072 7g) to slices (`[]color.Color` as `color.Palette`).
- 2026-12-10 (T1, default under the delegation, pending review): 0081 d3's element-wise rule implemented for user globals: a slice/array/map literal of interface elements is accepted when every element (and key) is a value of a non-interface Sync type with no interface inside, or such a literal.
- 2026-12-10 (T1, default taken under the human's delegation of 2026-12-10; accepted by the human 2026-12-11): a use of a library function marked //gbc:unsupported is a translate error (was a run-time panic); applies to tabwriter.Writer.Init, httptrace.ContextClientTrace, godebugs.Lookup, saferio.SliceCap too.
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
- 2026-12-10 (T4, default under the delegation, pending review): GBC syntax spells the static marker `func(static, ...)` (Go's parser cannot read the amendment's `static func(...)`).
- 2026-12-10 (T4, default under the delegation, pending review): a local variable bound once to a named function or capture-free literal is not accepted as a static value (0048 3d accepts it for sync); only the function or the literal itself.
- 2026-12-10 (T4, default under the delegation, pending review): static values may be nil (Go's zero value); calling nil panics as a nil `*func` does. A static type cannot return a borrow.
- 2026-12-10 (T4, default under the delegation, pending review): a package-level interface variable may be initialized by `color.ModelFunc(f)` (0081's accepted example; the result is a model of a static value, Sync); the translator copies such a variable where Go reads it as a value (as for color's predefined models).
- 2026-12-10 (T4): for a closure value given to a static parameter whose parameter modes also differ, the static error is reported (no mode repair could make it static).
- 2026-12-10 (maintenance, replaces T3 default 6's mechanism): png retypes only the error its idatReader recorded returning (a copy of the FormatError/UnsupportedError), compared by text with what the inflater returns; a caller's reader error with png's text keeps its type, as in Go.
- 2026-12-10 (T5, default under the delegation, pending review): an empty `GIF.Disposal` is the same as nil (Go reports mismatched lengths for a non-nil empty one).
- 2026-12-10 (T5): gif's encoder buffers every writer in 4096 bytes and calls a `Flush`/`WriteByte` writer's Flush at the end (Go writes such a writer directly); a frame uses the global table when the encoded tables match (Go's palette-address check never holds in GBC; same output).
- 2026-12-10 (T5): `draw.Quantizer.Quantize` lends its image (`//gbc:param m=ref`; T2 left it owned).
- 2026-12-10 (T5): a box passed to a library parameter of type `ref[T, nil]`/`mut[T, nil]` is lent as `&p`/`mut(p)` (was `&*p`, a nil dereference); std summaries mark such parameters `refnil`/`mutnil`. Also affects math/big's nil-able parameters (Exp's m, GCD's x/y, MantExp, Int, Rat), whose differential tests pass.
- 2026-12-10 (T6): jpeg's encoder buffers every writer in 4096 bytes like gif's (T5) and keeps a copy of a writer's error with the same text for later writes; the visible image is the full-MCU image with `Rect` set (0081 d6 as written).

## Blockers
- (open translator gap, not M82 scope) A named function with an interface parameter that is passed to a library callback parameter that lends it (e.g. `image.RegisterFormat`'s decode) and also used as a value elsewhere (stored in a map of a program func type, bound to a local) is reported "cannot dereference interface reference" in funcAdapterRepair's adapter. A draft fix and fixture are on branch lane-d-wip (wip/maint-callbacks.patch, wip/lib_callback_value_func.go); not landed: it changes the modes of such functions and needs a planning look at programs that store them (http handlers). Owned by queued M108 (row added at M82's close-out, 2026-12-11).

## Log
- 2026-12-09: approved; design 0081 accepted, tasks written.
- 2026-12-10 (lane d): T1 done: image/color/palette lowered; translator: I[_] from //gbc:result on interface results, sub-image rules (subimage.go), mutable assertions on owned interfaces (assertmut.go), unsupported library functions, palette/model globals copied; checker: unnamed→defined slice assignability, element-wise interface globals. TestStdDifferentialImage, run/fail/translate fixtures.
- 2026-12-10 (lane d): corpus re-run for T1 decision 5 (unsupported library calls a translate error): no corpus change from it (no package worse, no diagnostic names an unsupported library function); three statuses improved from earlier main commits (go-homedir, sumdb/tlog, levenshtein tests), manifest refreshed, docs/ecosystem.md 'M82 re-runs'. Decision 5 kept.
- 2026-12-10 (lane d): T2 done: imageutil and draw lowered, TestStdDifferentialDraw, image_draw/lend_args_m82 run fixtures, image_draw_self fail fixture; maintenance fix (`*q = v` through pointers to library value types).
- 2026-12-10 (lane d): T3 done: format table and image/png lowered; TestStdDifferentialPNG, FuzzPNG (one regression input kept), image_png run fixture.
- 2026-12-10 (lane d): T4 done: static function parameters (checker, IR, codegen kind mapping, translator func specs), RegisterFormat and ModelFunc turned on; gbcsyntax run/fail `static_funcs`, run `image_register_format` (gocompat), fail `image_register_format`.
- 2026-12-10 (lane d): T5 done: image/gif lowered; TestStdDifferentialGIF, FuzzGIF (70 s, and 240 s under GBC_SANITIZE=1); `gif.GIF`/`gif.Options` library boxes; nil-able library parameters.
- 2026-12-10 (lane d): T6 done: image/jpeg lowered; TestStdDifferentialJPEG, FuzzJPEG (200 s, and 240 s under GBC_SANITIZE=1).
- 2026-12-11 (lane d): T6 work (left uncommitted by an earlier session) reviewed, rebased onto main 09837221 and landed: lowering unchanged by the rebase, differential test, sanitized test and FuzzJPEG re-run. The earlier session's draft maintenance patch for library callbacks also used as values (branch lane-d-wip, wip/maint-callbacks.patch) was not landed: it widens which program functions take the library's parameter modes and is not needed by M82; it is recorded under Blockers as an open translator gap.
- 2026-12-11 (lane d): T7 wrap-up: image_thumbnail (gocompat), bench/image re-measured (png decode ~0.53x Go, jpeg decode ~0.67x, encode and draw at or above Go's), docs updated; GBC_SANITIZE=1 over every M82 run fixture and differential test ok. T7 stays in_progress for the coordinator's full make check.
- 2026-12-11 (lane e): close-out (planning, delegated): the coordinator's full check at 7aa9938b (EXIT=0) cited in T6 and T7; T7 done; retrospective; plan moved to plans/done/; 0081 implemented; follow-ups added to M108.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
