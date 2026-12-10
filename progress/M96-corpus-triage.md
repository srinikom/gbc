# Progress: M96-corpus-triage

## Current State  (rewritten each session)
T1 done (2026-12-09): corpus re-run on 4dc27029, manifest rewritten (only go-humanize x2 changed: `pkg:math/big` -> `translate`), docs/ecosystem.md "M96 re-run" has the before/after and the triage table of all 51 blocked packages with owners (M94 23, M92 8, M97 8, M98 4, M80 1, M76 1, out of scope 1, no plan 5). T2 next: repros per M97 shape and per no-plan cause (pkg/errors errors.As any target; levenshtein owned-or-reslice variable; syncmap type alias/sync.Map; lo/internal/constraints uintptr and interfaces in unions; lo/parallel make([]T, n) of a type parameter), the missing stdlib list (report: flag.Usage, io.LimitReader, os.DirFS, runtime.Caller/FuncForPC, net/http HandlerFunc/FileSystem/FileServer; plus sync.Once, sync.Map), and plan change requests for M94 and M97. The ecosystem run takes about 2 minutes (modules cached).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): measurement only; no design doc. Order of the following plans agreed with the human: M94, M97, M92, M98, M80, M99, M76, M100.
- 2026-12-09 (T1): owners assigned by the first cause. Mechanical translator/library gaps go to M94 (also the two M94 already lists as design tasks: go-diff's view and dirhash); a struct holding a borrowed pointer (sumdb/storage `&memTx{m: m}`) to M97; uuid's mutex-guarded globals to M98; causes that need a language or library design no queued plan covers are "no plan".
- 2026-12-09 (T1): the triage covers each package's own status (the manifest's first column); the tests column is left as the manifest records it.

## Blockers
- (none)

## Log
- 2026-12-09: plan approved, tasks written.
- 2026-12-09: T1 — corpus re-run (GBC_ECOSYSTEM=1 GBC_ECOSYSTEM_DIAGS=1 GBC_ECOSYSTEM_REPORT -v -update-ecosystem, ok in 116 s), then `make ecosystem` against the rewritten manifest (ok, 95 s); `make check` green at 4dc27029 before the change (driver 2251 s); after it make fmt-check, go vet, the roadmap check and `go test ./internal/gosrc -run TestEco` ok; triage table in docs/ecosystem.md "M96 re-run". Bugs found (for M94 and a maintenance fix, not fixed here):
  - gorilla/mux: the translator infers `//gbc:result r` for `Route.Name`, which also stores `r` in `r.namedRoutes`, and then its own directive check rejects it (`route.go:149`); it is the package's only error, so it hides the 42 the M91 run reported.
  - harness: `ecoFixRe` (internal/gosrc/ecosystem_test.go) matches "add //gbc:" but not "mark notifyWaiters //gbc:locked mu", so x/sync/semaphore counts as `blocked:translate` although both its errors suggest a directive. With `//gbc:locked mu` added by hand on `notifyWaiters` (scratch copy), the next error is `semaphore.go:153`: "s.waiters undefined (type ref[semaphore.Weighted] has no field or method waiters)" inside the locked helper: an M94 bug.
  - go-humanize: math/big's fluent methods type their result as a borrow of the receiver (`mut[big.Int]`), so `var BigKiByte = new(big.Int).Mul(...)` cannot be a global (20 globals, plus `*big.Int` map values).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
