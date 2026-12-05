---
id: M75-net-extras
title: Networking extras
status: queued
priority: 67
summary: net/netip, textproto, mail, smtp, mime/multipart and net/http/httptest, httputil, cookiejar, httptrace, cgi, fcgi
---

# M75: Networking extras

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
The rest of the networking stack around M34's `net/http`. Blockers
are mostly missing `net/http` and `strconv` members, pointers outliving
a borrow, and a few borrowing structs (`fcgi`, `multipart`'s part
readers).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `net/netip` | 1677 | 24 | translate 17, pkg-member:strconv 2, unsupported 2, pkg:internal/bytealg 1 |
| `net/textproto` | 1295 | 4 | translate 3, global-mutation 1 |
| `net/mail` | 976 | 1 | global-mutation 1 |
| `net/smtp` | 539 | 1 | translate 1 |
| `mime/multipart` | 1023 | 4 | borrowing-struct 3, translate 1 |
| `net/http/httptest` | 793 | 1 | translate 1 |
| `net/http/httputil` | 1781 | 1 | translate 1 |
| `net/http/cookiejar` | 730 | 29 | translate 17, pkg-member:net/http 9, pkg:net/http/internal/ascii 2, pkg:net/netip 1 |
| `net/http/httptrace` | 255 | 2 | reflect 1, translate 1 |
| `net/http/cgi` | 770 | 1 | translate 1 |
| `net/http/fcgi` | 672 | 9 | borrowing-struct 8, translate 1 |
| **total** | 10511 | 77 | |

## Depends on
- M34's net/http (done): its missing members first
- M68-owning-struct-fields for fcgi and multipart
- M67-internal-std-packages (net/http/internal/ascii)

## Open questions (planning)
- `httptest.Server` and `httputil.ReverseProxy` need connection reuse and request cancellation that M34 left out: in this plan or a net/http follow-up?
- `net/netip.Addr` relies on `unique.Handle` for zones (Tier 4 `unique`): store the zone string instead?

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
