---
id: M105-cli-program-state
title: Command-line program state
status: queued
priority: 82
summary: Package-level state a command-line program writes from main and init (cobra's flag variables, a version set from main, command trees), within a rule the human approves
---

# M105: Command-line program state

Queued 2026-12-09 (from M98: the human's decision on design 0074
decision 6). Not planned or approved yet.

## Goal
Cobra programs write package-level state after initialization: flag
variables bound with `PersistentFlags().StringVar(&outputFormat, ...)`,
a `version` set from `main`, and a `var rootCmd = &cobra.Command{...}`
mutated in `init` (`AddCommand`) and by `rootCmd.Execute()` from
`main`, whose `RunE` functions reach `rootCmd` again. M98's implicit
lock (0074 decision 4) does not fit: `Execute` would hold it for the
whole run. Every such program is rejected today (0074 decision 6
quotes ghwc's diagnostics, found while drafting M100). Choose a rule,
write its design and unblock a measured cobra program.

## Open questions (the human decides: soundness)
- 0074 decision 6's options: (A) keep rejecting; (C) main-goroutine
  variables with run-time borrow flags (Rust's `thread_local!` +
  `RefCell`), proven unreachable from other goroutines by 0042's call
  graph; (D) flag handles for pflag, extending 0055 decision 5 (std
  `flag`'s `XxxVar(&v)` as `flag.NewPtr` handles), which needs pflag's
  own translation. The M98 draft recommended (C) and (D) together.
- Which cobra program measures it (M100's choice).

## Depends on
- M100 (a measured cobra application), M98 (decisions 2 and 4 in
  place).
