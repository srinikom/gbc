---
id: M82-image
title: image, color, draw and the gif, jpeg and png codecs
status: queued
priority: 74
summary: The image packages: Image interfaces over owned pixel buffers, draw, and the three codecs
---

# M82: image, color, draw and the gif, jpeg and png codecs

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Not planned or approved yet.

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

## Goal
`image` types own their pixel slices (`RGBA.Pix`) but Go code passes
sub-images that alias them (`SubImage`), which the translator sees as
borrowing structs (59). `image/draw` (181 translate diagnostics) works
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

## Depends on
- M68-owning-struct-fields
- M71-compression-archives (png, gif)
- M70-encodings-hashes-text (crc32, binary)
- M67-internal-std-packages (image/internal/imageutil)

## Open questions (planning)
- `SubImage` shares the parent's pixels: rc-shared buffer, or a borrowing sub-image type with a lifetime?
- `image.RegisterFormat` (global mutation at init).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
