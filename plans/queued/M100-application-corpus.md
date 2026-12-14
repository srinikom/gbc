---
id: M100-application-corpus
title: A real application in the corpus
status: queued
priority: 73
summary: Add one or two multi-package Go applications (a cobra/pflag CLI) to the ecosystem corpus to measure whole programs, not just libraries
---

# M100: A real application in the corpus

Queued 2026-12-09. Drafted 2026-12-09 (no design document: M100 only
measures); kept queued until M94 closes (and preferably M98), because
today's result is "blocked by known causes": the baseline below shows
M94-style `//gbc:param` suggestions, M97 (pcidb's option struct,
yaml.v3's borrowing structs), M92 (yaml.v3's reflect setters) and the
command-line program state of 0074 decision 6 (queued as M105).

## Goal
The corpus measures 28 small libraries. Add one or two pure-Go,
permissively licensed, multi-package applications (a CLI built on
cobra and pflag, under about 30k lines) to `ecosystem/corpus.txt`,
with the same status tracking, and record what blocks them and their
dependency closure (the measurement reads the closure, not the main
package alone). The result shows how far GBC is from compiling a
complete program.

Candidates checked 2026-12-09 (`go mod download`, then `go list -deps`
for GOOS=linux, CGO_ENABLED=0; non-test lines of the Linux build):

| Application | Version | Licence | Own lines | Closure | unsafe in the closure | CLI |
|---|---|---|---|---|---|---|
| **jaypipes/ghw** (`cmd/ghwc`) | v0.21.3 | Apache-2.0 | 7,907 (24 packages) | 32,204 lines, 6 modules: ghw, pcidb, cobra, pflag, yaml.v3, pkg/errors | none | cobra |
| **homeport/dyff** (`cmd/dyff`) | v1.12.0 | MIT | 3,950 | 80,960 lines, 24 modules (x/sys 20.5k, yaml v2 and v3, pflag, cobra, BurntSushi/toml, sergi/go-diff, ...) | golang.org/x/sys/unix | cobra |
| itchyny/gojq (`cmd/gojq`) | v0.12.20 | MIT | 11.6k | go-yaml fork, timefmt, go-isatty | x/sys/unix | own parser |
| tomwright/dasel v2 | v2.8.1 | MIT | 5.7k | chroma, go-toml v2, x/text, x/net, mxj | go-toml/v2 (internal/danger) | cobra |
| checkmake | v0.3.2 | MIT | 1.3k | tablewriter, fatih/color, go-isatty | x/sys/unix, olekukonko/ll | cobra |
| nao1215/gup | v1.12.2 | Apache-2.0 | 12.5k | x/mod, dbus, beeep | x/sys/unix, godbus | cobra |
| google/gops | v0.3.29 | BSD-3 | 1.3k | gopsutil | x/sys/unix, gopsutil | cobra |
| spf13/cobra-cli | v1.3.0 | Apache-2.0 | 3.2k | viper (hashicorp/hcl: MPL) | x/sys/unix, fsnotify | cobra |
| mikefarah/yq v4 | v4.54.3 | MIT | large | goccy/go-json, gopher-lua, hcl | many | cobra |
| zyedidia/eget, hhatto/gocloc | | MIT | 2.5k, 1.8k | | x/sys/unix | go-flags |

Ten of the eleven command-line programs checked reach `unsafe`, nine
through `golang.org/x/sys/unix` (`go-isatty`, `x/term`). ghw is the only
cobra program found whose Linux closure has no `unsafe`; every module in
its closure except pcidb and cobra is already in the corpus.

Baseline (main 2bb1eb02, `gbc check ./cmd/ghwc`, 108 error lines): 14
`//gbc:param opt=own` suggestions in ghw (`alias.go`, `New` functions
used as values); 8 global-mutation errors in `cmd/ghwc/commands` (flag
variables bound by `PersistentFlags().BoolVar(&debug, ...)`, `version =
v` in `Execute`: M105); pcidb's `WithOption` inferred as a borrowing
struct (M97); cobra's non-addressable sub-slice arguments
(`command.go:691`) and `RemoveCommand` with the receiver also an
argument (`command.go:1307`), no plan; yaml.v3's borrowing structs (M97)
and reflect setters (M92); 0055's cross-package initializer check (M98).

## Decided (delegated, 2026-12-09)
- The primary application is jaypipes/ghw v0.21.3 (`cmd/ghwc`): a
  multi-package cobra program whose no-argument output (a hardware
  summary) is stable across runs on the same machine.
- homeport/dyff v1.12.0 (`cmd/dyff`) is added as the second, typical
  application: its expected `blocked:unsafe` (x/sys/unix) and closure
  table are the evidence for a later x/sys decision. Today `gbc check
  ./cmd/dyff` crashes (`internal/translate/globals.go:316`: `reaches`
  gets the nil body of a body-less function); that is a maintenance fix
  (with a regression fixture), done before dyff is measured, and may be
  done before M100 activates.
- spf13/cobra v1.10.2 is added as a library entry, so cobra's own
  blockers are tracked apart from the programs.
- No design document. If a program's no-argument output is not stable,
  the harness gets per-module run arguments rather than dropping it.

## Draft tasks (not approved)
Written 2026-12-09; the tasks file is written when the plan is activated.

| ID | Task | Deps |
|----|------|------|
| T1 | Pin ghw, dyff and cobra in the corpus; criteria ("Applications") and table rows; manifest; fix any gbc crash first as a maintenance fix | — |
| T2 | Whole-program report: each application's dependency closure by module, cause and owning plan | T1 |
| T3 | Triage and file the unowned causes (cobra's sub-slice arguments and receiver-as-argument, pcidb's option struct, ...); docs; full `make check` | T2 |

## Out of scope
`golang.org/x/sys/unix` (unsafe), which blocks most CLIs: recorded, not
addressed.

## Open questions (planning)
- At activation: re-take the baseline; whether T1 alone should run
  earlier to put the baseline in the manifest (harmless: M100 changes
  no compiler code).

## Depends on
- M94 (closing), M97, and preferably M98 and M105 (otherwise the result
  is "blocked" by known causes).
