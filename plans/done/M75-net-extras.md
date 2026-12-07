---
id: M75-net-extras
title: Networking extras
status: done
approved: 2026-12-06
shipped: 2026-12-06
approval: delegated by the human (2026-12-06)
priority: 67
summary: net/netip, textproto, mail, smtp, mime/multipart and net/http/httptest, httputil, cookiejar, httptrace, cgi, fcgi
---

# M75: Networking extras

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-06 under the human's delegation; design:
docs/design/0069-net-extras.md (library shapes only, no new language
rule).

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
Closed 2026-12-06 (close-out under the human's delegation).
- **Shipped:** net/netip with interned zones (T1); net/textproto (T2); net/mail (T3); mime/multipart (T4); textproto.Conn and net/smtp, no TLS (T5); net/http additions: cookies, CookieJar, RoundTripper, ReadRequest/ReadResponse, Write, WithContext/Clone, multipart forms, MaxBytesReader, Flusher (T6); httptest, no TLS (T7); httputil incl. ReverseProxy's function fields (T8); cookiejar (T9); httptrace, seven client hooks (T10); cgi (T11); fcgi (T12); fixtures and docs (T13). Design 0069.
- **Results:** 15 differential tests equal to Go; sanitize and tsan green for the concurrent packages; stdlib coverage 112/176 packages (68% of functions).
- **Plan change (delegated):** function fields that Go assigns closures into and the library calls from shared code (ReverseProxy's Rewrite/Director/ModifyResponse/ErrorHandler, httptrace's hooks) are library-declared lock-guarded closures (0069 decision 7, option b): calls of one field are serialized; a field used inside its own closure is rejected (it would deadlock); no capture rule loosened.
- **Surprises:** the first agent stopped after T11 for want of room; a second rebased 12 commits onto a main that had moved twice and finished. A `stdlib/lower` pass is the slowest step of every rebase (10-35 min under load).
- **Divergences:** ContextClientTrace unsupported (GBC code uses VisitClientTrace); trace hook errors are copies (`errors.Is` against the client's error fails); GotConnInfo.Conn is an address snapshot; a Rewrite that clears Out gets an error response where Go panics; bodies read into memory in mail/smtp/cgi.
- **Follow-ups (in M94):** `&exec.Cmd{...}` literals, `Header.Clone` of an empty header, client header-value validation, `&wg` returns printing unparsable GBC, `x, ok := v.(T)` on a mutable interface reference; connection reuse and request cancellation in net/http.
- Full check, sanitize and tsan green on 0703c248.
- Commits: `git log --grep '^M75'`.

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

## Decided (2026-12-06, delegated)
- **httptest.Server and httputil.ReverseProxy without connection reuse
  or cancellation** (open question 1): both work over M34's
  connection-per-request client and buffered server as they are (0069
  decisions 6, 7, 9). A keep-alive pool and request cancellation need
  the epoll poller and deadlines that 0050 leaves unresolved: not in
  this plan and not queued; recorded in docs/limitations.md and the
  progress file as a follow-up.
- **netip zones** (open question 2): `Addr` stores the zone as an owned
  string with a family tag instead of `unique.Handle`; comparisons stay
  by value (0069 decision 1).
- **textproto readers own their bufio value** (0069 decision 2); **bodies
  and multipart parts are read into owned memory** (decision 3);
  **multipart part writers buffer until the next part** (decision 4).
- **net/http grows Go's members the other packages use** (cookies,
  ReadRequest/ReadResponse, Request/Response.Write, RoundTripper and a
  per-request Transport, Client.Jar, multipart forms, MaxBytesReader,
  Flusher) in one task before the net/http-dependent packages (0069
  decision 5).
- **Order:** the self-contained packages first (netip, textproto, mail,
  multipart, smtp), then net/http additions, then httptest, httputil,
  cookiejar, httptrace, cgi, fcgi.
- **Network tests** listen on 127.0.0.1:0 only, pass addresses over
  channels and synchronize on events, never on sleeps.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
- Parallel plans: M91 (translator), M74 (container/list), M84
  (os/runtime) also edit `stdlib/lower` Packages, the translator's
  stdPkgs and docs counts: keep both sides on conflicts.

## Design
Each package is Go 1.26.2's source (purego, linux/amd64 file set) in
`stdlib/gosrc/<path>` with the smallest edits GBC needs, each recorded
in the package comment; types that hold a borrowed stream are GBC
syntax in `*_gbc.go` files (with `!gbc` Go twins where Go code calls
them). Packages are added to `stdlib/lower` Packages and the
translator's stdPkgs and lowered with `go run ./stdlib/lower`. The
ownership shapes are 0069's. Tests: differential programs against Go
(`internal/driver/stdlib_godiff_<pkg>_test.go`, `goDiffRun`); servers
on loopback; fuzz targets (coprocess) for netip parsing and the
textproto and multipart readers.

## Out of scope
TLS (`NewTLSServer`, `smtp.StartTLS` over TLS, `cgi`'s HTTPS
variables beyond Go's text), HTTP/2, a keep-alive connection pool,
request cancellation and deadlines (0069 decision 9), protocol
upgrades through `ReverseProxy`, `httputil.ClientConn`/`ServerConn`
(deprecated), `multipart` temporary files.

## Acceptance (milestone)
- Every package in the survey table is lowered (or listed with the
  reason it is not), with a differential test against Go covering its
  exported API (unsupported functions listed in docs/limitations.md and
  docs/stdlib-coverage.md).
- Fuzz targets for netip parsing and the textproto and multipart
  readers run at least 60 s each (also under `GBC_SANITIZE=1`) without
  a difference or crash.
- Compile-fail fixtures for 0069's rejected examples.
- At least one gocompat run fixture per group (netip/textproto/mail,
  multipart, httptest/httputil).
- `make sanitize` green for the new tests, `make tsan` for the servers,
  the jar and the pipeline; `make stdcov` refreshed; docs/limitations.md,
  docs/gbc_vs_go.md §10, README package list, docs/testing.md counts
  updated.

## Tasks
[M75-net-extras.tasks.yaml](M75-net-extras.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | net/netip (zone string, family tag); differential test; fuzz | — |
| T2 | net/textproto Reader/Writer owning their bufio value, MIMEHeader, Pipeline, errors; bufio additions as needed; differential test; fuzz | — |
| T3 | net/mail (ReadMessage with an owned body, addresses, dates) ; differential test | T2 |
| T4 | mime/multipart (Reader borrowing its source, owned parts, Writer with buffered part writers, ReadForm in memory); differential test; fuzz | T2 |
| T5 | textproto.Conn and net/smtp (Client over an owned connection, auth); differential test with a loopback SMTP server | T2 |
| T6 | net/http additions (cookies, ReadRequest/ReadResponse, Write, RoundTripper/Transport, Client.Jar, multipart forms, MaxBytesReader, Flusher); differential tests | T4 |
| T7 | net/http/httptest (ResponseRecorder, NewRequest, Server); differential test | T6 |
| T8 | net/http/httputil (dumps, chunked reader/writer, ReverseProxy, NewSingleHostReverseProxy); differential test | T7 |
| T9 | net/http/cookiejar (over netip, punycode); differential test | T1, T6 |
| T10 | net/http/httptrace (hooks called by GBC's client); differential test | T6 |
| T11 | net/http/cgi (child Request/Serve, Handler over os/exec); differential test | T6 |
| T12 | net/http/fcgi (Serve, ProcessEnv); differential test against a Go FastCGI client | T11 |
| T13 | Wrap-up: fail fixtures, gocompat fixtures, sanitize, tsan, stdcov, limitations, gbc_vs_go §10, README, testing counts | T1-T12 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-06 | T8/T10: function fields as lock-guarded closures declared by the library (option b) | approved under the human's delegation by the coordinator |
