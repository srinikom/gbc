# 0081 — `image`: owned pixel buffers, sub-images, format registries

Status: implemented (M82, 2026-12-11; accepted under the human's delegation, 2026-12-09). The human decided the
soundness questions on 2026-12-09: 1 (A), a sub-image is an owned copy
that keeps its parent shared-borrowed while it lives, drawing into a
sub-image is rejected and `//gbc:clone` gives an independent copy; 4
(a), function parameters that accept only named functions or
capture-free literals ("static function parameters"), recorded below
as an amendment of 0013 and 0048 that also serves M81 (0080) and
`crypto.RegisterHash`'s shape. Decided under the delegation: 2, 3, 5,
6 and the standard codecs' format table (4) as written. Plan: M82-image.
Builds on 0001 (ownership), 0005
(interfaces), 0013 (package-level variables; its 2026-12-06 amendment
on function-pointer globals), 0014 (stdlib; internal library packages),
0015 (borrowing readers and writers; M71's amendment), 0048 (function
type specs), 0051 (borrowed interfaces), 0052 (borrowing structs,
`maybe` fields, `I[a]` interface values), 0059 (registries).

Items marked **Decided (the human, 2026-12-09)** were soundness
questions (GBC accepting something it rejects today); their options are
kept as the record. Items marked **Decided (delegated)** add no checker
rule: what the library and translator produce is ordinary GBC, checked
again.

## Motivation

`image`, `image/color`, `image/color/palette`, `image/draw` and the
gif, jpeg and png codecs (10 078 lines of Go 1.26.2) are not provided
(docs/stdlib-coverage.md, "Not provided"). No corpus package imports
them (checked 2026-12-09 over every module of `ecosystem/corpus.txt`:
only x/sync's errgroup *test* names a value `Image`); they matter to
user programs (thumbnailers, chart and QR generators, Go by Example has
none) and to modules outside the corpus (x/image).

Re-survey on main (2026-12-09, M94 T2 in progress; Go's files copied
into one module with the image and internal import paths rewritten so
each package sees the others, `gbc check`, first gate):

| package | first-gate diagnostics | what they are |
|---|---|---|
| `image/color` | 12 | `ModelFunc(f)` stores a function parameter (`cannot use f (type func(color.Color) color.Color) as type *func(...)`); 11 `var XModel Model = ModelFunc(xModel)`: "package-level variable RGBAModel of interface type color.Model must be initialized from a concrete value" |
| `image/color/palette` | 2 (+ color's) | `var Plan9 = []color.Color{...}`: "holds interface values, whose dynamic types might not be safe to share between goroutines" |
| `image` | 2 | `format.go:27`: "cannot tell what formatsMu protects: no variable is written while it is locked" (the registry is an `atomic.Value`); `ycbcr.go:206`: "YCbCr borrows and cannot be a field of another struct" |
| `image/draw` | 31 | "RGBA borrows and cannot be used as a type here" (type switches `dst.(type)` on `*image.RGBA`, `*image.Gray`, ...) |
| `image/png` | 12 (+ image's) | "Gray borrows and cannot be used as a type here", "NRGBA borrows and cannot be stored in an interface" |
| `image/jpeg` | 9 (+ image's) | "CMYK borrows and cannot be stored in a box (&CMYK{...})", "Gray borrows ...", "YCbCr borrows ..." |
| `image/gif` | (draw's) | stops in `image/draw` |

Every "borrows" diagnostic has one cause: the translator infers each
image type's `Pix` as borrowed because `SubImage` stores a sub-slice of
the receiver's pixels, `&RGBA{Pix: p.Pix[i:], ...}` (0052's survey
table counted 76 such sites). Under 0052 the image types would become
borrowing structs with `mutmaybe` pixels and `SubImage` would return
`Image[_]` (0052 decision 6, its accepted example). That is sound, but
then **every** image is a borrowing value: `gif.GIF.Image
[]*image.Paletted` cannot hold them (no borrowing structs in slices),
`image.Decode`'s lifetime-free `Image` result cannot hold them, nor a
struct field, a global, a channel or a goroutine. The survey's
diagnostics are exactly those positions. So the pixel question below
decides the whole milestone.

## Decisions

### 1. Pixel buffers and `SubImage`

Go shape:

```go
m := image.NewRGBA(image.Rect(0, 0, 100, 100))   // m.Pix: make([]uint8, 40000)
sub := m.SubImage(image.Rect(10, 10, 20, 20))     // &RGBA{Pix: m.Pix[i:], Stride: m.Stride, Rect: ...}
png.Encode(w, sub)                                // read through the sub-image
draw.Draw(sub.(draw.Image), sub.Bounds(), src, sp, draw.Src) // write: m changes too
```

Go's sub-image aliases the parent's pixel array from its first pixel to
the end of the parent's buffer. Today: the image package does not
translate (table above). In a user module, the same shape gives "RGBA
borrows and cannot be stored in an interface".

**Decided (the human, 2026-12-09): (A) — `SubImage` returns an owned
copy of the bytes Go would share that keeps its parent shared-borrowed
while it lives; drawing into a sub-image is a translate error;
`//gbc:clone` gives an independent copy.** The options considered:

* **(A) A copy the checker keeps exact (recommended).** Image types own
  their `Pix` (`[]uint8`, as `NewRGBA` makes it). `SubImage` returns an
  owned copy of exactly the bytes Go would share (`p.Pix[i:]` up to the
  end of the parent's buffer, same `Stride` and `Rect`, so every `At`,
  `PixOffset`, `Pix[k]` and `len(Pix)` equals Go's), but its result
  type is `Image[_]` (0052 decision 6, an interface value carrying a
  lifetime): the sub-image keeps its parent **shared-borrowed** while
  it lives. While both live neither can be written (the parent is
  borrowed; writing through the sub-image is rejected, below), so a
  program GBC accepts cannot tell the copy from Go's alias. Drawing
  into a sub-image (`sub.(draw.Image)`, `draw.Draw(sub, ...)`, a write
  to the asserted `*RGBA`'s `Pix` or `Set`) is a translate error:
  `cannot draw into m.SubImage(r): a GBC sub-image is a copy of m's
  pixels, so writes would not reach m (draw into m with the rectangle
  r instead, or add //gbc:clone to keep an independent copy)`.
  `//gbc:clone` above the statement opts into (B) for that call: a
  lifetime-free, independent copy that may be stored and written. No
  new checker rule: `I[a]` values made from a lifetime-free box exist
  (M68 T7), and the borrow is ordinary. Cost: one copy per `SubImage`
  of the parent's tail (Go copies nothing).
* **(A-w) (A) plus write-back.** Writing through a sub-image is
  allowed: the sub-image borrows the parent *exclusively* and its
  destructor copies its bytes back into the parent's buffer. Exact for
  every accepted program (the parent cannot be read while the sub-image
  lives). Needs a borrowing struct with a `Drop` that writes through a
  `mut` borrow, an `Image[_]` whose assertion lends `mut`, and two
  copies per sub-image. More machinery for an idiom (drawing into a
  sub-image) that `draw.Draw(m, r, ...)` already covers.
* **(B) A plain copy.** `SubImage` returns an independent owned image
  (as GBC's `bytes.NewReader` copies its slice). Sub-images can be
  stored and written anywhere, but a write through either side after
  `SubImage` is silently not seen by the other: a Go program that draws
  into a sub-image and then encodes the parent prints a different
  image. Only `-explain` (`note[divergence]` at each `SubImage` call)
  and docs/limitations.md would say so. AGENTS.md's rule against
  silent clones (0001 §2: a non-exact copy needs `//gbc:clone`) argues
  against it as the default.
* **(C) 0052 as is: maybe-owned pixels.** Exact, no copy, already
  implemented, but every image type borrows (the Motivation's list): the
  codecs, `draw`, `image.Decode` and almost every user program would be
  rejected. Not viable for this API.
* **(D) Shared pixel buffers.** `Pix` becomes a reference-counted,
  thread-safe buffer handle (0012 `arc`) whose bytes may be written
  through any handle, as relaxed atomic byte loads and stores so that
  goroutines drawing into one image are not a data race. Exact
  sharing, including Go's parallel drawing into disjoint rows; but it
  is a new interior-mutability abstraction (shared mutable memory
  without a lock), `Pix` is no longer a `[]uint8` (`copy(m.Pix, b)`,
  `m.Pix[i:j]` passed to a `[]byte` parameter, `append` all change),
  and every pixel access pays for the handle. A design of its own.

**Recommendation (taken): (A).** It adds no checker rule, keeps Go's results
for every accepted program, rejects the one idiom it cannot keep exact
with a message naming the fix, and leaves (A-w) or (D) for later if a
program needs them.

Accepted:

```go
sub := m.SubImage(r)                  // Image[_], borrows m
png.Encode(&buf, sub)                 // reads the copy
fmt.Println(sub.At(12, 12) == m.At(12, 12))
m.Set(0, 0, c)                        // after sub's last use: fine
//gbc:clone
thumbs = append(thumbs, m.SubImage(r)) // an independent copy, stored
```

Rejected (expected messages: the checker's existing wording
for the first and third, the new translate error for the second):

```go
sub := m.SubImage(r)
m.Set(11, 11, red)                     // error[borrow]: cannot borrow *m as mutable because it is also borrowed as shared (sub is used below)
png.Encode(&buf, sub)
draw.Draw(m.SubImage(r).(draw.Image), r, src, sp, draw.Over) // CANNOT: a GBC sub-image is a copy of m's pixels ...
s.cached = m.SubImage(r)               // error: cannot convert image.Image[a] to image.Image: its value borrows for a (add //gbc:clone ...)
```

### 2. Image values, the interfaces and `draw` (Decided (delegated, 2026-12-09))

* Image types (`RGBA`, `RGBA64`, `NRGBA`, `NRGBA64`, `Alpha`,
  `Alpha16`, `Gray`, `Gray16`, `CMYK`, `Paletted`, `YCbCr`, `NYCbCrA`,
  `Uniform`) own their buffers; they are Send and Sync (bytes, ints,
  owned interfaces), so they go into owned `image.Image` values,
  slices, maps, channels and goroutines as in Go.
* `YCbCr` and `NYCbCrA`: Go's `NewYCbCr` makes one allocation and
  slices the three (four) planes out of it with 3-index slices; GBC
  allocates each plane separately (owned slices cannot share an
  allocation). Exact: Go caps each plane at its length, so no program
  can reach one plane through another.
* `image.Image`'s and `color.Model`'s methods take shared receivers;
  `draw.Image.Set` and `draw.RGBA64Image.SetRGBA64` are `//gbc:mut`.
  `draw.Draw(dst, r, src, sp, op)` and `DrawMask` take `dst` as a
  mutable borrowed interface and `src`, `mask` as shared ones; the
  translator lends them (`draw.Draw(m, ...)` with `m *image.RGBA`).
  Type switches on `dst` lend `mut[*RGBA]` etc. as for any borrowed
  interface.
* The same image as `dst` and `src` (`draw.Draw(m, r, m, sp, op)`,
  scrolling) is the checker's rejection, quoted from a repro of the
  shape on main: `cannot borrow *m as shared because it is also
  borrowed as mutable`. Go handles the overlap by copying in the right
  direction (`processBackward`), which is the result of drawing from a
  copy, so the message's note suggests `src := clone(m)` or, under 1(A),
  `//gbc:clone` on a `SubImage` source. `draw` keeps Go's overlap code
  for `dst != src` (unreachable for identical images in GBC).
* Parallel drawing into one image from several goroutines (Go programs
  split rows between goroutines sharing `*RGBA`) is rejected (one
  mutable borrow); listed in docs/limitations.md with the workaround
  (draw each band into its own image, then `draw.Draw` them together).
  Only 1(D) would accept it.

### 3. `color`: models and palettes (Decided (delegated, 2026-12-09))

* Go's predefined models are `ModelFunc(rgbaModel)` values: a
  `*modelFunc` holding a function value, in a package-level interface
  variable. In GBC's `color` (stdlib/gosrc), each predefined model is a
  concrete empty struct type with a `Convert` method
  (`var RGBAModel Model = rgbaModelType{}`): an interface global made
  from a concrete value (0013), no function values. Same behaviour.
* `color.ModelFunc(f)` for user code needs an owned interface holding a
  function value that is safe to share: possible only under
  decision 4's option (a), which the human chose: `ModelFunc(f)`
  accepts a static function parameter (named function or capture-free
  literal; "Amends 0013 and 0048" below) and is supported once that
  rule is implemented (M82 T4); until then it is `//gbc:unsupported`
  with the message naming the alternative (declare a type with a
  `Convert` method).
* `palette.Plan9` and `palette.WebSafe` (`[]color.Color{color.RGBA{...},
  ...}`): every element is a concrete `color.RGBA` value, which the
  checker verifies is Sync where the literal makes the interface value
  (owned interfaces are checked when made, 0051 decision 1). The
  translator's rule "an interface global must be initialized from a
  concrete value" is extended element-wise to slice, array and map
  literals whose elements are all such values. Same invariant, applied
  to each element.

### 4. `image.RegisterFormat`: a registry of function values

Go shape (Go 1.26.2, `format.go`):

```go
type format struct {
	name, magic  string
	decode       func(io.Reader) (Image, error)
	decodeConfig func(io.Reader) (Config, error)
}
var (formatsMu sync.Mutex; atomicFormats atomic.Value)
func RegisterFormat(name, magic string, decode func(io.Reader) (Image, error), decodeConfig func(io.Reader) (Config, error))
// png: func init() { image.RegisterFormat("png", pngHeader, Decode, DecodeConfig) }
```

Today, both registry forms are rejected. 0059's `//gbc:registry` form
(repro, a `[]format` appended to by `RegisterFormat` from `init`):

```
main.go:10:5: error[translate]: cannot translate: package-level variable formats has a function type ([]format): its initializer initFormats passes function values to a call (line 22); a package-level function value must be a named function or a function literal that captures nothing ...
main.go:14:2: error[translate]: cannot translate: cannot use decode (type func(string) string) as type *func(string) string in struct literal
```

and the mutex-guarded form gives the second error. The human's
2026-12-06 rule (0013 amendment) accepts function values in globals
only from initializers; "registries of function values filled by
registration functions (`crypto.RegisterHash`) stay rejected" (M94
lists `//gbc:registry` for function values as a follow-up).

* **The standard codecs (Decided (delegated, 2026-12-09)).** `image` keeps a
  mutex-guarded table (0013's "guard it with a sync.Mutex declared just
  before it") of *format objects*: owned interface values of a
  library-internal interface (`Decode(r io.Reader) (Image, error)`,
  `DecodeConfig(...)`), made from the codecs' empty struct types
  (`pngFormat{}`), registered by the codecs' `init` through a
  GBC-only registration function in `stdlib/gosrc/image`'s gbc-tagged
  file (no exported API beyond Go's). `image.Decode` and
  `DecodeConfig` work as in Go for gif, jpeg and png, including from
  package initializers (a mutex table has no 0059 read rule). No
  function values are stored; crypto's M72 port is the precedent
  (prototype objects behind a mutex, 0062 decision 6).
* **`image.RegisterFormat` for user formats. Decided (the human,
  2026-12-09): (a) — static (code-pointer) function parameters, as the
  amendment of 0013 and 0048 below.** Go programs and x/image's codecs call it
  with named functions. Options:
  * **(a) Code-pointer parameters.** A function-type parameter marked
    as a code pointer (0048's func-spec grammar, e.g.
    `//gbc:param decode=static`) accepts only named functions and
    function literals that capture nothing at every call site (checked
    there, as 0048 checks `sync`), and such values are Copy, Send,
    Sync and may be stored in registries and mutex-guarded globals,
    like the function-pointer globals the human accepted in M91. It
    also unblocks `crypto.RegisterHash`'s own shape, `color.ModelFunc`,
    `expvar.Func` with named functions and template `Funcs` maps of
    named functions (M81). **Recommended and chosen**; specified in
    "Amends 0013 and 0048" below.
  * **(b) Whole-program inference** that every argument reaching the
    registry is a code pointer, without a marker. Fragile across
    packages and summaries; not recommended.
  * **(c) Keep rejected.** `image.RegisterFormat` is
    `//gbc:unsupported` ("register formats by importing GBC's gif,
    jpeg or png; user formats are not supported"); everything else in
    M82 is unaffected.
  T3 ships the format table with `RegisterFormat` rejected as in (c);
  T4 implements (a) and turns `RegisterFormat` and `color.ModelFunc`
  on.

### 5. Palettes shared between images (Decided (delegated, 2026-12-09))

`image.NewPaletted(r, p)` keeps `p` (Go shares the palette slice), and
gif's decoder gives every frame that uses the global color table the
same slice. In GBC `Paletted.Palette` is owned: `NewPaletted` takes
ownership of `p` (a move); passing a palette the caller keeps using is
the translator's usual clone rule (an exact clone is inserted where the
palette is not written afterwards, otherwise "use of moved value" with
the `//gbc:clone` hint), and passing `palette.Plan9` (a read-only
global) clones it. gif's decoder copies the global color table into
each frame (256 colors at most); a program that changes one frame's
palette entry in place and reads another frame's sees a difference
(docs/limitations.md).

### 6. Codec internals (Decided (delegated, 2026-12-09))

Lowered from Go's source with recorded edits (each in its package
comment):

* `image/png` encoder: Go's `EncoderBuffer` (a pooled `encoder`) holds
  the writer and image of the last encode; GBC pools only the owned
  scratch buffers and passes the borrowed writer and image to the
  per-call state. `Encoder.BufferPool` keeps Go's interface (`Get`
  returns an owned `*EncoderBuffer`, `Put` takes it back).
* `image/jpeg` decoder: Go allocates the image rounded up to whole MCUs
  and returns `m.SubImage(visible)`; since the visible rectangle starts
  at the origin, GBC builds the same image directly (the padded planes
  with `Rect` set to the visible bounds), which is what Go's sub-image
  is (same strides, lengths and pixels). No `SubImage` call in the
  codecs.
* Readers wrap a non-`Peek`ing `io.Reader` in a `bufio.Reader` that
  borrows it (0015), as Go's `asReader` does; codecs read through
  borrowed readers and write through borrowed writers (M71's shapes).
* gif and png need `compress/lzw`, `compress/zlib`, `hash/crc32`,
  `encoding/binary` (M70, M71: done); `image/internal/imageutil` is a
  library-only internal package (0014 amendment).

### Amends 0013 and 0048: static function parameters (the human, 2026-12-09)

Decision 4 (a), recorded here as a small amendment of 0013
(package-level variables; its 2026-12-06 function-pointer amendment)
and 0048 (function type specs). It serves M82 (`image.RegisterFormat`,
`color.ModelFunc`), M81 (0080: `expvar.Func`, and later template
`Funcs` maps) and the shape of `crypto.RegisterHash`.

* **The marker.** A function-type parameter may be declared *static*
  in 0048's func-spec grammar (`//gbc:param decode=static`; in GBC
  syntax a `static func(...)` parameter type). A static parameter
  accepts, at each call site, only a named function (package-level
  function or method expression) or a function literal that captures
  nothing. The check is made at the call site, as 0048 checks `sync`;
  a literal with a capture is rejected with
  `cannot pass a closure that captures x as static parameter decode:
  only named functions and function literals that capture nothing may
  be stored by RegisterFormat`.
* **What a static value is.** A code pointer with no environment: Copy,
  Send and Sync, no drop. It may be stored in fields, slices, maps,
  mutex-guarded package-level tables and 0059 registries, as the
  function-pointer globals the human accepted on 2026-12-06 (0013's
  amendment), and called from any goroutine.
* **Inference for Go code.** The translator marks a library parameter
  static only through the library's own directive; user functions get
  it only where 0013's amendment already infers a function-pointer
  value (a parameter stored into a function-pointer global or a
  static field). No whole-program inference (option (b) rejected).
* **Unchanged.** Owning closures (`*func`) and borrowed closures keep
  their rules; a static parameter never accepts a closure with
  captures, so no environment is shared between goroutines. A value of
  static type converts to an owning or borrowed closure freely, not
  the reverse.

Accepted:

```go
image.RegisterFormat("qoi", "qoif", qoi.Decode, qoi.DecodeConfig)
var Gray4Model = color.ModelFunc(gray4)
expvar.Publish("uptime", expvar.Func(func() any { return since() }))
```

Rejected:

```go
limit := 10
image.RegisterFormat("x", "x", func(r io.Reader) (image.Image, error) { return dec(r, limit) }, cfg)
// error: cannot pass a closure that captures limit as static parameter decode ...
```

Invariant: a stored static value reaches no data except package-level
state, which the existing global rules already guard.

### 7. Performance (informational)

`draw`'s generic path calls `At` per pixel and returns a `color.Color`
interface value; the specialized paths (`*RGBA` onto `*RGBA`, `Uniform`
sources) index `Pix` directly, as in Go. A bench program records
decode/encode and draw throughput against Go in docs/performance.md;
no gate.

## Ownership invariants

* Every pixel buffer has one owner (its image); an image value is Send
  and Sync and needs no lifetime.
* Under 1(A), a sub-image owns a copy, and while it lives its parent is
  shared-borrowed and neither is written through GBC code, so the copy
  and Go's alias hold the same bytes at every read; after its last use
  the parent is free. `//gbc:clone` is the only way to an independent,
  storable copy and says so in the source.
* `draw` never holds `dst` mutably and `src` or `mask` shared when they
  are the same image (the checker's ordinary rule).
* The format table holds owned interface values of Sync types behind a
  mutex, plus, for user formats, static function values (code pointers
  with no environment).

## Compatibility impact

* New packages; nothing accepted before is rejected.
* Differences from Go, each in docs/limitations.md (and `-explain`
  where the translator decides): sub-images (decision 1 (A): drawing into a
  sub-image rejected, storing one needs `//gbc:clone`); the same image as `dst` and `src` rejected; parallel
  drawing into one image rejected; `color.ModelFunc` and
  `image.RegisterFormat` accept only named functions and capture-free
  literals (decision 4 (a)); gif frames
  get their own copy of the global color table; png's `EncoderBuffer`
  does not keep the last writer and image.
* `image.Decode` knows only gif, jpeg and png (Go knows what is
  imported, which is the same set for programs using only the standard
  library).

## Unresolved questions

* Whether `SubImage` on a value the caller owns and does
  not use again (`m := decode(); return m.SubImage(r)`) should move
  instead of copy (an optimization; same results).
* Parallel drawing into disjoint bands (a `split`-style API, Rust's
  `chunks_mut`) is left to a later design if a program needs it.

## Implementation notes

### T1 (2026-12-10): image, image/color, image/color/palette

* Go 1.26.2's source in `stdlib/gosrc/image{,/color,/color/palette}`,
  edits in each package comment. `SubImage` copies the tail Go would
  share (`subPix`) and carries `//gbc:result borrows(p)`: the
  translator now gives a function whose single result is a named
  interface `I[_]` under that directive (`ifaceresults.go`), also in a
  package without borrowing structs. `image.Owned` (GBC only,
  `owned_gbc.go`) makes the independent copy of a sub-image.
* The translator (`subimage.go`): `v := m.SubImage(r)` and
  `s := m.SubImage(r).(*image.T)` (the sub-image spilled to a variable
  of its own) get `v = nil` after the last statement of their block
  that uses them or a variable derived from them, which ends the
  borrow there (an `I[a]`'s destruction uses its loans; the copy has
  no destructor, so dropping it early is unobservable); drawing into a
  sub-image is the translate error of decision 1; `//gbc:clone` on a
  statement wraps its SubImage calls in `image.Owned`; an interface
  declaring `SubImage(image.Rectangle) image.Image` is a translate
  error (no GBC image type implements it, so Go's subImager assertion
  would fail silently). An owned interface variable asserted to a
  pointer type whose result receives a `mut` method call is lent
  mutably (`mut(x).(*T)`, `assertmut.go`). The image types are boxes
  (`stdBoxed`).
* Defaults taken under the human's delegation of 2026-12-10 (pending
  review):
  * `color.Color` and `color.Model` embed `cloneable` (0039; declared
    in `color/iface_gbc.go`): `Palette.Convert`, `Paletted.At`,
    `Uniform.At`/`Convert` and the `ColorModel` methods return copies,
    which owned interface results need. Every color and model type
    must be cloneable (stricter than Go; no unsafety; accepted by the
    human 2026-12-11). The translator
    treats a `color.Color` copy as exact (the library's colors are
    values; `Color` has only a read method), and moving a
    package-level variable of `image/color` or `image/color/palette`
    copies it (the predefined models are empty structs; the palettes
    per decision 5).
  * `Paletted.Set` takes its color owned, as the other image types'
    `Set` (one mode for `draw.Image.Set`).
  * Go's assignability between an unnamed and a defined type with
    identical underlying types (0072 decision 7g for arrays, 0063 for
    `*func`) covers slices (`[]color.Color` as `color.Palette`): the
    slice moves.
  * Decision 3's element-wise rule: a package-level slice, array or
    map literal of interface element type is accepted when each
    element (and key) is a value of a non-interface Sync type with no
    interface inside, or such a literal.
  * A use of a library function marked `//gbc:unsupported` is a
    translate error at the use (`color.ModelFunc` until T4); it was a
    run-time panic. This also applies to the library's other
    unsupported functions (`tabwriter.Writer.Init`,
    `httptrace.ContextClientTrace`, `godebugs.Lookup`,
    `saferio.SliceCap`; accepted by the human 2026-12-11).
* Not in T1: `format.go` (`Decode`, `DecodeConfig`, `RegisterFormat`,
  `ErrFormat`) comes with T3 (below).

### T2 (2026-12-10): image/internal/imageutil and image/draw

* Go 1.26.2's source in `stdlib/gosrc/image/internal/imageutil` (one
  edit: 2-index slices for the 3-index ones) and
  `stdlib/gosrc/image/draw` (edits in its package comment). `Draw`,
  `DrawMask` and the `Drawer`s lend `dst` mutably and `src`, `mask`
  shared; `processBackward` and `drawRGBA`'s overlap test are false
  (the same image as `dst` and `src` is the checker's error, so Go's
  backward copy is unreachable). `DrawMask` lends `mask`
  (`//gbc:param mask=ref`): GBC passes Go's nil mask to the
  `ref[image.Image]` as it is and compares it with `(*mask) == nil`
  (0028), and `drawMask` carries Go's `mask != nil`
  as a flag; `Draw` passes `src` for the absent mask with the flag
  false. Go's copies within one pixel slice, the four element
  pointers of `drawFillOver` and the `pxRGBA` closures over a
  type-switched `src` are loops, indexing and a function.
* The translator:
  * a by-value Copy argument that reads a variable an earlier
    argument of the call lends mutably is evaluated into a temporary
    before the call: `draw.Draw(m, m.Bounds(), src, sp, op)`,
    `f(c, c.Get())` (`hoistAfterMutLend`; Go evaluates it before the
    call too, and the earlier argument is a place whose evaluation
    calls nothing (`m`, `ds[i]`, `s.img`), so no call is reordered). An argument that still borrows the variable keeps
    GBC's error.
  * The variable of a type switch case with an interface type is the
    borrow GBC binds (`ref[J]`/`mut[J]`, 0005) and is passed on as it
    is (`case image.RGBA64Image: f(src0)` was `f(&src0)`, "references
    to references are not supported").
  * The checker's "cannot borrow *m as shared because it is also
    borrowed as mutable" at an argument of a call that lends the same
    variable mutably gets advice; for `image/draw` (decision 2): "draw
    from a copy (//gbc:clone above src := m.SubImage(m.Bounds()), then
    pass src)". (Go-source errors are one message, so the advice
    decision 2 calls a note is the message's suffix.)
* Default taken under the human's delegation of 2026-12-10 (pending
  review): none beyond decision 2. `image.Black`, `White`,
  `Transparent` and `Opaque` (`*Uniform` boxes) are not copied
  implicitly as the color globals are: storing one needs
  `//gbc:clone` (passing one to `draw` lends it).

### T3 (2026-12-10): the format table and image/png

* `image/format.go` is Go's with the table of decision 4: `formats`
  (a `[]format` of name, magic and an owned `Codec`) behind
  `formatsMu`; `RegisterCodec(name, magic, c)` appends;
  `RegisterFormat` is `//gbc:unsupported` until T4. `Codec`
  (`codec_gbc.go`, cloneable, 0039) has `Decode(r ref[io.Reader])` and
  `DecodeConfig(r ref[io.Reader])`; `snapshot` copies the table under
  the lock (Go loads an `atomic.Value` snapshot), so a codec runs
  without the lock. `Decode` and `DecodeConfig` (`format_gbc.go`, GBC
  syntax) lend the caller's reader to a `bufReader` (Go's
  `bufio.Reader` of 4 KiB: `Read`, `ReadByte`, `Peek`'s comparison,
  its buffer behind a mutex) and the `bufReader` to the codec.
* `image/png` is Go's with the edits in its package comment: the
  decoder borrows its reader and keeps the CRC as a `uint32`; the IDAT
  chunks are read through an `idatReader` (Go's `decoder.Read`, its
  state behind a mutex) and inflated by Go's `zlib.Reader` logic over
  `internal/flatecore` with the stream passed per call (an error of
  the idatReader the inflater keeps comes back as a copy with its
  text, so png gives it its `FormatError` or `UnsupportedError` type
  back; found by `FuzzPNG`. Since 2026-12-10 (maintenance, lane d)
  the idatReader records a copy of the png error it returned and only
  an error with that text is retyped; T3's first version retyped any
  error whose text began with png's prefix, so a caller's reader
  failing with such a text lost its own type); the palette
  keeps Go's 256-entry backing array and its length (each image gets
  a copy, decision 5); the encoder keeps only owned scratch and the
  compressor (decision 6), replays the compressor's writes in Go's
  order (`flatecore.Compressor.TakeWrites`, new) through a copy of Go's
  `bufio.Writer` of 32 KiB, so the IDAT chunks are Go's byte for byte.
  png registers `codec{}` from `register_gbc.go`.
* The translator: an argument that is a borrowing struct of the
  translated package may go to an interface parameter the callee only
  lends (pinned `//gbc:param x=ref|mut`, or a library parameter the
  library borrows), as `&idat` to the inflater's `ref[io.Reader]`
  (the checker checks the lend); a borrowing struct's `ref[I, a]`
  field passed to a `ref` or `mut` parameter is passed as it is
  (`io.ReadFull(d.r, ...)`). `png.EncoderBuffer` is a library box
  (`EncoderBufferPool.Get` may return nil).
* Defaults taken under the human's delegation of 2026-12-10 (pending
  review):
  * `image.Codec` and `image.RegisterCodec` are exported, GBC-only
    API (the codecs live in other packages; Go code cannot see them),
    like T1's `image.Owned`; decision 4 said "no exported API beyond
    Go's".
  * `color.SameModel(a, b)` (GBC only) compares predefined models;
    png's `Encode` uses it for Go's `switch m.ColorModel()`. Models
    are values of distinct empty struct types (decision 3), so
    "same predefined model" is "same dynamic type"; another model is
    the same as none (png compares only with predefined ones, so the
    result is Go's).
  * `Decode` and `DecodeConfig` always wrap the reader (Go uses a
    reader with `Peek` as it is): GBC's `bufio.Reader` cannot be an
    `io.Reader`, and a user `Peek` returning a view of the reader's
    buffer cannot be called through a shared borrow. Only how much of
    the stream is consumed can differ.
  * `png.Encode` treats an empty palette as no palette (GBC slices
    have no nil): Go encodes `NewPaletted(r, nil)` without a palette
    and `NewPaletted(r, color.Palette{})` fails ("bad palette length:
    0"); GBC does the former for both.

### T4 (2026-12-10): static function parameters

* The checker: a new kind of function type, `func(static, P...) R`
  (`types.StaticFn`; GBC syntax spells the marker like `func(sync,
  ...)`, since Go's parser cannot read `static func(...)`). A static
  value is Copy, Send and Sync, has no destructor and may be a field,
  element, map value or global; it may be nil (a call of nil panics,
  as a nil `*func`'s does). It is made only from a named function (also
  a generic instance) or a function literal that captures nothing,
  checked where the value is made (`staticConv`: an argument, an
  assignment, a composite literal, a return, a conversion); at a call
  the error names the parameter and the callee (`cannot pass a closure
  that captures limit as static parameter decode: only named functions
  and function literals that capture nothing may be stored by
  image.RegisterFormat`). Local variables holding a function, method
  values, owning closures, parameters and call results are rejected
  (their environment is not known); so is a recursive literal. A
  static value converts to `func(...)`, `func(sync, ...)`, `*func(...)`
  and `*func(sync, ...)` by copying the code pointer (no environment
  to borrow or drop); between static types as Go's assignability and
  conversions allow. Calls through a static value are shared uses. A
  static type cannot return a borrow (its result would borrow from no
  argument the checker could name; not needed yet).
* The runtime representation is `gbc_fnval` with a NULL environment
  and destructor, as a named function's or a capture-free literal's
  value already is, so no new code paths in the C output.
* The translator: func specs take `static` and `+static`
  (`//gbc:param f=static`, `decode=func(ref)+static`); a named function
  or literal given for such a parameter gets the parameter's modes as
  for other func specs (callbacks.go strips the marker from the wanted
  modes). No inference from function bodies (option (b) stays
  rejected); a user function gets a static parameter only through the
  directive.
* The library: `image.RegisterFormat` registers a `staticCodec`
  (`codec_gbc.go`: the two static values, Copy and cloneable, so the
  format table is unchanged); `color.ModelFunc` returns a `modelFunc`
  holding the static value (`iface_gbc.go`).
* Defaults taken under the human's delegation of 2026-12-10 (pending
  review):
  * GBC syntax is `func(static, ...)`, not the `static func(...)` the
    amendment wrote (Go's parser, which GBC uses, cannot read the
    latter); a defined type `type F func(static, ...)` works as usual.
  * A local variable bound once to a named function or a capture-free
    literal is rejected as a static argument (0048 decision 3d accepts
    such a local for `func(sync, ...)`); pass the function or the
    literal itself. More permissive later if programs need it.
  * Static values may be nil (Go's zero value of a function type), and
    a call of a nil one panics as a nil owning closure's call does.

### T5 (2026-12-10): image/gif

* `image/gif` is Go's with the edits in its package comment and
  writer.go's: the decoder borrows its reader through an `input` (Go's
  `bufio.Reader` of 4096 bytes, or the reader itself when it has
  `ReadByte`, read one byte per `Read` since `ReadByte` mutates its
  receiver); the `blockReader` buffers its sub-block in its own 256
  bytes (Go: the decoder's `tmp`); the LZW decoder and encoder are
  compress/lzw's (LSB order, Go 1.26.2, error texts kept) in `lzw.go`
  with the `blockReader` or the encoder passed to each call (GBC's
  `lzw.NewReader`/`NewWriter` own their stream, and gif's block reader
  and writer borrow the gif decoder or encoder); stored errors are
  returned as copies (`dupErr`).
* Every frame owns a copy of the global color table (decision 5; Go
  shares it between frames without a transparent index).
* The encoder borrows its writer through a `sink` (Go's `bufio.Writer`
  of 4096 bytes for every writer; a writer with `Flush` and
  `WriteByte` gets its `Flush` called at the end, as Go's) and keeps
  the screen size instead of a copy of the `GIF`; `Encode` writes its
  one frame directly (Go builds a `GIF` holding the image, or a
  shallow copy with its bounds moved to the origin); a frame uses the
  global color table when the encoded tables match (Go first compares
  the palettes' addresses, which in GBC never match; the result is the
  same). gif registers `codec{}` from `register_gbc.go`.
* `draw.Quantizer.Quantize` lends its image (`//gbc:param m=ref`; T2
  had left it owned, which no caller could give).
* The translator: `gif.GIF` and `gif.Options` are library boxes
  (`DecodeAll` returns a `*GIF`; `Encode`'s `o` may be nil), and a box
  passed to a library parameter that is a nil-able reference
  (`ref[Options, nil]`, 0058) is lent as `&p` (its pointee, nil when
  the box is nil), as for the package's own nil-able parameters; it
  was `&*p`, a nil dereference for a nil box (std summaries record
  such parameters as `refnil`/`mutnil`).
* Default taken under the human's delegation of 2026-12-10 (pending
  review): an empty `GIF.Disposal` is the same as nil (GBC slices have
  no nil; Go reports "mismatched image and disposal lengths" for a
  non-nil empty one).

### T6 (2026-12-10): image/jpeg

* `image/jpeg` is Go's with the edits in its package comment: the
  decoder borrows its reader (`newDecoder`); its byte buffer is a
  named `byteBuf` whose `fill`, `readFull` and `ignore` take the
  reader and the bit buffer, so that reading into `d.tmp` borrows only
  the buffer; Huffman tables are named by class and index at each use
  (a pointer into `d.huff` would borrow the decoder the bit reads
  write); progressive blocks are reconstructed from a copy; the IDCT
  and FDCT write their rows through the block.
* Decision 6 as written: the visible image is the full-MCU image with
  `Rect` set to the visible bounds (an empty one gives Go's empty
  image), the same planes, strides and lengths as Go's sub-image.
* The encoder borrows its writer through a `sink` (as gif's, T5) and
  returns a stored error as itself while keeping a copy with the same
  text for later writes (`dupErr`). jpeg registers `codec{}` from
  `register_gbc.go`.
* The translator: `jpeg.Options` is a library box (`Encode`'s `o` may
  be nil; lent as `&p` per T5's nil-able parameters).
