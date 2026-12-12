# 0086 — Goroutine stacks without guard regions (Linux 6.12 and older)

Status: accepted (delegated, 2026-12-09; decision 2 the human's). The
human decided the soundness question on 2026-12-09: decision 2, **S4
with S2's strict switch** (guard pages while the mapping budget lasts, always on 6.13+;
beyond it checked stacks whose every C-library call switches to a
guarded per-worker stack); S3 rejected. Decided under the delegation:
1 (clearer failure), 3 (a) (GBC-emitted checks verified with
`-fstack-usage`), 4 (always on if the cost gate passes, else
`-stackcheck`), 5 (target 200 000 live goroutines on 6.8), 6 (beside
M33's paths, `GBC_STACKGUARD=check`). Plan: M62-stacks-without-guard-regions. Builds on
0017 (scheduler: "Stacks", the amendment "Guard regions (M33)") and
0085 (goroutine stack reuse, M66). Runtime and codegen; no language
semantics and no checker rule change.

Decision 2 is a **memory-safety decision for the human**: every way to
lift the cap substantially replaces the hardware guard page under some
stacks with a software check, and whether a software check is sound for
C code GBC does not generate is a judgment, not a measurement. The
human took it on 2026-12-09 (S4 with the strict switch, below).

## Motivation

Before Linux 6.13 each goroutine stack's 16 KiB guard is set with
`mprotect(PROT_NONE)`, which splits the mapping it sits in: two
mappings per live goroutine, so the default `vm.max_map_count` (65 530)
stops a program at about 32 000 live goroutines. Re-checked for this
proposal on the reference machine (Linux 6.8, `bench/guardvm/manyg.go`,
`gbc build -release`): 30 000 live goroutines run; 40 000 stop with

```
fatal error: runtime: cannot allocate a goroutine stack (out of memory, or too many memory mappings: see vm.max_map_count)
```

and exit status 2. M33 lifted the cap only where `MADV_GUARD_INSTALL`
exists (6.13+; 200 000 ran in a 6.15 guest). The human asked
(2026-12-05) for programs on 6.12 and older to keep running past the
cap, "even if it means lower perf", without weakening overflow
detection.

### Why a hardware guard cannot get cheaper on 6.12

Stacks grow down, so each stack needs an inaccessible area directly
below it. Alternating writable and `PROT_NONE` areas are separate
mappings however they are carved (one big `PROT_NONE` reservation with
writable stacks opened in it splits the same way). The alternatives
that keep one mapping per stack are not sound or not worth it:

* **Unmapped holes as guards** (map each stack with a free gap below
  it): nothing stops a later `mmap(NULL)` from the C library or the
  runtime from being placed in a hole, after which an overflow writes
  into that mapping silently. The kernel's placement order makes it
  unlikely in the default layout, but with `ulimit -s unlimited` Linux
  switches to the legacy bottom-up layout, which fills low holes first.
  Rejected: safety would rest on allocator policy.
* **`MAP_GROWSDOWN` stacks** (one mapping each; the kernel keeps
  `stack_guard_gap`, 1 MiB by default, free below it): an overflow no
  longer faults at the stack's size but grows the mapping up to
  `RLIMIT_STACK` (8 MiB), changing the documented overflow behaviour,
  and the gap is a boot parameter. Halves the mapping count only
  (~65 000 goroutines). Rejected.

So on 6.12 the hardware-guard path stays at two mappings per stack, and
a substantial lift needs stacks with **no guard page**, whose overflow
is caught by a **check in software**.

## Decisions

### 1. A clearer failure at the cap (Decided, delegated, 2026-12-09)

Approach 4 of the plan, mostly present already (the message above names
`vm.max_map_count`). Proposed: on the mprotect path the runtime reads
`/proc/sys/vm/max_map_count` once at scheduler start-up (only there:
one `open`/`read`), and when a stack cannot be mapped or guarded with
`ENOMEM` it counts the process's mappings (`/proc/self/maps`, only on
this failure path) to tell the two causes apart:

```
fatal error: runtime: too many live goroutines for vm.max_map_count (65530; each goroutine stack takes two memory mappings before Linux 6.13): raise it (sysctl -w vm.max_map_count=262144) or use Linux 6.13 or later
```

or, when the mapping count is not near the limit, the existing
out-of-memory message without the `vm.max_map_count` clause. Exit
status 2 as today. Accepted example: `manyg 40000` on 6.8 prints the
first message. No behaviour other than the message changes. This is
worth doing whatever decision 2 says.

### 2. Overflow detection on stacks without a guard page (decided by the human, 2026-12-09)

A software check compares the stack pointer at each function entry with
the running goroutine's limit (`lo + H`, where `lo` is the stack's lowest
byte and `H` a headroom) and calls a fatal-error routine below it, as
Go's prologues do. Code that has the check (generated code, and the
runtime's C, which is compiled in the same translation unit) is covered
if `H` is at least the largest frame of any checked function: the
compiler's prologue writes the frame before the check runs, and the
build can verify the bound (decision 3). The open question is code
**without** the check: the C library (and, through it, `dlopen`ed NSS
modules for name lookups). Its stack use has no documented bound:
glibc sizes `alloca` against the thread's stack size from its pthread
attributes (8 MiB on GBC's workers), not the 256 KiB goroutine stack it
actually runs on. If unchecked code overflows an unguarded stack it
writes into the neighbouring goroutine's stack: silent memory
corruption.

Options:

* **(S1) Keep a hardware guard under every stack; do not lift the cap.**
  Only decision 1 ships. Programs past ~32 000 live goroutines on 6.12
  still stop, with a message saying how to raise the limit. Fully safe,
  no cost, does not meet the human's goal.
* **(S2) Checked stacks for checked code; C library calls on a guarded
  stack.** Goroutine stacks beyond the guard budget (decision 6) have no
  guard; every call from checked code into the C library switches to a
  per-worker *C stack* (a large stack with a hardware guard, like Go's
  system stack for cgo) and back. Overflow is caught by the check in
  checked code and by the guard on the C stack in C library code: sound
  by construction, as long as no C library call is made on a goroutine
  stack. Cost: a stack switch (a few nanoseconds; no system call) per C
  library call, plus the prologue check per call. Callbacks from the C
  library into checked code (none known in the runtime; to be audited)
  run on the C stack with its limit. Sub-option **(S2-leaf)**: an
  allow-list of C library functions called directly on the goroutine
  stack because they use a small fixed amount of stack (`memcpy`,
  `memmove`, `memset`, `memcmp`, `strlen`, which glibc implements in
  assembly without a frame), with `H` covering them. Faster, but the
  bound is an assumption about the C library (glibc version, musl) that
  GBC cannot verify; it is a soundness judgment in itself.
* **(S3) Checked stacks with a fixed headroom for C library calls, no
  switch.** `H` (e.g. 64 KiB) is assumed to cover any C library call.
  Cheapest; not sound in principle (no bound exists, see above; gcc's
  `-fsplit-stack` makes the same assumption with 16 KiB for calls into
  code compiled without it, and needs the gold linker even for that:
  verified here that gcc 11 with the default `ld` 2.38 links
  `-fsplit-stack` code calling `printf` with no adjustment at all).
* **(S4) Hybrid of S1 and S2.** Hardware guards (guard regions on
  6.13+, `mprotect` on 6.12 while the mapping budget lasts) as today;
  only goroutines created beyond the budget get checked, unguarded
  stacks, and S2's switch applies on those (checked code runs the
  prologue check on every stack, which is redundant but harmless on
  guarded ones). Programs under ~32 000 goroutines on 6.12, and all
  programs on 6.13+, keep today's protection exactly.

**Decided (the human, 2026-12-09): S4 with S2's strict switch** — guard
pages until the mapping budget is used (always on 6.13+), then checked
stacks whose every C-library call switches to a guarded per-worker
stack (no allow-list); decision 1 now in any case. S3 rejected. Treat
S2-leaf as a later, separately decided optimisation if T2's measurement
shows the switch matters. Under S4 the overflow message and exit status
are the same on every path (`fatal error: goroutine stack overflow
(stack size N KiB; build with -stack or set GBC_STACK)`, status 2).

### 3. How checks are emitted (Decided, delegated, 2026-12-09)

* **(a) GBC emits the check in C** at the top of every generated
  function and in the runtime's C functions (a macro reading the limit
  from the current `gbc_g` through the thread pointer; one load, one
  compare, one rarely taken branch). `H` is verified at build time: the
  driver compiles with `-fstack-usage` (gcc and clang) and fails the
  build, naming the function, if any function's static frame exceeds
  `H` or its frame is dynamic and unbounded (the runtime's variable-
  length arrays, e.g. a `select`'s `gbc_sudog ss[n]`, get an explicit
  check of their size before the array).
* **(b) gcc/clang `-fsplit-stack`** prologues (exact frame size,
  compare against `%fs:0x70`), with the runtime setting that slot on
  every goroutine switch and supplying a `__morestack` that reports the
  overflow instead of growing. Relies on overriding a libgcc symbol and
  on a TCB slot glibc reserves for split stacks; sanitizer support is
  unclear.

**Decided (delegated, 2026-12-09): (a)**: no dependence on the linker, libgcc internals or
one compiler; the frame bound is checked, not assumed.

### 4. Per-call cost: every program or opt-in (Decided, delegated, 2026-12-09, gated on measurement)

Checks are compiled into every program if T2 measures at most 3% cost
(median GBC/Go ratio change over ≥ 3 interleaved rounds) on the
call-heavy benchmarks (`fib`, `binarytrees`, `mergesort`, `sorting`,
`closures`) and at most 5% on the M25 table; otherwise only with
`gbc build -stackcheck`, and a program built without it keeps decision
1's failure. A run-time choice between two compiled code paths is
rejected (code size doubles; the check is already a single compare).

### 5. Target (Decided, delegated, 2026-12-09)

200 000 live goroutines on Linux 6.8 with the default
`vm.max_map_count` (what guard regions reached in the 6.13 guest), with
the M25 table within 5% of its pre-M62 ratios to Go. 1 000 000 is not
targeted: GBC's minimum resident cost per goroutine (its `gbc_g` and one
or two touched stack pages, ~8-16 KiB) makes it 8-16 GB.

### 6. Beside M33's paths, not instead (Decided, delegated, 2026-12-09)

`GBC_STACKGUARD` gains `check`: every goroutine stack is unguarded and
checked (tests use it on any kernel, as `mprotect` forces the fallback
today). `auto` keeps M33's probe; on the mprotect path it uses guarded
stacks until the mappings it has created reach a budget (80% of
`vm.max_map_count` minus the mappings present at start-up), then
checked stacks (S4). An unguarded stack reserves `-stack` size plus
`H` (the headroom takes the guard's place, so the usable depth equals a
guarded stack's). Unguarded stacks are carved from their own chunks
(one mapping per chunk), recycled through M66's tiers within their own
kind (a stack never changes kind). `GBC_STATS=1` reports
`stackguard=mprotect+check` when both kinds were used.

## Examples

Accepted (on 6.8, default `vm.max_map_count`): `manyg 200000` prints
`goroutines 200000 total ...` as under Go. Deep recursion in a goroutine
on a checked stack:

```go
func down(n int) int { var pad [512]byte; pad[n%512] = 1; return down(n+1) + int(pad[0]) }
func main() { done := make(chan int); go func() { done <- down(0) }(); <-done }
```

`fatal error: goroutine stack overflow (stack size 256 KiB; build with -stack or set GBC_STACK)`, exit status 2, with `GBC_STACKGUARD=check`
exactly as with a guard page.

Rejected (by the build, decision 3 (a), only when checked stacks are
compiled in): a goroutine-reachable function whose static frame is over
¼ of the `-stack` size, the bound at which `codegen.LargeGoroutineFrames`
warns today; under checked stacks that warning becomes an error naming
the function and `-stack`, since the headroom must cover the frame.

## Ownership invariants

None change: no checker rule, no lowering of user code other than the
prologue check. Memory-safety invariant kept: no write through a
goroutine stack below its lowest byte goes undetected, on any path.

## Compatibility impact

* Under S1: only the failure message changes.
* Under S4: generated code gains a prologue check (cost measured, T2);
  programs on 6.12 past the budget run instead of stopping; C library
  calls from checked stacks switch stacks (invisible to the program).
  `-stackcheck` exists only if the cost gate fails. docs/limitations.md
  replaces the ~32 000 cap with the new limits (memory; the frame bound
  `H`).

## Unresolved questions

* The headroom `H`: T2 measures the largest static frame among
  generated and runtime functions (`-fstack-usage`) and proposes the
  smallest `H` covering them; the driver raises `H` for a program whose
  largest frame is larger, up to ¼ of the stack size (the bound of
  0017's large-frame warning), and rejects the build only beyond that.
* Callbacks from the C library into GBC code: the audit in T4 may find
  none.
* Whether a 6.12 kernel on bare metal behaves like the 6.8 reference
  machine (expected: the mprotect path is the same since well before
  6.8).

## Measurements (M62 T2, 2026-12-10)

**Prototype.** `GBC_STACKCHECK_PROTO=1` at build time (hidden,
measurement only: `codegen.StackCheckProto`, `-DGBC_STACKCHECK_PROTO`)
starts every generated function with `GBC_SCHK()`: one load of a
thread-local limit (`%fs`-relative, set by `gbc_switch` to the stack's
lowest byte + guard + 16 KiB), one compare with `%rsp`, one cold branch
to the overflow report (same message and exit status as the guard).
Runtime C functions are not checked in the prototype. Default builds
emit no check (`TestStackCheckProto`).

**Cost** (decision 4's gate; host Linux 6.8, `-release`, 2 workers and
`GOMAXPROCS=2` under the CPU budget of 2026-12-10 with four build lanes
on the machine, load 17-50; `tm.go` interleaving GBC, GBC with checks and
Go, 30 runs per variant (10 for binarytrees and sorting), 3 rounds;
change of the GBC/Go ratio, per round, median):

| benchmark | change with checks | | benchmark | change |
|---|---|---|---|---|
| fib | −5.8 / +4.6 / +14.8%, **+4.6%** | | spawn | −2.1% |
| binarytrees | −3.5% | | daisy | −1.6% |
| mergesort | −0.7% (one round +22%) | | pingpong | +19.6 / +8.2 / +1.8%, **+8.2%** |
| sorting | +18.6 / +2.3 / +14.0%, **+14.0%** | | workerpool | +0.1% |
| closures | +3.1 / +1.0 / +2.7%, +2.7% | | mutexcount | −15.0% (+48.6% to −18%: noise) |
| | | | atomiccount | −2.0% |
| | | | parsum | −3.6% |
| | | | fanin | +6.0% |

**Decision 4's outcome (default taken under the human's delegation of
2026-12-10; accepted by the human 2026-12-11): checks only with
`gbc build -stackcheck`.**
The call-heavy bar (3%) fails on sorting (+14%, two of three rounds
above 14%) and fib (+4.6%), the M25 bar (5%) on pingpong (+8.2%) and
fanin (+6.0%). The machine was noisy, but sorting's increase is
consistent; a quieter re-measurement could only move the gate the other
way by a later plan change. A program built without `-stackcheck` keeps
decision 1's failure past the mapping budget.

**Frame bound `H`** (`gcc -O2 -fstack-usage` with the driver's flags,
including `-fstack-clash-protection`, over `gbc emit-c` of 276 run
fixtures and bench programs; 5 017 distinct functions):

* Runtime C: largest static frame 4 192 bytes (`gbc_std_os_sysGetwd`),
  then 1 664 (a goroutine trampoline), 1 472 (`gbc_fmt_floatn`), 1 104
  (`gbc_runqputslow`); every other runtime frame ≤ 880 bytes. Dynamic
  frames without a bound: `gbc_select` (the VLA `gbc_sudog ss[n]`, 272
  bytes plus n sudogs) and `gbc_unlock_sel` (`uint32_t *more[k]`, 80
  plus 8k): T3 checks their size before the array, as this decision
  says. Every other "dynamic" runtime frame is `dynamic,bounded` (stack
  clash probes).
* Generated code: 1 266 functions ≤ 256 bytes, 2 109 of 2 135 ≤ 8 KiB;
  above 16 KiB: `io.Copy` and `os/exec` `copyIO` (32 KiB buffers, 33
  KiB frames), `compress/gzip.NewReader` (48.6 KiB), a fixture's `main`
  (102 KiB, main goroutine) and `internal/flatecore.newDeflateFast`
  (393 KiB, larger than a 256 KiB goroutine stack itself). No generated
  frame is dynamic without a bound.
* **Chosen `H` (default taken under the delegation, pending review):
  64 KiB**, ¼ of the default stack (the bound of
  `codegen.LargeGoroutineFrames`): it covers every runtime frame and
  every generated frame measured except two (102 and 393 KiB), both in
  `std_compress`, which starts no goroutine (they run on the main
  goroutine's native stack). `newDeflateFast`'s 393 KiB frame would
  overflow a default 256 KiB goroutine stack today, guarded or not
  (found here; outside this plan; fixed 2026-12-10 by a maintenance
  fix: the 128 KiB match table is allocated, the function's frame is
  now negligible, run fixture `flate_goroutine`; that fixture's
  goroutine function holding a `gzip.Reader` and `gzip.Writer` by
  value measures 77 KiB, above `H`, which T3 must account for). Under checked stacks a
  goroutine-reachable function above `H` fails the build (decision 3);
  for `-stack` sizes other than 256 KiB, `H` is ¼ of the stack size,
  at least 64 KiB. Decision 3 (a) can bound every frame found (no plan
  change needed): the two runtime VLAs get explicit checks.

