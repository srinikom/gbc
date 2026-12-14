---
id: M40-files-and-processes
title: Files, paths, embed, processes and signals
status: done
approved: 2026-11-21
shipped: 2026-12-05
priority: 1
summary: os and io additions, path/filepath, io/fs, //go:embed, a blocking-syscall handoff in the runtime, os/exec, a minimal syscall and os/signal (0036)
---

# M40: Files, paths, embed, processes and signals

Reactivated 2026-12-05 (delegated by the human): status active, the 2026-11-21 approval and tasks kept; T7 is checked on the Go-source path (`make gobyexample`, testdata/gobyexample/manifest.txt) and stdlib additions go in `stdlib/gosrc` or gbc-tagged files. No new design doc. An example that needs another plan's package stays `rejected:<that plan>` in the manifest with the reason recorded in Progress.

Revisited 2026-12-05 (planning session, human): the queue was re-read for the Go-source approach (Go plus `//gbc:` directives, gbc-tagged GBC twins as the escape hatch, the standard library written in Go under `stdlib/gosrc` and lowered by `stdlib/lower`, M53) and reordered by the ecosystem corpus (`docs/ecosystem.md`). Next to reactivate (priority 1): only T7 remains; its translator mappings and Go by Example flips are checked on the Go-source path (Go by Example copies compile as Go since M47 T11), and any stdlib additions it needs are written in `stdlib/gosrc`.


Moved back to queued 2026-12-03 (human): not part of branch `go-compatible-directives`. T1-T6 shipped (files and paths, embed, the blocking-syscall handoff, os/exec, os/signal); T7 (translator mappings, Go by Example acceptance, docs) remains: defer, directories, embed-directive, execing-processes, file-paths, reading-files and spawning-processes are still rejected in the Go by Example manifest. Its 2026-11-21 approval is kept for reference; reactivating it is a planning decision.

Queued 2026-11-21 from the Go by Example run (M37 has the table);
planned in the 2026-11-21 planning session.


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** os/io additions, path/filepath, io/fs, `//go:embed`, the blocking-syscall handoff, os/exec, syscall and os/signal (T1-T6, 2026-11-21 onward); T7 on the Go-source path: the 12 Go by Example file and process examples are `ok` (10) or `shape` (2: `ls -l` link counts differ by run directory).
- **Results:** `make gobyexample` green; sanitize and tsan green on the affected fixtures; FuzzTranslate 120 s clean; full test suite green on the merge at c396d52 (`go test -timeout 120m ./...` plus fmt/vet/roadmap checks; the 30-minute default timed out under parallel-agent load at 4dff500).
- **Surprises:** four examples were already compiling; `defer f(p)` kept `p` borrowed to function exit, fixed by the deferred-literal mapping (restricted to provably equal argument values, `defer_kept` fail fixture); named functions passed to borrowing callbacks need a copying adapter (limitation recorded).
- **Follow-ups:** `bench/sorting.go` now stops at missing `slices.Clone` (M41 scope).
- Commits: eb8bcd6, 4dff500 (T7); earlier tasks per the tasks file.

## Goal
Go by Example's defer, panic, reading-files, writing-files, file-paths,
directories, temporary-files-and-directories, environment-variables,
embed-directive, spawning-processes, execing-processes and signals build,
translate and match `go run` (temp names and dates by shape).

## Design
[0036-files-processes](../../docs/design/0036-files-processes.md)
(`Status: accepted`). Decisions taken in the 2026-11-21 planning session:
- **One milestone, ordered**: files and paths → embed → blocking-syscall
  handoff → os/exec → os/signal.
- **embed in all three forms** (string, []byte, embed.FS), package-level
  only, embedded files in the build cache key.

## Constraints
- Every fd has one owner; children are always reaped.
- Runtime changes keep `TestSchedStress`, `make sanitize`, `make tsan`
  green.
- Linux only, like the runtime. Depends on M37 (corpus) and, for
  `signal.NotifyContext`, M39.

## Out of scope
Windows/macOS, `os/user`, file locking APIs, `syscall` beyond 0036
decision 6, process groups/ptrace.

## Acceptance (milestone)
- `make gobyexample`: the 12 examples above `ok` or `shape`
  (spawning-processes needs M38's `errors.AsType`).
- Run fixtures per 0036 test list; `make check`, `make sanitize`,
  `make tsan` green; FuzzTranslate 120 s clean.
- 0036 `Status: implemented (M40)`; 0014, 0015, 0017, 0027, 0016,
  gbc_vs_go, `docs/limitations.md`, `docs/testing.md` updated.

## Tasks
[M40-files-and-processes.tasks.yaml](M40-files-and-processes.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | `os` and `io` additions (0036 decision 1) incl. env lock; fixtures | — |
| T2 | `path/filepath`, `path`, `io/fs`, `WalkDir` (decision 2); differential tests | T1 |
| T3 | `//go:embed` (decision 3): string, []byte, embed.FS, patterns, build-cache key; fixtures | T2 |
| T4 | Blocking-syscall handoff in the runtime (decision 4); scheduler tests, tsan | — |
| T5 | `os/exec` and minimal `syscall` (decisions 5–6) with posix_spawn, pipes, reaping; fixtures | T1, T4 |
| T6 | `os/signal` (decision 7): signal thread, Notify/Stop/Ignore, NotifyContext (if M39 done, else recorded); fixtures | T4 |
| T7 | Translator mappings, manifest flips, docs, sanitize/tsan/fuzz, milestone acceptance | T3, T5, T6 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-11-22 | T6 "make tsan green": the os/signal fixture runs under ThreadSanitizer on the threads scheduler only (new `// tsan: threads` fixture directive). ThreadSanitizer defers asynchronous signal handlers per fiber, and on the user-space scheduler (goroutines on tsan fibers, threads parked in raw futex calls) a deferred handler may never run; the self-pipe design (instead of decision 7's sigwaitinfo thread) stands. | human |
| 2026-11-22 | Decision 3 amended: a `//go:embed` `[]byte` is read-only like every package-level variable (programs clone it to modify it), as implemented in T3. | human |
